// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import (
	"cmp"
	"fmt"
	"slices"
)

// directedEdge goes between two vertices in the direction of its triangle.
type directedEdge struct{ from, to int }

func (e directedEdge) reversed() directedEdge { return directedEdge{e.to, e.from} }

// BoundaryLoops gives the closed boundary loops of a face as vertex indices, in
// the direction of the triangles, by area with the largest first. On a plane face
// loop 0 is therefore the outer loop, and the others are the holes. A curved face
// has no such guarantee: the outline of a cylinder face of 340 degrees can have a
// smaller area in its mean plane than a window in the face. A closed face, for
// example a sphere, has no loop.
//
//	loops, err := domain.BoundaryLoops(face) // loops[1] is the largest hole
func BoundaryLoops(f Face) ([][]int, error) {
	free, err := boundaryEdges(f)
	if err != nil {
		return nil, fmt.Errorf("face %q: %w", f.Key, err)
	}
	return sortedLoops(f, chainLoops(free)), nil
}

// boundaryEdges gives the edges that exactly one triangle uses.
func boundaryEdges(f Face) ([]directedEdge, error) {
	if err := f.check(); err != nil {
		return nil, err
	}
	edges := weldedEdges(f)
	uses := make(map[directedEdge]int, len(edges))
	for _, e := range edges {
		uses[e]++
	}
	var free []directedEdge
	for _, e := range edges {
		if err := checkEdgeUse(f, e, uses[e], uses[e.reversed()]); err != nil {
			return nil, err
		}
		if uses[e.reversed()] == 0 {
			free = append(free, e)
		}
	}
	return free, nil
}

func checkEdgeUse(f Face, e directedEdge, forward, backward int) error {
	a, b := f.Vertices[e.from], f.Vertices[e.to]
	if forward+backward > 2 {
		return fmt.Errorf("the edge from %v to %v has %d triangles, expected 1 or 2", a, b, forward+backward)
	}
	if forward == 2 {
		return fmt.Errorf("two triangles use the edge from %v to %v in the same direction, expected opposite directions", a, b)
	}
	return nil
}

// weldedEdges gives the edges of all triangles. Vertices with equal coordinates
// have one index, because a face can repeat a vertex along its own seam. A
// triangle that has two equal corners then has no surface and gives no edge.
func weldedEdges(f Face) []directedEdge {
	welded := weldedIndices(f.Vertices)
	edges := make([]directedEdge, 0, 3*len(f.Triangles))
	for _, t := range f.Triangles {
		a, b, c := welded[t[0]], welded[t[1]], welded[t[2]]
		if a == b || b == c || c == a {
			continue
		}
		edges = append(edges, directedEdge{a, b}, directedEdge{b, c}, directedEdge{c, a})
	}
	return edges
}

// weldedIndices gives for each vertex the first index with equal coordinates.
func weldedIndices(vertices []Point) []int {
	first := make(map[Point]int, len(vertices))
	welded := make([]int, len(vertices))
	for i, v := range vertices {
		if _, known := first[v]; !known {
			first[v] = i
		}
		welded[i] = first[v]
	}
	return welded
}

// chainLoops joins the edges to closed loops. Each vertex has as many arriving
// as leaving edges, because each triangle is closed and an interior edge has
// two opposite uses. A walk along the edges therefore always comes back.
func chainLoops(free []directedEdge) [][]int {
	leaving := make(map[int][]int, len(free))
	for _, e := range free {
		leaving[e.from] = append(leaving[e.from], e.to)
	}
	var loops [][]int
	for _, e := range free {
		for len(leaving[e.from]) > 0 {
			loops = append(loops, walkLoops(leaving, e.from)...)
		}
	}
	return loops
}

// walkLoops walks from start until it comes back, and removes the edges that it
// uses. When the path comes to one of its own vertices, the part since then is
// a loop. Two holes that touch in one point thus stay two loops.
func walkLoops(leaving map[int][]int, start int) [][]int {
	var loops [][]int
	path := []int{start}
	for {
		here := path[len(path)-1]
		next := leaving[here][0]
		leaving[here] = leaving[here][1:]
		at := slices.Index(path, next)
		if at < 0 {
			path = append(path, next)
			continue
		}
		loops = append(loops, slices.Clone(path[at:]))
		path = path[:at+1]
		if at == 0 {
			return loops
		}
	}
}

// loopRank is the sort key of a loop. A study stores the number of a loop, so
// the order of equal holes must not come from the last bits of their areas.
// The area therefore has single precision, and the lowest corner decides next.
type loopRank struct {
	loop   []int
	area   float32
	lowest Point
}

func sortedLoops(f Face, loops [][]int) [][]int {
	ranks := make([]loopRank, len(loops))
	for i, loop := range loops {
		points := loopPoints(f, loop)
		ranks[i] = loopRank{loop, float32(loopNormal(points).length() / 2), slices.MinFunc(points, comparePoints)}
	}
	slices.SortStableFunc(ranks, func(a, b loopRank) int {
		return cmp.Or(cmp.Compare(b.area, a.area), comparePoints(a.lowest, b.lowest))
	})
	sorted := make([][]int, len(ranks))
	for i, r := range ranks {
		sorted[i] = r.loop
	}
	return sorted
}

func comparePoints(a, b Point) int { return slices.Compare(a[:], b[:]) }

func loopPoints(f Face, loop []int) []Point {
	points := make([]Point, len(loop))
	for i, v := range loop {
		points[i] = f.Vertices[v]
	}
	return points
}

// loopNormal is normal to the mean plane of a closed loop, and its length is two
// times the area in that plane.
func loopNormal(points []Point) Point {
	var sum Point
	for _, t := range fan(points) {
		sum = sum.plus(triangleNormal(t))
	}
	return sum
}

// fan gives the triangles from the first point to each side of a loop. In a loop that is
// not convex, some of them are turned over, and only the sum of all is correct.
func fan(points []Point) [][3]Point {
	var triangles [][3]Point
	for i := 1; i+1 < len(points); i++ {
		triangles = append(triangles, [3]Point{points[0], points[i], points[i+1]})
	}
	return triangles
}
