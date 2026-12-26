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
// to the condition or the patch that it comes from. Other places, for example
// "system/controlDict/endTime", have the field of the study in the form of
// study.Finding.Target. The place with the longest path is the nearest source.
type SourceMap map[string]study.Source

// Case is all files of a case, their relation to the study, and the sizes of the
// openings, which the checks after the solve need. ReferencePressurePa is the pressure
// that is 0 in the case: add it to each pressure that comes from a file of the solver.
// Ranks is the number of processors that the case is made for. SurfaceCellM is the
// size of the cells at the surface, before the layers. Notices are facts about the study that the
// user must know and that do not stop a run.
type Case struct {
	Ranks               int
	Files               []File
	Sources             SourceMap
	Openings            OpeningSizes
	ReferencePressurePa float64
	SurfaceCellM        float64
	Notices             []study.Finding
}

// OpeningSizes are the hydraulic diameter and the area of each opening. They are
// measured on the lids, and not on the faces that have the holes.
type OpeningSizes struct{ DiameterM, AreaM2 map[study.PatchID]float64 }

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

// SurfacePath is the closed surface of the fluid in the case, for domain.ReadSTL.
const SurfacePath = "constant/triSurface/" + surfaceFile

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
		{SurfacePath, surface.Bytes()},
		{"constant/triSurface/" + featureFile, features.Bytes()},
	}, nil
}

func meshDictionaries(in Input, size Sizing) ([]File, error) {
	return renderFiles([]dictionaryFile{
		{"system", "dictionary", "blockMeshDict", blockMeshDict(in.Surface, size)},
		{"system", "dictionary", "snappyHexMeshDict", snappyHexMeshDict(in, size)},
		{"system", "dictionary", "meshQualityDict", meshQualityDict(finestCellM(in.Study.Mesh, size.SurfaceM))},
	})
}

// dictionaryFile is a dictionary before it is text. Its object is its file name.
type dictionaryFile struct {
	folder, class, object string
	root                  foamdict.Dict
}

func renderFiles(dictionaries []dictionaryFile) ([]File, error) {
	files := make([]File, len(dictionaries))
	for i, d := range dictionaries {
		text, err := foamdict.Render(d.class, d.object, d.root)
		if err != nil {
			return nil, err
		}
		files[i] = File{d.folder + "/" + d.object, text}
	}
	return files, nil
}
