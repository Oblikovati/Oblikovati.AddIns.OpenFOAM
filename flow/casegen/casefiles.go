// SPDX-License-Identifier: GPL-3.0-or-later

// Package casegen changes a study and its closed surface into the files of an
// OpenFOAM case.
package casegen

import (
	"bytes"
	"errors"
	"fmt"
	"math"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/foamdict"
	"oblikovati.org/flow/flow/study"
)

// File is one file of a case. Path is relative to the case folder and uses '/'.
type File struct {
	Path    string
	Content []byte
}

// SourceMap relates a place in the case, for example "0/U/boundaryField/F0003",
// to the condition ID or the patch ID that it comes from.
type SourceMap map[string]string

// Case is all files of a case and their relation to the study.
type Case struct {
	Files   []File
	Sources SourceMap
}

// Input is all that the case files are made from. Surface comes from
// domain.Assemble, and Seeds comes from domain.FindSeeds with Sizing.SurfaceM.
type Input struct {
	Study    study.Study
	Snapshot domain.Snapshot
	Surface  domain.Surface
	Seeds    domain.Seeds
	Ranks    int
}

// The files that name each other. The mesher looks for both in constant/triSurface.
const (
	surfaceFile = "domain.stl"
	featureFile = "features.obj"
)

// MeshFiles gives the files that blockMesh, snappyHexMesh, and checkMesh need for
// the mesh, without system/controlDict. The size comes from Size for the same
// study and surface.
//
//	files, err := casegen.MeshFiles(in, size)
func MeshFiles(in Input, size Sizing) ([]File, error) {
	if err := checkMeshInput(in, size); err != nil {
		return nil, err
	}
	geometry, err := geometryFiles(in)
	if err != nil {
		return nil, err
	}
	dictionaries, err := meshDictionaries(in, size)
	if err != nil {
		return nil, err
	}
	return append(geometry, dictionaries...), nil
}

// checkMeshInput finds parts that were not made for each other. The mesher gives
// no message for an outside point that is not in its background mesh: it then
// finds no leak.
func checkMeshInput(in Input, size Sizing) error {
	if !(size.BackgroundM > 0) || math.IsInf(size.BackgroundM, 0) || min(size.Counts[0], size.Counts[1], size.Counts[2]) < 1 {
		return fmt.Errorf("the sizing has a background cell of %g m and the counts %v, expected the result of Size", size.BackgroundM, size.Counts)
	}
	if len(in.Surface.Regions) == 0 {
		return errors.New("the surface has no regions, expected the result of domain.Assemble")
	}
	low, high := backgroundBox(in.Surface, size)
	if !boxHas(low, high, in.Seeds.Outside) || boxHas(in.Surface.Min, in.Surface.Max, in.Seeds.Outside) {
		return fmt.Errorf("the outside point %v is not between the part and the edge of the background mesh, expected a point outside %v to %v and in %v to %v",
			in.Seeds.Outside, in.Surface.Min, in.Surface.Max, low, high)
	}
	if !boxHas(in.Surface.Min, in.Surface.Max, in.Seeds.Inside) {
		return fmt.Errorf("the inside point %v is not in the box of the part, expected a point in %v to %v", in.Seeds.Inside, in.Surface.Min, in.Surface.Max)
	}
	return nil
}

// boxHas is false for a point that is not a number.
func boxHas(low, high, p domain.Point) bool {
	for axis := range p {
		if !(p[axis] >= low[axis] && p[axis] <= high[axis]) {
			return false
		}
	}
	return true
}

func geometryFiles(in Input) ([]File, error) {
	var surface, features bytes.Buffer
	if err := domain.WriteSTL(&surface, in.Surface); err != nil {
		return nil, fmt.Errorf("write %s: %w", surfaceFile, err)
	}
	if err := domain.WriteFeatureOBJ(&features, in.Snapshot); err != nil {
		return nil, fmt.Errorf("write %s: %w", featureFile, err)
	}
	return []File{
		{"constant/triSurface/" + surfaceFile, surface.Bytes()},
		{"constant/triSurface/" + featureFile, features.Bytes()},
	}, nil
}

func meshDictionaries(in Input, size Sizing) ([]File, error) {
	var files []File
	for _, d := range []struct {
		object string
		root   foamdict.Dict
	}{
		{"blockMeshDict", blockMeshDict(in.Surface, size)},
		{"snappyHexMeshDict", snappyHexMeshDict(in, size)},
		{"meshQualityDict", meshQualityDict(size)},
	} {
		text, err := foamdict.Render("dictionary", d.object, d.root)
		if err != nil {
			return nil, err
		}
		files = append(files, File{"system/" + d.object, text})
	}
	return files, nil
}
