// SPDX-License-Identifier: GPL-3.0-or-later

package casegen_test

import (
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/study"
)

// wallRequest asks for the pressure on some patches of the usual pipe. Without a patch it asks
// for all its walls.
func wallRequest(patches ...study.PatchID) casegen.SampleRequest {
	return casegen.SampleRequest{Patches: []casegen.PatchSample{{Name: "walls", Patches: patches}}, Fields: []string{"p"}}
}

// twoWalls is the usual pipe with a second face in the fluid.
func twoWalls() casegen.SampledMesh {
	mesh := pipeSolved()
	mesh.Walls = []study.PatchID{"F0003", "F0001"}
	return mesh
}

func TestPatchSampleInTheDictionary(t *testing.T) {
	file, text := samplingText(t, wallRequest("F0001"), twoWalls())
	wantText(t, text, "type surfaces;", "libs (sampling);", "surfaceFormat vtp;", "fields (p);")
	wantText(t, block(t, text, "patch_walls"), "type patch;", "patches (F0001);", "interpolate true;")
	if got, want := casegen.SampledPatchPath(file, "87", "walls"), strings.Replace(file.Path, "system", "postProcessing", 1)+"/87/patch_walls.vtp"; got != want {
		t.Errorf("got the file %s, want %s", got, want)
	}
}

// The mesh gives the walls, so a face outside the fluid is never in the list. The order of the
// patches makes no different request.
func TestPatchSampleWithoutAPatchHasAllWalls(t *testing.T) {
	all, text := samplingText(t, wallRequest(), twoWalls())
	wantText(t, block(t, text, "patch_walls"), "patches (F0001 F0003);")
	if named, _ := samplingText(t, wallRequest("F0003", "F0001", "F0003"), twoWalls()); named.Path != all.Path {
		t.Errorf("got the files %s and %s for the same patches", named.Path, all.Path)
	}
}

func TestPatchSampleOfAnOpening(t *testing.T) {
	_, text := samplingText(t, wallRequest("L0002"), twoWalls())
	wantText(t, block(t, text, "patch_walls"), "patches (L0002);")
}

func TestUnknownPatchIsRefused(t *testing.T) {
	_, err := casegen.SamplingFile(wallRequest("F0001", "F0002"), twoWalls())
	if err == nil {
		t.Fatal("got no error for a patch that is not in the mesh")
	}
	for _, part := range []string{`"walls"`, `"F0002"`, "F0001, F0003, L0001, L0002"} {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("got the error %q, want one with %s", err, part)
		}
	}
}

func TestPatchSampleNeedsAWall(t *testing.T) {
	if _, err := casegen.SamplingFile(wallRequest(), pipeSolved()); err == nil || !strings.Contains(err.Error(), "0 walls") {
		t.Errorf("got the error %v for a mesh without a wall, want one with the number", err)
	}
}

func TestPatchSampleHasItsOwnName(t *testing.T) {
	req := pipeRequest()
	req.Patches = []casegen.PatchSample{{Name: "Mid"}}
	if _, err := casegen.SamplingFile(req, twoWalls()); err == nil || !strings.Contains(err.Error(), "two times") {
		t.Errorf("got the error %v, want one for the name of the plane", err)
	}
}
