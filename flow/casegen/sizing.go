// SPDX-License-Identifier: GPL-3.0-or-later

package casegen

import (
	"fmt"
	"math"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/study"
)

// Sizing is the size of the cells and the size of the background mesh. Counts are
// the background cells along x, y, and z. FirstLayerM is the thickness of the
// layer cell at the wall, and 0 without layers. EstimatedCells is the largest number
// of cells during the mesher run, and not the number in the final mesh, which is
// smaller.
type Sizing struct {
	BackgroundM, SurfaceM, FirstLayerM float64
	Counts                             [3]int
	EstimatedCells                     int
}

// Size calculates the cells from the smallest opening and not from the size of
// the part, so that the flow in each opening has sufficient cells. It refuses a
// mesh request that study.Check refuses, and a mesh above the limit of the study.
//
//	size, err := casegen.Size(s, surface, 0.010)
func Size(s study.Study, surface domain.Surface, smallestOpeningM float64) (Sizing, error) {
	if err := checkSizeInput(s, smallestOpeningM); err != nil {
		return Sizing{}, err
	}
	size := Sizing{SurfaceM: SurfaceCellM(s.Mesh, smallestOpeningM)}
	size.BackgroundM = math.Ldexp(size.SurfaceM, s.Mesh.SurfaceLevel)
	size.FirstLayerM = firstLayer(s.Mesh, size.SurfaceM)
	counts := backgroundCounts(surface, size.BackgroundM)
	cells := estimateCells(s.Mesh, surface, counts, size.SurfaceM)
	if !(cells <= float64(s.Mesh.MaxCells)) { // the negated form also refuses NaN
		return Sizing{}, fmt.Errorf("the mesh needs approximately %.0f cells, expected %d or less: use fewer cells across the opening or a higher limit",
			cells, s.Mesh.MaxCells)
	}
	size.EstimatedCells = int(cells)
	for axis, count := range counts { // no count is above the estimate, so each fits
		size.Counts[axis] = int(count)
	}
	return size, nil
}

// SurfaceCellM gives the edge of a cell at the surface, before the layers. It does not check the
// request.
//
//	cellM := casegen.SurfaceCellM(s.Mesh, 0.010)
func SurfaceCellM(mesh study.MeshRequest, smallestOpeningM float64) float64 {
	return smallestOpeningM / float64(mesh.CellsAcrossOpening)
}

func checkSizeInput(s study.Study, smallestOpeningM float64) error {
	for _, f := range study.Check(s) {
		if f.Code == study.CodeMeshRange {
			return fmt.Errorf("the mesh request cannot be used: %s", f.Message)
		}
	}
	if !(smallestOpeningM > 0) || math.IsInf(smallestOpeningM, 0) {
		return fmt.Errorf("the smallest opening is %g m, expected a finite length above 0", smallestOpeningM)
	}
	return nil
}

// firstLayer goes from the last layer to the wall. It divides in steps, because
// math.Pow does not give equal digits on all processors.
func firstLayer(mesh study.MeshRequest, surfaceM float64) float64 {
	if mesh.Layers == 0 {
		return 0
	}
	thickness := float64(lastLayerPart * surfaceM)
	for range mesh.Layers - 1 {
		thickness /= mesh.LayerGrowth
	}
	return thickness
}

func areaOf(surface domain.Surface) float64 {
	area := 0.0
	for _, r := range surface.Regions {
		area += r.AreaM2
	}
	return area
}

// BandCells is the number of cells of one level on a line through the surface.
// It is a measured value: pipes with 4 to 48 cells across the bore and levels from
// 1 to 6 gave 1.5 to 3.5 in OpenFOAM v2512 with the cellsBetweenLevels of this package.
// An elbow gave 2.6 (solvertest, TestElbow).
const BandCells = 4

// estimateCells gives the largest number of cells that the mesher has at one
// time. It is the sum of three parts:
//
//   - the background cells of the box,
//   - for each level a band of BandCells at the surface, thus BandCells times the
//     area divided by the area of a cell face,
//   - the layer cells on all of the surface.
//
// The first two parts together are not more than the box full of surface cells.
// The final mesh is smaller, because the mesher removes the cells that are not in
// the fluid, and because faces outside the fluid get no layers.
func estimateCells(mesh study.MeshRequest, surface domain.Surface, counts [3]float64, surfaceM float64) float64 {
	surfaceFaces := areaOf(surface) / float64(surfaceM*surfaceM)
	box := float64(float64(counts[0]*counts[1]) * counts[2])
	full, cells := box, box
	for level := range mesh.SurfaceLevel {
		full *= 8
		cells += float64(BandCells * math.Ldexp(surfaceFaces, -2*level))
	}
	extra, maxLevel := extraLocalCells(mesh, surface, surfaceM)
	for range maxLevel - mesh.SurfaceLevel {
		full *= 8
	}
	return math.Ceil(min(cells+extra, full) + float64(float64(mesh.Layers)*surfaceFaces))
}
