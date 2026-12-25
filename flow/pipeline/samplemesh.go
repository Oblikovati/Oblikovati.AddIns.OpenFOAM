// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"fmt"
	"io"
	"path/filepath"
	"slices"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/study"
)

// sampledMesh takes the openings and the walls from the mesh and the surface of the case, because
// they are those of the result.
func (r *caseRun) sampledMesh(solved Report) (casegen.SampledMesh, error) {
	mesh := casegen.SampledMesh{Cells: solved.Mesh.Cells, SurfaceCellM: solved.SurfaceCellM}
	patches, err := r.meshPatches()
	if err != nil {
		return mesh, err
	}
	regions, err := r.surfaceRegions()
	if err != nil {
		return mesh, err
	}
	mesh.Walls = wetWalls(patches)
	mesh.Openings, err = wetOpenings(patches, regions)
	return mesh, err
}

// wetWalls are the faces of the part that have faces in the mesh. The others are outside the
// fluid.
func wetWalls(patches []PatchCount) []study.PatchID {
	var walls []study.PatchID
	for _, patch := range patches {
		if id := study.PatchID(patch.Name); id.Kind() == study.PatchFace && patch.Faces > 0 {
			walls = append(walls, id)
		}
	}
	return walls
}

// wetOpenings are the openings that have faces in the mesh.
func wetOpenings(patches []PatchCount, regions []domain.Region) (map[study.PatchID]casegen.SampledOpening, error) {
	openings := map[study.PatchID]casegen.SampledOpening{}
	for _, patch := range patches {
		id := study.PatchID(patch.Name)
		if id.Kind() != study.PatchOpening || patch.Faces == 0 {
			continue
		}
		corners, err := openingCorners(regions, id)
		if err != nil {
			return nil, err
		}
		openings[id] = casegen.SampledOpening{Faces: patch.Faces, Corners: corners}
	}
	return openings, nil
}

func (r *caseRun) surfaceRegions() (regions []domain.Region, err error) {
	err = readFile(filepath.Join(r.folder, filepath.FromSlash(casegen.SurfacePath)), func(surface io.Reader) (err error) {
		if regions, err = domain.ReadSTL(surface); err != nil {
			return fmt.Errorf("%s: %w", casegen.SurfacePath, err)
		}
		return nil
	})
	return regions, err
}

func openingCorners(regions []domain.Region, id study.PatchID) ([]domain.Point, error) {
	i := slices.IndexFunc(regions, func(region domain.Region) bool { return region.Patch == id })
	if i < 0 {
		return nil, fmt.Errorf("%s has no solid %s, expected one for each opening of the mesh", casegen.SurfacePath, id)
	}
	var corners []domain.Point
	for _, triangle := range regions[i].Triangles {
		corners = append(corners, triangle[:]...)
	}
	return corners, nil
}
