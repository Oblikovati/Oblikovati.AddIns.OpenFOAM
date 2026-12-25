// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/pipeline"
)

const pipeLidM2 = 7.854e-5

func (p *scriptedPipe) meshOf(patches ...flowtest.MeshPatch) {
	p.change("snappyHexMesh", func(s *flowtest.Script) { s.Files = flowtest.MeshFiles(patches...) })
}

func TestWrongPatchAreaIsAWarning(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	pipe.meshOf(flowtest.MeshPatch{Name: "F0001", Faces: 9, AreaM2: 0.9 * 3.1403e-3},
		flowtest.MeshPatch{Name: "L0001", Faces: 2, AreaM2: 1.2 * pipeLidM2}, flowtest.MeshPatch{Name: "L0002", Faces: 2, AreaM2: 0.96 * pipeLidM2})
	report := pipe.run(t, context.Background(), 1)
	want := []string{
		"patch area: L0001 (loop 1 of the CAD face \"end-0\") has 9.425e-05 m2 in the mesh and 7.841e-05 m2 in the CAD model, a difference of +20.2 %, expected 5 % or less",
		"patch area: F0001 (CAD face \"bore\") has 0.002826 m2 in the mesh and 0.00314 m2 in the CAD model, a difference of -10.0 %, expected 5 % or less",
	}
	if report.Outcome != pipeline.Complete || !slices.Equal(report.Warnings, want) {
		t.Fatalf("got %s with the warnings\n%s\nwant Complete with\n%s", report.Outcome, strings.Join(report.Warnings, "\n"), strings.Join(want, "\n"))
	}
}

// The part k of the bore is k - 0.5 % too small, so the parts 6 to 20 are out of the limit.
func TestOnlyTheWorstPatchAreasAreInTheList(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	pipe.snap = flowtest.DividedPipeSnapshot(0.010, 0.014, 0.100, 4, 5)
	pipe.study = flowtest.PipeStudy(pipe.snap)
	pipe.study.Mesh.Layers = 0
	patches := []flowtest.MeshPatch{{Name: "L0001", Faces: 2, AreaM2: pipeLidM2}, {Name: "L0002", Faces: 2, AreaM2: pipeLidM2}}
	for i := range 20 {
		part := 1 - (float64(i)+0.5)/100
		patches = append(patches, flowtest.MeshPatch{Name: fmt.Sprintf("F%04d", i+1), Faces: 3, AreaM2: part * domain.Area(pipe.snap.Faces[i])})
	}
	pipe.meshOf(patches...)
	warnings := pipe.run(t, context.Background(), 1).Warnings
	if len(warnings) != 11 || !strings.Contains(warnings[0], "F0020 ") || !strings.Contains(warnings[9], "F0011 ") || !strings.Contains(warnings[10], "15 patches") {
		t.Fatalf("got the warnings\n%s\nwant F0020 to F0011 and the number of 15 patches", strings.Join(warnings, "\n"))
	}
}
