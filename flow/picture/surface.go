// SPDX-License-Identifier: GPL-3.0-or-later

package picture

import (
	"fmt"
	"math"
	"slices"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/vtp"
)

// SurfaceMesh caches display coordinates, indices, and any budget-reduction mapping for a
// triangle surface so repeated scalar updates on the same mesh update only scalars and legend.
type SurfaceMesh struct {
	id          string
	points      [][3]float64
	triangles   [][3]int
	coordinates []float64
	indices     []int
	pointCube   []int // nil when unreduced; otherwise cube index of each original point
	vertexCount int
	reduced     bool
}

// PrepareSurface builds a reusable display mesh within budget triangles.
//
//	mesh, err := picture.PrepareSurface("walls", poly, picture.Budget)
func PrepareSurface(id string, shape vtp.PolyData, budget int) (SurfaceMesh, error) {
	if len(shape.Triangles) == 0 {
		return SurfaceMesh{}, fmt.Errorf("surface %q has %d points and 0 triangles, expected one or more triangles", id, len(shape.Points))
	}
	display, pointCube, reduced := shape, []int(nil), false
	if len(shape.Triangles) > budget {
		display, pointCube = reduceGeometry(shape, budget)
		reduced = true
		if len(display.Triangles) == 0 {
			return SurfaceMesh{}, fmt.Errorf("surface %q reduced to 0 triangles for budget %d, expected one or more", id, budget)
		}
	}
	return SurfaceMesh{
		id: id, points: shape.Points, triangles: shape.Triangles,
		coordinates: surfaceCoords(display.Points), indices: surfaceIndices(display.Triangles),
		pointCube: pointCube, vertexCount: len(display.Points), reduced: reduced,
	}, nil
}

// SameGeometry reports whether shape has identical points and triangles to the cached mesh.
//
//	if mesh.SameGeometry(nextShape) { /* update scalars only */ }
func (m SurfaceMesh) SameGeometry(shape vtp.PolyData) bool {
	return len(m.points) > 0 && slices.Equal(m.points, shape.Points) && slices.Equal(m.triangles, shape.Triangles)
}

// Reduced reports whether the mesh was decimated to fit the triangle budget.
//
//	isReduced := mesh.Reduced()
func (m SurfaceMesh) Reduced() bool { return m.reduced }

// TriangleCount returns the number of triangles in the prepared display mesh.
//
//	tris := mesh.TriangleCount()
func (m SurfaceMesh) TriangleCount() int { return len(m.indices) / 3 }

// Color computes updated graphics and legend for new point scalar values on the cached mesh.
//
//	graphics, legend, err := mesh.Color(values, shown)
func (m SurfaceMesh) Color(values []float64, s Shown) (wire.SetClientGraphicsArgs, wire.ViewportLegendSpec, error) {
	if err := checkFinite(m.id, values, len(m.points)); err != nil {
		return wire.SetClientGraphicsArgs{}, wire.ViewportLegendSpec{}, err
	}
	shifted, shown := legibleValues(values, s)
	legend := Legend(shifted, shown, m.reduced)
	vertexValues := shifted
	if m.pointCube != nil {
		vertexValues = averageByCube(shifted, m.pointCube, m.vertexCount)
	}
	prim := wire.GraphicsPrimitive{
		Kind: "triangles", Coordinates: m.coordinates, Indices: m.indices,
		Scalars: shortened(vertexValues), MapperName: legend.MapperName,
	}
	graphics := wire.SetClientGraphicsArgs{
		ClientId: ResultClient, Lane: string(types.GraphicsLaneOverlay),
		Nodes: []wire.GraphicsNode{{Id: m.id, Selectable: true, Primitives: []wire.GraphicsPrimitive{prim}}},
	}
	return graphics, legend, nil
}

func checkFinite(id string, values []float64, expected int) error {
	if len(values) != expected {
		return fmt.Errorf("surface %q has %d values for %d points, expected one for each point", id, len(values), expected)
	}
	for i, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("surface %q: the value at point %d is %v, expected a finite number", id, i, v)
		}
	}
	return nil
}

func surfaceCoords(points [][3]float64) []float64 {
	coords := make([]float64, 0, 3*len(points))
	for _, point := range points {
		coords = append(coords, shortened(centimetres(point))...)
	}
	return coords
}

func surfaceIndices(triangles [][3]int) []int {
	indices := make([]int, 0, 3*len(triangles))
	for _, corners := range triangles {
		indices = append(indices, corners[:]...)
	}
	return indices
}
