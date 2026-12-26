// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline_test

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

func isCondition(source *study.Source, id string) bool {
	return source != nil && *source == study.Source{Kind: study.SourceCondition, ID: id}
}

func TestMissingPatchFailsTheMesh(t *testing.T) {
	for _, patches := range [][]string{{"F0001 3720", "L0001 222"}, {"F0001 3720", "L0001 222", "L0002 0"}} {
		pipe := newScriptedPipe(t, 4)
		pipe.change("snappyHexMesh", func(s *flowtest.Script) {
			s.Files = map[string]string{"constant/polyMesh/boundary": flowtest.BoundaryFile(patches...)}
		})
		last := expectStage(t, pipe.run(t, context.Background(), 4), pipeline.StageMesh, pipeline.Failed, "L0002")
		if !isCondition(last.Source, "outlet") {
			t.Errorf("got the source %v, want outlet", last.Source)
		}
	}
}

func TestDryFaceIsNotAnError(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	report := pipe.run(t, context.Background(), 4)
	if want := []study.PatchID{"F0002", "F0003", "F0004"}; report.Outcome != pipeline.Complete || !slices.Equal(report.DryPatches, want) {
		t.Fatalf("got %s with the dry patches %v, want Complete with %v", report.Outcome, report.DryPatches, want)
	}
	pipe.study.Conditions = append(pipe.study.Conditions, study.Condition{ID: "belt", Kind: study.ConditionSlipWall, Patch: "F0002"})
	last := expectStage(t, pipe.run(t, context.Background(), 4), pipeline.StageMesh, pipeline.Failed, "belt")
	if !isCondition(last.Source, "belt") {
		t.Fatalf("got the source %v, want belt", last.Source)
	}
}

func TestMeshThatCheckMeshRefusesFails(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	pipe.change("checkMesh", func(s *flowtest.Script) {
		s.Log = "    cells:            10\n ***High aspect ratio cells found\n\nFailed 1 mesh checks.\n\nEnd\n"
	})
	report := pipe.run(t, context.Background(), 1)
	expectStage(t, report, pipeline.StageMesh, pipeline.Failed, "High aspect ratio")
	if report.Mesh.Cells != 10 {
		t.Fatalf("got %d cells, want the report of the refused mesh", report.Mesh.Cells)
	}
}

func TestThinLayersAreAWarning(t *testing.T) {
	cases := map[string]string{
		"a part of the layers":    flowtest.LayerLog(2.3, 100),
		"a part of the thickness": flowtest.LayerLog(3, 79),
		"no layer table":          "End\n",
	}
	for name, log := range cases {
		t.Run(name, func(t *testing.T) {
			pipe := newScriptedPipe(t, 1)
			pipe.change("snappyHexMesh", func(s *flowtest.Script) { s.Log = log })
			report := pipe.run(t, context.Background(), 1)
			if report.Outcome != pipeline.Complete || len(report.Warnings) != 1 || !strings.Contains(report.Warnings[0], "F0001") {
				t.Fatalf("got %s with the warnings %q, want Complete with one warning for F0001", report.Outcome, report.Warnings)
			}
		})
	}
}

func TestNoLayersRequestedGivesNoWarning(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	pipe.study.Mesh.Layers = 0
	pipe.change("snappyHexMesh", func(s *flowtest.Script) { s.Log = "End\n" })
	if report := pipe.run(t, context.Background(), 1); len(report.Warnings) != 0 {
		t.Fatalf("got the warnings %q, want none", report.Warnings)
	}
}

const leakLog = "Dumped leak path to \"/work/postProcessing/constant/leakPath.vtp\"\n\n" +
	"--> FOAM FATAL ERROR: (openfoam-2612)\nLocations in mesh connect to one of the locations outside mesh\n\n    From somewhere\n\nFOAM exiting\n"

const leakPath = `<?xml version='1.0'?><VTKFile type='PolyData'><PolyData><Piece NumberOfPoints='2' NumberOfLines='1'>
<Points><DataArray type='Float32' NumberOfComponents='3' format='ascii'>0 0 0 1 0 0</DataArray></Points>
<Lines><DataArray type='Int32' Name='connectivity' format='ascii'>0 1</DataArray><DataArray type='Int32' Name='offsets' format='ascii'>2</DataArray></Lines>
</Piece></PolyData></VTKFile>`

func TestLeakFailsTheMeshWithThePath(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	pipe.change("snappyHexMesh", func(s *flowtest.Script) {
		s.Exit.Code, s.Log = 1, leakLog
		s.Files = map[string]string{"postProcessing/constant/leakPath.vtp": leakPath}
	})
	last := expectStage(t, pipe.run(t, context.Background(), 4), pipeline.StageMesh, pipeline.Failed, "leak")
	if last.Reason != "leak: postProcessing/constant/leakPath.vtp" || last.Fatal == nil {
		t.Fatalf("got %+v, want the file of the path and the fatal block", last)
	}
}

func TestLeakWithoutAPathFileSaysSo(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"no file":   nil,
		"no points": {"postProcessing/constant/leakPath.vtp": "<VTKFile type='PolyData'><PolyData></PolyData></VTKFile>"},
	} {
		t.Run(name, func(t *testing.T) {
			pipe := newScriptedPipe(t, 4)
			pipe.change("snappyHexMesh", func(s *flowtest.Script) { s.Exit.Code, s.Log, s.Files = 1, leakLog, files })
			expectStage(t, pipe.run(t, context.Background(), 4), pipeline.StageMesh, pipeline.Failed, "expected points")
		})
	}
}

func TestMeshEvidenceThatCannotBeReadIsFailed(t *testing.T) {
	cases := []struct {
		name, program, reason string
		edit                  func(*flowtest.Script)
	}{
		{"no boundary", "snappyHexMesh", "boundary", func(s *flowtest.Script) { s.Files = nil }},
		{"no faces", "snappyHexMesh", filepath.Join("polyMesh", "faces"), func(s *flowtest.Script) { delete(s.Files, "constant/polyMesh/faces") }},
		{"no points", "snappyHexMesh", filepath.Join("polyMesh", "points"), func(s *flowtest.Script) { delete(s.Files, "constant/polyMesh/points") }},
		{"bad layer row", "snappyHexMesh", "layer", func(s *flowtest.Script) { s.Log = strings.Replace(s.Log, "3720", "many", 1) }},
		{"no verdict", "checkMesh", "verdict", func(s *flowtest.Script) { s.Log = "End\n" }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pipe := newScriptedPipe(t, 1)
			pipe.change(c.program, c.edit)
			expectStage(t, pipe.run(t, context.Background(), 1), pipeline.StageMesh, pipeline.Failed, c.reason)
		})
	}
}
