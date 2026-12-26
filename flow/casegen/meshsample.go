// SPDX-License-Identifier: GPL-3.0-or-later

package casegen

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"path"
	"slices"
	"strconv"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/foamdict"
)

// MeshWalls is the surface name used by MeshViewFile when sampling all mesh walls.
const MeshWalls = "walls"

const meshSamplePrefix = "flowMesh"

// meshKeyFiles are the case files that completely determine the generated mesh.
var meshKeyFiles = []string{
	"system/blockMeshDict",
	"system/snappyHexMeshDict",
	"system/meshQualityDict",
	SurfacePath,
	"constant/triSurface/" + featureFile,
}

// MeshKey returns a version-scoped digest of the mesh inputs of c: blockMeshDict,
// snappyHexMeshDict, meshQualityDict, domain.stl, and features.obj. Changes to boundary
// values or solver stop rules keep the key unchanged.
//
//	key := casegen.MeshKey(made, 2606) // "2606:<sha256>"
func MeshKey(c Case, version int) string {
	h := sha256.New()
	for _, want := range meshKeyFiles {
		var content []byte
		if i := slices.IndexFunc(c.Files, func(f File) bool { return f.Path == want }); i >= 0 {
			content = c.Files[i].Content
		}
		_, _ = h.Write([]byte(want))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(strconv.Itoa(len(content))))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write(content)
	}
	return fmt.Sprintf("%d:%s", version, hex.EncodeToString(h.Sum(nil)))
}

// MeshViewFile builds the postProcess dictionary that writes the un-triangulated mesh
// polygons at time 0, for either all mesh patches (when section is nil) or the cut cells
// of section. It returns the file and the surface name inside it.
//
//	file, name, err := casegen.MeshViewFile(nil)
func MeshViewFile(section *PlaneSample) (File, string, error) {
	name, surface, err := meshSurfaceSpec(section)
	if err != nil {
		return File{}, "", err
	}
	draft, err := renderMeshView(meshSamplePrefix, name, surface)
	if err != nil {
		return File{}, "", err
	}
	sum := sha256.Sum256(draft.Content)
	obj := meshSamplePrefix + "_" + hex.EncodeToString(sum[:])[:requestDigestLen]
	file, err := renderMeshView(obj, name, surface)
	return file, name, err
}

// MeshViewStep returns the postProcess step that samples time 0 with request, working
// even when no solver solution exists.
//
//	step := casegen.MeshViewStep(file)
func MeshViewStep(request File) Step {
	return Step{Program: "postProcess", Args: []string{"-dict", request.Path, "-fields", "(" + FieldPressure + ")", "-time", "0"}}
}

// MeshViewFolder returns the postProcessing output folder of a mesh view request,
// relative to the case folder.
//
//	folder := casegen.MeshViewFolder(file)
func MeshViewFolder(request File) string {
	return path.Join("postProcessing", path.Base(request.Path))
}

// MeshSurfaceFile returns the VTP path written at time 0 for surface name, relative to
// the case folder.
//
//	vtpPath := casegen.MeshSurfaceFile(file, casegen.MeshWalls)
func MeshSurfaceFile(request File, name string) string {
	return path.Join("postProcessing", path.Base(request.Path), "0", name+".vtp")
}

func meshSurfaceSpec(section *PlaneSample) (string, foamdict.Dict, error) {
	if section == nil {
		return MeshWalls, meshWallsSurface(), nil
	}
	p := *section
	p.Name = cmp.Or(p.Name, "section")
	if err := checkMeshPlane(p); err != nil {
		return "", foamdict.Dict{}, err
	}
	return p.Name, meshPlaneSurface(p), nil
}

func checkMeshPlane(p PlaneSample) error {
	if err := checkUniqueNames([]string{p.Name}, "mesh section"); err != nil {
		return err
	}
	for _, v := range slices.Concat(p.Origin[:], p.Normal[:]) {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("mesh plane %q has origin %v m and normal %v, expected finite numbers", p.Name, p.Origin, p.Normal)
		}
	}
	if p.Normal == (domain.Point{}) {
		return fmt.Errorf("mesh plane %q has normal %v, expected a direction with length above 0", p.Name, p.Normal)
	}
	if math.IsNaN(p.SizeM) || math.IsInf(p.SizeM, 0) || p.SizeM < 0 {
		return fmt.Errorf("mesh plane %q has size %g m, expected 0 or a finite positive number", p.Name, p.SizeM)
	}
	return nil
}

func meshWallsSurface() foamdict.Dict {
	return entryType("patch").
		With("patches", foamdict.List{foamdict.Text(".*")}).
		With("interpolate", foamdict.Switch(false)).
		With("triangulate", foamdict.Switch(false))
}

func meshPlaneSurface(p PlaneSample) foamdict.Dict {
	return planeDict("plane", p, false, "triangulate", false)
}

func renderMeshView(name, surfaceName string, surface foamdict.Dict) (File, error) {
	fn := functionObject("surfaces", "sampling").
		With("writeControl", foamdict.Word("writeTime")).
		With("fields", sampledFields([]string{FieldPressure})).
		With("interpolationScheme", foamdict.Word("cellPoint")).
		With("surfaceFormat", foamdict.Word("vtp")).
		With("surfaces", foamdict.Dict{}.With(surfaceName, surface))
	files, err := renderFiles([]dictionaryFile{{"system", "dictionary", name, foamdict.Dict{}.With("functions", foamdict.Dict{}.With(name, fn))}})
	if err != nil {
		return File{}, err
	}
	return files[0], nil
}
