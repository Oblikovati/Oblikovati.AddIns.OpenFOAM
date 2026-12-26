// SPDX-License-Identifier: GPL-3.0-or-later

package picture_test

import (
	"math"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/vtp"
)

func gridPoly(nx, ny int) vtp.PolyData {
	var p vtp.PolyData
	for j := range ny + 1 {
		for i := range nx + 1 {
			p.Points = append(p.Points, [3]float64{0.1 * float64(i) / float64(nx), 0.1 * float64(j) / float64(ny), 0})
		}
	}
	for j := range ny {
		for i := range nx {
			a := j*(nx+1) + i
			b, c, d := a+1, a+(nx+1), a+(nx+1)+1
			p.Triangles = append(p.Triangles, [3]int{a, b, d}, [3]int{a, d, c})
		}
	}
	return p
}

func TestSurfaceMeshReusesGeometryAndRespectsBudget(t *testing.T) {
	shape := gridPoly(20, 20) // 800 triangles
	mesh, err := picture.PrepareSurface("walls", shape, 200)
	if err != nil {
		t.Fatal(err)
	}
	assertReducedMesh(t, mesh, shape, 200)
	shown := picture.Shown{Title: "Pressure", Unit: "Pa", Study: "Pipe", Running: true}
	g1, l1, err := mesh.Color(rampValues(len(shape.Points), 1), shown)
	if err != nil {
		t.Fatal(err)
	}
	g2, l2, err := mesh.Color(rampValues(len(shape.Points), 2), shown)
	if err != nil {
		t.Fatal(err)
	}
	p1, p2 := g1.Nodes[0].Primitives[0], g2.Nodes[0].Primitives[0]
	if !slices.Equal(p1.Coordinates, p2.Coordinates) || !slices.Equal(p1.Indices, p2.Indices) {
		t.Error("expected identical geometry on scalar-only update")
	}
	if slices.Equal(p1.Scalars, p2.Scalars) || math.Abs(l2.Max-2*l1.Max) > 1e-6 {
		t.Errorf("expected scalars and legend max to double: l1=%g l2=%g", l1.Max, l2.Max)
	}
	if got := strings.Join(strings.Fields(l1.Title), " "); got != "Pressure, Pipe, Running, reduced" {
		t.Errorf("got legend title %q, want %q", got, "Pressure, Pipe, Running, reduced")
	}
}

func assertReducedMesh(t *testing.T, mesh picture.SurfaceMesh, shape vtp.PolyData, budget int) {
	t.Helper()
	if !mesh.Reduced() || mesh.TriangleCount() == 0 || mesh.TriangleCount() > budget {
		t.Fatalf("got reduced=%v tris=%d, want reduced and 1..%d", mesh.Reduced(), mesh.TriangleCount(), budget)
	}
	if !mesh.SameGeometry(shape) || mesh.SameGeometry(gridPoly(4, 4)) {
		t.Error("SameGeometry mismatch")
	}
}

func rampValues(n int, scale float64) []float64 {
	vals := make([]float64, n)
	for i := range vals {
		vals[i] = scale * float64(i)
	}
	return vals
}

func TestSurfaceMeshErrorsAndLegibleShift(t *testing.T) {
	if _, err := picture.PrepareSurface("empty", vtp.PolyData{}, picture.Budget); err == nil {
		t.Error("expected error for surface with 0 triangles")
	}
	shape := gridPoly(2, 2)
	mesh, err := picture.PrepareSurface("walls", shape, picture.Budget)
	if err != nil {
		t.Fatal(err)
	}
	if mesh.Reduced() {
		t.Error("small surface should not be reduced")
	}
	if _, _, err := mesh.Color([]float64{1}, picture.Shown{}); err == nil {
		t.Error("expected error for wrong value count")
	}
	bad := make([]float64, len(shape.Points))
	bad[0] = math.NaN()
	if _, _, err := mesh.Color(bad, picture.Shown{}); err == nil {
		t.Error("expected error for NaN value")
	}
	vals := make([]float64, len(shape.Points))
	for i := range vals {
		vals[i] = 101325 + 0.1*float64(i)
	}
	_, legend, err := mesh.Color(vals, picture.Shown{Title: "Pressure", Unit: "Pa", Study: "Pipe", Reference: 101325, Running: true})
	if err != nil {
		t.Fatal(err)
	}
	if title := strings.Join(strings.Fields(legend.Title), " "); !strings.Contains(title, "minus 101325 Pa") || !strings.Contains(title, "Running") {
		t.Errorf("got shifted live legend title %q, want reference shift and Running", title)
	}
	if legend.Min < -1e-9 || legend.Max > 1 {
		t.Errorf("got shifted range [%g, %g], want [0, 0.8]", legend.Min, legend.Max)
	}
}
