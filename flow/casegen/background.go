// SPDX-License-Identifier: GPL-3.0-or-later

package casegen

import (
	"math"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/foamdict"
)

// marginCells is the smallest distance from the part to the edge of the
// background mesh, in background cells.
const marginCells = 3

// lowMargins is the distance on the low side of each axis. The outside point is
// 1.5 cells below the part, and with a margin of 3 cells it would be in the center
// of a cell and, after a refinement, on a face. Multiples of 1/3, 1/5, and 1/7 stay
// away from the faces and the center planes at each refinement level. The parts are
// different, so that the point is also not on a diagonal of a cell.
var lowMargins = [3]float64{marginCells + 1.0/3, marginCells + 1.0/5, marginCells + 1.0/7}

// backgroundCounts gives whole numbers. They can be too large for an int.
func backgroundCounts(surface domain.Surface, backgroundM float64) [3]float64 {
	var counts [3]float64
	for axis := range counts {
		part := (surface.Max[axis] - surface.Min[axis]) / backgroundM
		counts[axis] = math.Ceil(part + lowMargins[axis] + marginCells)
	}
	return counts
}

// backgroundBox gives the corners of the background mesh. All its cells are cubes.
func backgroundBox(surface domain.Surface, size Sizing) (low, high domain.Point) {
	for axis := range low {
		low[axis] = surface.Min[axis] - float64(lowMargins[axis]*size.BackgroundM)
		high[axis] = low[axis] + float64(float64(size.Counts[axis])*size.BackgroundM)
	}
	return low, high
}

func blockMeshDict(surface domain.Surface, size Sizing) foamdict.Dict {
	low, high := backgroundBox(surface, size)
	counts := foamdict.List{foamdict.Integer(size.Counts[0]), foamdict.Integer(size.Counts[1]), foamdict.Integer(size.Counts[2])}
	block := foamdict.Sequence{
		foamdict.Word("hex"), integers(0, 1, 2, 3, 4, 5, 6, 7), counts,
		foamdict.Word("simpleGrading"), integers(1, 1, 1),
	}
	return foamdict.Dict{}.
		With("scale", foamdict.Integer(1)).
		With("vertices", boxVertices(low, high)).
		With("blocks", foamdict.List{block}).
		With("boundary", foamdict.List{foamdict.Word("background"), backgroundPatch()})
}

// boxVertices gives the corners in the order of a hex block: the bottom
// counterclockwise, then the top.
func boxVertices(low, high domain.Point) foamdict.List {
	var vertices foamdict.List
	for _, z := range []float64{low[2], high[2]} {
		vertices = append(vertices,
			foamdict.Vector{low[0], low[1], z}, foamdict.Vector{high[0], low[1], z},
			foamdict.Vector{high[0], high[1], z}, foamdict.Vector{low[0], high[1], z})
	}
	return vertices
}

// backgroundPatch has the six sides of the box. The mesher removes this patch,
// because no cell in the fluid touches it.
func backgroundPatch() foamdict.Dict {
	return foamdict.Dict{}.
		With("type", foamdict.Word("patch")).
		With("faces", foamdict.List{
			integers(0, 3, 2, 1), integers(4, 5, 6, 7), integers(0, 1, 5, 4),
			integers(3, 7, 6, 2), integers(0, 4, 7, 3), integers(1, 2, 6, 5),
		})
}

func integers(values ...int) foamdict.List {
	list := make(foamdict.List, len(values))
	for i, v := range values {
		list[i] = foamdict.Integer(v)
	}
	return list
}
