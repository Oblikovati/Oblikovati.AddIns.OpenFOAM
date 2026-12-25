// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import "oblikovati.org/flow/flow/study"

// IsCut tells if a region goes through an opening, so that only a part of it can be
// at the fluid. regions are all regions of the surface. A face is cut when an edge of
// its facets has a point on the lid of an opening, for example a rod that comes out of
// a pipe. The opening is then also cut, because the rod takes a part of its area.
//
// The edges that start or end at a corner of the lid do not count: a wall that ends at
// the opening has such edges, and it is complete at the fluid. A body does not go
// through itself, so no face can be on two sides of an opening in a different way.
//
//	partial := region.IsCut(surface.Regions)
func (r Region) IsCut(regions []Region) bool {
	isLid := r.Patch.Kind() == study.PatchOpening
	for _, other := range regions {
		face, lid := r, other
		if isLid {
			face, lid = other, r
		}
		isPair := face.Patch.Kind() != study.PatchOpening && lid.Patch.Kind() == study.PatchOpening
		if isPair && face.goesThrough(lid) {
			return true
		}
	}
	return false
}

func (r Region) goesThrough(lid Region) bool {
	low, high := box([]Region{lid})
	corners := map[Point]bool{}
	for _, t := range lid.Triangles {
		corners[t[0]], corners[t[1]], corners[t[2]] = true, true, true
	}
	for _, edge := range r.facetEdges() {
		from, to := edge[0], edge[1]
		if corners[from] || corners[to] || isBeside(low, high, from, to) {
			continue
		}
		if _, touches := firstTouch(lid.Triangles, from, to); touches {
			return true
		}
	}
	return false
}

func (r Region) facetEdges() [][2]Point {
	edges := make([][2]Point, 0, 3*len(r.Triangles))
	for _, t := range r.Triangles {
		edges = append(edges, [2]Point{t[0], t[1]}, [2]Point{t[1], t[2]}, [2]Point{t[2], t[0]})
	}
	return edges
}

// isBeside is true for a line that is on one side of a box. It spares the exact test
// for almost all lines.
func isBeside(low, high, from, to Point) bool {
	for axis := range low {
		if max(from[axis], to[axis]) < low[axis] || min(from[axis], to[axis]) > high[axis] {
			return true
		}
	}
	return false
}
