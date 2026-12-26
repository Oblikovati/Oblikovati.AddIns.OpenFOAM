// SPDX-License-Identifier: GPL-3.0-or-later

package casegen_test

import (
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
)

func generatedPipe(t *testing.T, edit func(*casegen.Input)) casegen.Case {
	t.Helper()
	in := flowtest.PipeInput()
	edit(&in)
	made, err := casegen.Generate(in)
	if err != nil {
		t.Fatal(err)
	}
	return made
}

func TestKeyChangesWithTheMesh(t *testing.T) {
	base := generatedPipe(t, unchanged)
	baseKey := casegen.MeshKey(base, 2606)
	if !strings.HasPrefix(baseKey, "2606:") {
		t.Fatalf("got key %q, want prefix \"2606:\"", baseKey)
	}
	if otherVer := casegen.MeshKey(base, 2612); otherVer == baseKey || !strings.HasPrefix(otherVer, "2612:") {
		t.Errorf("version change: got %q, want different key starting with 2612:", otherVer)
	}
	finer := generatedPipe(t, func(in *casegen.Input) { in.Study.Mesh.CellsAcrossOpening = 16 })
	if casegen.MeshKey(finer, 2606) == baseKey {
		t.Error("changing CellsAcrossOpening did not change MeshKey")
	}
	layers := generatedPipe(t, func(in *casegen.Input) { in.Study.Mesh.Layers = 1 })
	if casegen.MeshKey(layers, 2606) == baseKey {
		t.Error("changing Layers did not change MeshKey")
	}
	// Changing feature edges (features.obj) must also change MeshKey.
	withFeatures := generatedPipe(t, unchanged)
	for i := range withFeatures.Files {
		if withFeatures.Files[i].Path == "constant/triSurface/features.obj" {
			withFeatures.Files[i].Content = append(append([]byte(nil), withFeatures.Files[i].Content...), []byte("\nv 0 0 0\n")...)
		}
	}
	if casegen.MeshKey(withFeatures, 2606) == baseKey {
		t.Error("changing features.obj did not change MeshKey")
	}
}

func TestKeyStaysWithTheSpeed(t *testing.T) {
	base := generatedPipe(t, unchanged)
	faster := generatedPipe(t, func(in *casegen.Input) {
		in.Study.Conditions[0].Value.Value *= 2
		in.Study.Stop.MaxIterations = 500
	})
	if a, b := casegen.MeshKey(base, 2606), casegen.MeshKey(faster, 2606); a != b {
		t.Errorf("inlet speed or stop rules changed MeshKey: %q vs %q", a, b)
	}
}

func TestMeshViewFileForWallsAndSection(t *testing.T) {
	walls, name, err := casegen.MeshViewFile(nil)
	if err != nil || name != casegen.MeshWalls {
		t.Fatalf("walls: name=%q err=%v", name, err)
	}
	text := string(walls.Content)
	for _, want := range []string{"type patch;", `patches (".*");`, "interpolate false;", "triangulate false;", "fields (p);"} {
		if !strings.Contains(text, want) {
			t.Errorf("walls file missing %q:\n%s", want, text)
		}
	}
	step := casegen.MeshViewStep(walls)
	if step.Program != "postProcess" || !strings.Contains(strings.Join(step.Args, " "), "-time 0") {
		t.Errorf("got step %+v, want postProcess with -time 0", step)
	}

	sec := &casegen.PlaneSample{Name: "mid", Origin: domain.Point{0.05, 0, 0}, Normal: domain.Point{0, 0, 1}, SizeM: 0.04}
	planeFile, planeName, err := casegen.MeshViewFile(sec)
	if err != nil || planeName != "mid" {
		t.Fatalf("plane: name=%q err=%v", planeName, err)
	}
	planeText := string(planeFile.Content)
	for _, want := range []string{"type plane;", "point (0.05 0 0);", "normal (0 0 1);", "bounds (", "interpolate false;", "triangulate false;"} {
		if !strings.Contains(planeText, want) {
			t.Errorf("plane file missing %q:\n%s", want, planeText)
		}
	}
	if _, _, err := casegen.MeshViewFile(&casegen.PlaneSample{Name: "bad", Normal: domain.Point{}}); err == nil {
		t.Error("expected error for zero normal")
	}
}
