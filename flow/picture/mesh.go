// SPDX-License-Identifier: GPL-3.0-or-later

package picture

import (
	"cmp"
	"slices"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/vtp"
)

// MeshClient is the graphics group for the mesh edges and bad sets.
const MeshClient = "flow.mesh"

const (
	meshLineWidth = 1.0
	badPointSize  = 6.0
)

// Mesh returns the overlay graphics for mesh edges and any bad face or point sets,
// and reports whether edges were trimmed to fit within budget. When the mesh exceeds
// budget, Mesh keeps the budget edges nearest to focus, or to the first bad face/point
// when focus is nil, or to the mesh centroid when there are no bad sets.
//
//	graphics, partial := picture.Mesh(shape, badSets, nil, picture.Budget)
func Mesh(shape vtp.PolyData, bad []pipeline.BadFaces, focus *domain.Point, budget int) (wire.SetClientGraphicsArgs, bool) {
	graphics := wire.SetClientGraphicsArgs{ClientId: MeshClient, Lane: string(types.GraphicsLaneOverlay)}
	edges, partial := selectMeshEdges(shape, bad, focus, budget)
	if len(edges) > 0 {
		graphics.Nodes = append(graphics.Nodes, wire.GraphicsNode{
			Id:         "mesh",
			Primitives: []wire.GraphicsPrimitive{meshEdgePrimitive(shape.Points, edges)},
		})
	}
	for _, set := range bad {
		if node, ok := badSetNode(set); ok {
			graphics.Nodes = append(graphics.Nodes, node)
		}
	}
	return graphics, partial
}

func selectMeshEdges(shape vtp.PolyData, bad []pipeline.BadFaces, focus *domain.Point, budget int) ([][2]int, bool) {
	if len(shape.Edges) <= budget {
		return shape.Edges, false
	}
	if budget <= 0 {
		return nil, len(shape.Edges) > 0
	}
	center := meshFocus(shape, bad, focus)
	return nearestEdges(shape.Points, shape.Edges, center, budget), true
}

func meshFocus(shape vtp.PolyData, bad []pipeline.BadFaces, focus *domain.Point) domain.Point {
	if focus != nil {
		return *focus
	}
	for _, set := range bad {
		if c, ok := firstBadCenter(set.Shape); ok {
			return c
		}
	}
	return pointCentroid(shape.Points)
}

func firstBadCenter(shape vtp.PolyData) (domain.Point, bool) {
	if len(shape.Triangles) > 0 {
		t := shape.Triangles[0]
		a, b, c := shape.Points[t[0]], shape.Points[t[1]], shape.Points[t[2]]
		return domain.Point{(a[0] + b[0] + c[0]) / 3, (a[1] + b[1] + c[1]) / 3, (a[2] + b[2] + c[2]) / 3}, true
	}
	if len(shape.Points) > 0 {
		return domain.Point(shape.Points[0]), true
	}
	return domain.Point{}, false
}

func pointCentroid(points [][3]float64) domain.Point {
	if len(points) == 0 {
		return domain.Point{}
	}
	var sum domain.Point
	for _, p := range points {
		sum[0] += p[0]
		sum[1] += p[1]
		sum[2] += p[2]
	}
	n := float64(len(points))
	return domain.Point{sum[0] / n, sum[1] / n, sum[2] / n}
}

type rankedEdge struct {
	index int
	dist2 float64
}

func nearestEdges(points [][3]float64, edges [][2]int, center domain.Point, budget int) [][2]int {
	ranked := make([]rankedEdge, len(edges))
	for i, e := range edges {
		a, b := points[e[0]], points[e[1]]
		mid := [3]float64{(a[0] + b[0]) / 2, (a[1] + b[1]) / 2, (a[2] + b[2]) / 2}
		ranked[i] = rankedEdge{index: i, dist2: squaredDistance(mid, center)}
	}
	slices.SortFunc(ranked, func(a, b rankedEdge) int {
		return cmp.Or(cmp.Compare(a.dist2, b.dist2), cmp.Compare(a.index, b.index))
	})
	kept := make([][2]int, budget)
	for i := range budget {
		kept[i] = edges[ranked[i].index]
	}
	return kept
}

func meshEdgePrimitive(points [][3]float64, edges [][2]int) wire.GraphicsPrimitive {
	prim := wire.GraphicsPrimitive{Kind: "lines", ColorRole: types.OverlayRoleStock, LineWeight: meshLineWidth}
	remap := make(map[int]int, len(edges))
	for _, e := range edges {
		for _, old := range e {
			idx, seen := remap[old]
			if !seen {
				idx = len(remap)
				remap[old] = idx
				prim.Coordinates = append(prim.Coordinates, shortened(centimetres(points[old]))...)
			}
			prim.Indices = append(prim.Indices, idx)
		}
	}
	return prim
}

func badSetNode(set pipeline.BadFaces) (wire.GraphicsNode, bool) {
	if len(set.Shape.Points) == 0 {
		return wire.GraphicsNode{}, false
	}
	anchor, _ := firstBadCenter(set.Shape)
	label := wire.GraphicsPrimitive{
		Kind: "text", Text: set.Set, Anchor: shortened(centimetres(anchor)),
		FontSize: labelPoints, ColorRole: types.OverlayRoleLoad, LabelCapsule: true, OnTop: true,
	}
	return wire.GraphicsNode{
		Id:         "bad." + set.Set,
		Primitives: []wire.GraphicsPrimitive{badSetGeometry(set.Shape), label},
	}, true
}

func badSetGeometry(shape vtp.PolyData) wire.GraphicsPrimitive {
	coords := make([]float64, 0, len(shape.Points)*3)
	for _, p := range shape.Points {
		coords = append(coords, shortened(centimetres(p))...)
	}
	if len(shape.Triangles) > 0 {
		prim := wire.GraphicsPrimitive{Kind: "triangles", Coordinates: coords, ColorRole: types.OverlayRoleLoad, OnTop: true}
		for _, t := range shape.Triangles {
			prim.Indices = append(prim.Indices, t[:]...)
		}
		return prim
	}
	indices := make([]int, len(shape.Points))
	for i := range shape.Points {
		indices[i] = i
	}
	return wire.GraphicsPrimitive{
		Kind: "points", Coordinates: coords, Indices: indices,
		ColorRole: types.OverlayRoleLoad, PointSize: badPointSize, OnTop: true,
	}
}
