// SPDX-License-Identifier: GPL-3.0-or-later

package casegen

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"oblikovati.org/flow/flow/foamdict"
	"oblikovati.org/flow/flow/study"
)

const patchPrefix = "patch_"

// PatchSample is the surface of some patches as one shape. Without a patch it has all walls
// of the mesh. A patch without faces in the mesh is refused.
type PatchSample struct {
	Name    string
	Patches []study.PatchID
}

// SampledPatchPath is the result file of a PatchSample in the folder of a time, relative to the
// case folder.
//
//	name := casegen.SampledPatchPath(request, "110", "walls")
func SampledPatchPath(request File, time, name string) string {
	return path.Join("postProcessing", path.Base(request.Path), time, patchPrefix+name+".vtp")
}

// from gives the patches in one order, so that equal requests make equal files. An empty list
// becomes the walls of the mesh, and never the group "wall" of OpenFOAM: that one also has
// patches without faces.
func (s PatchSample) from(mesh SampledMesh) []study.PatchID {
	patches := s.Patches
	if len(patches) == 0 {
		patches = mesh.Walls
	}
	return slices.Compact(slices.Sorted(slices.Values(patches)))
}

// patchSurface interpolates to the points, because the display gives a color to each point.
func patchSurface(s PatchSample, mesh SampledMesh) foamdict.Dict {
	var names foamdict.List
	for _, patch := range s.from(mesh) {
		names = append(names, foamdict.Word(patch))
	}
	return entryType("patch").With("patches", names).With("interpolate", foamdict.Switch(true))
}

func checkPatchSample(s PatchSample, mesh SampledMesh) error {
	patches := s.from(mesh)
	if len(patches) == 0 {
		return fmt.Errorf("patches %q: the mesh has 0 walls, expected one or more faces in the fluid", s.Name)
	}
	present := slices.Sorted(slices.Values(slices.Concat(mesh.Walls, mesh.openingIDs())))
	for _, patch := range patches {
		if !slices.Contains(present, patch) {
			return fmt.Errorf("patches %q: %q is not in the mesh, expected one of %s", s.Name, patch, patchNames(present))
		}
	}
	return nil
}

func patchNames(patches []study.PatchID) string {
	names := make([]string, len(patches))
	for i, patch := range patches {
		names[i] = string(patch)
	}
	return strings.Join(names, ", ")
}
