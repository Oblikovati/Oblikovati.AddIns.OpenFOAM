// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/pipeline"
)

const badFaceVTP = "<VTKFile type='PolyData'><PolyData><Piece NumberOfPoints='4' NumberOfPolys='1'>" +
	"<Points><DataArray type='Float32' Name='Points' NumberOfComponents='3' format='ascii'>0.05 0 0 0.051 0 0 0.051 0.001 0 0.05 0.001 0</DataArray></Points>" +
	"<Polys><DataArray type='Int32' Name='connectivity' NumberOfComponents='1' format='ascii'>0 1 2 3</DataArray>" +
	"<DataArray type='Int32' Name='offsets' NumberOfComponents='1' format='ascii'>4</DataArray></Polys>" +
	"</Piece></PolyData></VTKFile>\n"

const badPointVTP = "<VTKFile type='PolyData'><PolyData><Piece NumberOfPoints='2' NumberOfVerts='2'>" +
	"<Points><DataArray type='Float32' Name='Points' NumberOfComponents='3' format='ascii'>0.05 0 0 0.052 0 0</DataArray></Points>" +
	"<Verts><DataArray type='Int32' Name='connectivity' NumberOfComponents='1' format='ascii'>0 1</DataArray>" +
	"<DataArray type='Int32' Name='offsets' NumberOfComponents='1' format='ascii'>1 2</DataArray></Verts>" +
	"</Piece></PolyData></VTKFile>\n"

func writeCaseFile(t *testing.T, root, studyID, rel, content string) {
	t.Helper()
	store, err := pipeline.OpenStore(root)
	if err != nil {
		t.Fatal(err)
	}
	folder, err := store.CaseFolder(studyID)
	if err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(folder, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestEachBadSetIsRead(t *testing.T) {
	root := t.TempDir()
	writeCaseFile(t, root, "S1", "postProcessing/constant/nonOrthoFaces/nonOrthoFaces.vtp", badFaceVTP)
	writeCaseFile(t, root, "S1", "postProcessing/constant/zeroVolumeCells/zeroVolumeCells.vtp", badPointVTP)
	sets, err := pipeline.FindBadFaces(root, "S1")
	if err != nil {
		t.Fatalf("FindBadFaces: %v", err)
	}
	if len(sets) != 2 || sets[0].Set != "nonOrthoFaces" || sets[1].Set != "zeroVolumeCells" {
		t.Fatalf("got %+v, want nonOrthoFaces and zeroVolumeCells", sets)
	}
	if len(sets[0].Shape.Triangles) != 2 || len(sets[1].Shape.Points) != 2 {
		t.Errorf("got %d triangles and %d points, want 2 and 2", len(sets[0].Shape.Triangles), len(sets[1].Shape.Points))
	}
}

func TestLeakPathIsNoBadSet(t *testing.T) {
	root := t.TempDir()
	writeCaseFile(t, root, "S1", "postProcessing/constant/leakPath.vtp", flowtest.TracksFile(0.1))
	sets, err := pipeline.FindBadFaces(root, "S1")
	if err != nil {
		t.Fatalf("FindBadFaces: %v", err)
	}
	if len(sets) != 0 {
		t.Fatalf("got %+v, want leakPath.vtp ignored", sets)
	}
}

func TestFindLeakPath(t *testing.T) {
	root := t.TempDir()
	if _, err := pipeline.FindLeakPath(root, "S1"); err == nil || !strings.Contains(err.Error(), "leakPath.vtp") {
		t.Fatalf("missing file: got err=%v, want error naming leakPath.vtp", err)
	}
	writeCaseFile(t, root, "S1", "postProcessing/constant/leakPath.vtp", "not xml")
	if _, err := pipeline.FindLeakPath(root, "S1"); err == nil || !strings.Contains(err.Error(), "leakPath.vtp") {
		t.Fatalf("damaged file: got err=%v, want error naming leakPath.vtp", err)
	}
	onePoint := "<VTKFile type='PolyData'><PolyData><Piece NumberOfPoints='1'>" +
		"<Points><DataArray type='Float32' Name='Points' NumberOfComponents='3' format='ascii'>0 0 0</DataArray></Points>" +
		"</Piece></PolyData></VTKFile>\n"
	writeCaseFile(t, root, "S1", "postProcessing/constant/leakPath.vtp", onePoint)
	if _, err := pipeline.FindLeakPath(root, "S1"); err == nil || !strings.Contains(err.Error(), "expected at least 2 points") {
		t.Fatalf("1-point file: got err=%v, want error about at least 2 points", err)
	}
	writeCaseFile(t, root, "S2", "postProcessing/constant/leakPath.vtp", flowtest.TracksFile(0.1))
	path, err := pipeline.FindLeakPath(root, "S2")
	if err != nil {
		t.Fatalf("valid file: %v", err)
	}
	if len(path.Points) < 2 || len(path.Lines) == 0 {
		t.Errorf("got %d points and %d lines, want a leak path", len(path.Points), len(path.Lines))
	}
}

func TestRefusedMeshRunsWithItsKey(t *testing.T) {
	badLog := "    cells:            23124\n" +
		"    Mesh non-orthogonality Max: 100.8241387 average: 7.087624667\n" +
		" ***Number of non-orthogonality errors: 1.\n" +
		"    Max skewness = 2.545581599 OK.\n" +
		"Failed 1 mesh checks.\nEnd\n"
	pipe := newScriptedPipe(t, 1)
	pipe.change("checkMesh", func(s *flowtest.Script) { s.Log = badLog })
	first := pipe.run(t, context.Background(), 1)
	if first.Outcome != pipeline.Failed || first.Mesh.OK || first.MeshKey == "" {
		t.Fatalf("first run: outcome=%s ok=%v key=%q", first.Outcome, first.Mesh.OK, first.MeshKey)
	}
	// Permitting the refused mesh by its exact key lets the solve run, with a warning and Mesh.OK == false.
	pipe.study.Mesh.RefusedMesh = first.MeshKey
	second := pipe.run(t, context.Background(), 1)
	if second.Outcome != pipeline.Complete {
		t.Fatalf("second run: outcome=%s, want Complete", second.Outcome)
	}
	if second.Mesh.OK {
		t.Error("second run: Mesh.OK must stay false")
	}
	wantWarn := "checkMesh does not accept the mesh, and the user permitted this run"
	if !slices.Contains(second.Warnings, wantWarn) {
		t.Errorf("second run: warnings=%q, want %q", second.Warnings, wantWarn)
	}
	// Changing the mesh invalidates the key, so checkMesh refuses it again.
	pipe.study.Mesh.CellsAcrossOpening = 16
	third := pipe.run(t, context.Background(), 1)
	if third.Outcome != pipeline.Failed {
		t.Fatalf("third run after mesh change: outcome=%s, want Failed", third.Outcome)
	}
}

func TestMeshViewWorksAfterCheckMeshFailure(t *testing.T) {
	badLog := "    cells: 23124\n ***Error in face pyramids: 1 faces are incorrectly oriented.\nFailed 1 mesh checks.\nEnd\n"
	pipe := newScriptedPipe(t, 1)
	pipe.change("checkMesh", func(s *flowtest.Script) { s.Log = badLog })
	report := pipe.run(t, context.Background(), 1)
	if report.Outcome != pipeline.Failed {
		t.Fatalf("run: report=%+v", report)
	}
	shapes, err := pipe.engine.MeshView(context.Background(), pipe.study.ID, nil)
	if err != nil {
		t.Fatalf("MeshView walls: %v", err)
	}
	if len(shapes[casegen.MeshWalls].Edges) == 0 {
		t.Errorf("got %d edges on walls mesh view, want > 0", len(shapes[casegen.MeshWalls].Edges))
	}
	sec := &casegen.PlaneSample{Name: "mid", Origin: domain.Point{0.05, 0, 0}, Normal: domain.Point{1, 0, 0}}
	cut, err := pipe.engine.MeshView(context.Background(), pipe.study.ID, sec)
	if err != nil {
		t.Fatalf("MeshView section: %v", err)
	}
	if len(cut["mid"].Edges) == 0 {
		t.Errorf("got %d edges on section mesh view, want > 0", len(cut["mid"].Edges))
	}
	// Verify postProcess ran with -time 0.
	if !slices.ContainsFunc(pipe.runner.Commands(), func(cmd string) bool { return strings.Contains(cmd, "-time 0") }) {
		t.Errorf("commands %q did not invoke postProcess with -time 0", pipe.runner.Commands())
	}
}
