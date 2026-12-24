// SPDX-License-Identifier: GPL-3.0-or-later

package domain_test

import (
	"fmt"
	"math"
	"math/big"
	"slices"
	"testing"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
)

func TestLidClosesTheBoreOfThePipe(t *testing.T) {
	end := faceByKey(t, flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64), "end-1")
	loops, err := domain.BoundaryLoops(end)
	if err != nil || len(loops) != 2 {
		t.Fatalf("got %d loops, %v; want 2", len(loops), err)
	}
	lid := mustLid(t, end, 1)
	if got, want := domain.Area(lid), regularPolygonArea(0.005, 64); math.Abs(got-want) > 1e-12 {
		t.Fatalf("lid area %g, want %g", got, want)
	}
	for _, v := range lid.Vertices {
		if !slices.Contains(end.Vertices, v) {
			t.Fatalf("lid vertex %v is not a vertex of the face", v)
		}
	}
}

func mustLid(t *testing.T, f domain.Face, loop int) domain.Face {
	t.Helper()
	lid, err := domain.LidForLoop(f, loop)
	if err != nil {
		t.Fatal(err)
	}
	return lid
}

// The face and its lid together have only the outline as boundary. This proves
// equal vertices on the rim and an equal direction of the normals.
func TestLidContinuesTheFace(t *testing.T) {
	for _, key := range []string{"end-0", "end-1"} {
		end := faceByKey(t, flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64), key)
		lid := mustLid(t, end, 1)
		offset := len(end.Vertices)
		end.Vertices = append(end.Vertices, lid.Vertices...)
		for _, c := range lid.Triangles {
			end.Triangles = append(end.Triangles, [3]int{c[0] + offset, c[1] + offset, c[2] + offset})
		}
		if loops, err := domain.BoundaryLoops(end); err != nil || len(loops) != 1 {
			t.Fatalf("%s: got %d loops, %v; want only the outline", key, len(loops), err)
		}
	}
}

// plateWithHoles is a row of square cells of 10 mm. Each has one round hole in
// its center, with 32 corners.
func plateWithHoles(radiiMM ...float64) domain.Face {
	face := domain.Face{Key: "plate"}
	for i, radius := range radiiMM {
		addCellWithHole(&face, float64(10*i), radius)
	}
	return face
}

func addCellWithHole(face *domain.Face, centerMM, radiusMM float64) {
	const corners = 32
	first := len(face.Vertices)
	for k := range corners {
		angle := 2*math.Pi*float64(k)/corners - 3*math.Pi/4
		x, y := squareOutline(k, corners/4)
		face.Vertices = append(face.Vertices,
			domain.Point{(centerMM + x) / 1000, y / 1000, 0},
			domain.Point{(centerMM + radiusMM*math.Cos(angle)) / 1000, radiusMM * math.Sin(angle) / 1000, 0})
		a, b := first+2*k, first+2*((k+1)%corners)
		face.Triangles = append(face.Triangles, [3]int{a, b, b + 1}, [3]int{a, b + 1, a + 1})
	}
}

// squareOutline is point k on a square of 10 mm, counterclockwise from the
// lowest corner, with exact coordinates that two adjacent cells share.
func squareOutline(k, perSide int) (x, y float64) {
	along := float64(10*(k%perSide))/float64(perSide) - 5
	return [4]float64{along, 5, -along, -5}[k/perSide], [4]float64{-5, along, 5, -along}[k/perSide]
}

func TestSelectedHoleOnly(t *testing.T) {
	lid := mustLid(t, plateWithHoles(3, 1, 2), 2)
	if got, want := domain.Area(lid), regularPolygonArea(0.002, 32); math.Abs(got-want) > 1e-12 {
		t.Fatalf("lid area %g, want %g of the 2 mm hole", got, want)
	}
	for _, v := range lid.Vertices {
		if r := math.Hypot(v[0]-0.020, v[1]); math.Abs(r-0.002) > 1e-12 {
			t.Fatalf("vertex %v is %g from the center of the 2 mm hole", v, r)
		}
	}
}

func TestLidOfAConcaveLoop(t *testing.T) {
	hole := [][2]int{{1, 1}, {2, 1}, {1, 2}}
	lid := mustLid(t, gridFace(flat, hole...), 1)
	if got := domain.Area(lid); math.Abs(got-3e-6) > 1e-15 {
		t.Fatalf("lid area %g, want 3e-6", got)
	}
	for _, c := range lid.Triangles {
		p, q, r := lid.Vertices[c[0]], lid.Vertices[c[1]], lid.Vertices[c[2]]
		cell := [2]int{int((p[0] + q[0] + r[0]) / 3e-3), int((p[1] + q[1] + r[1]) / 3e-3)}
		if !slices.Contains(hole, cell) || exactOrientation(p, q, r) <= 0 {
			t.Fatalf("triangle %v %v %v is outside the loop or points down", p, q, r)
		}
	}
}

func TestLidOfLoopZeroIsTheFace(t *testing.T) {
	face := gridFace(flat, [2]int{1, 1})
	if lid := mustLid(t, face, 0); math.Abs(domain.Area(lid)-15e-6) > 1e-15 {
		t.Fatalf("area %g, want 15e-6 of the face itself", domain.Area(lid))
	}
}

func TestLidRefusesALoopThatDoesNotExist(t *testing.T) {
	for _, loop := range []int{-1, 2} {
		_, err := domain.LidForLoop(gridFace(flat, [2]int{1, 1}), loop)
		checkError(t, err, "grid", fmt.Sprintf("loop %d", loop), "0 to 1")
	}
}

// onCylinder bends the grid. The hole in its middle has corners at the angles
// -bend, 0, and bend.
func onCylinder(bend float64) func(x, y float64) domain.Point {
	radius := 0.001 / bend
	return func(x, y float64) domain.Point {
		angle := (x - 0.002) / radius
		return domain.Point{radius * math.Sin(angle), y, radius * math.Cos(angle)}
	}
}

func TestLidRefusesACurvedLoop(t *testing.T) {
	middle := [][2]int{{1, 1}, {2, 1}, {1, 2}, {2, 2}}
	_, err := domain.LidForLoop(gridFace(onCylinder(0.5), middle...), 1)
	// 6 of the 8 corners are on the two straight sides, so the mean plane is
	// at 3/4 of the height of the arc below its top.
	distance := 0.75 * 0.002 * (1 - math.Cos(0.5))
	checkError(t, err, "not flat", fmt.Sprintf("%.3g m", distance), "loop 1")
}

func TestFlatnessLimitIsRelativeToTheLoop(t *testing.T) {
	middle := [][2]int{{1, 1}, {2, 1}, {1, 2}, {2, 2}}
	// The ratio of the distance to the loop size is about 0.13 * bend.
	mustLid(t, gridFace(onCylinder(0.007), middle...), 1)
	_, err := domain.LidForLoop(gridFace(onCylinder(0.008), middle...), 1)
	checkError(t, err, "not flat")
}

// faceWithLoop is a large triangle and an island. The lid of loop 1 has the
// corners of the loop in the given direction. The facets of the island have
// only correct indices, so the loop can have a shape that no plane face has.
func faceWithLoop(corners ...domain.Point) domain.Face {
	face := domain.Face{Key: "island", Vertices: []domain.Point{{1e3, 0, 0}, {2e3, 0, 0}, {1e3, 1e3, 0}}}
	face.Triangles = [][3]int{{0, 1, 2}}
	face.Vertices = append(face.Vertices, corners...)
	for i := 1; i+1 < len(corners); i++ {
		face.Triangles = append(face.Triangles, [3]int{3, 3 + i + 1, 3 + i})
	}
	return face
}

func TestLidRefusesALoopWithoutAnArea(t *testing.T) {
	_, err := domain.LidForLoop(faceWithLoop(domain.Point{0, 0, 0}, domain.Point{1, 0, 0}, domain.Point{3, 0, 0}), 1)
	checkError(t, err, "island", "loop 1", "3 corners")
}

// exactOrientation is the exact sign of the area of p, q, r in the xy plane.
func exactOrientation(p, q, r domain.Point) int {
	diff := func(a, b float64) *big.Rat {
		return new(big.Rat).Sub(new(big.Rat).SetFloat64(a), new(big.Rat).SetFloat64(b))
	}
	left := new(big.Rat).Mul(diff(q[0], p[0]), diff(r[1], p[1]))
	right := new(big.Rat).Mul(diff(q[1], p[1]), diff(r[0], p[0]))
	return left.Cmp(right)
}

// The second corner is on the line of its neighbours or a few units in the last
// place beside it. There a rounded cross product gives wrong signs.
func TestLidOfAlmostCollinearCorners(t *testing.T) {
	ulp := math.Nextafter(0.5, 1) - 0.5
	for i := range 32 * 32 {
		start := domain.Point{0.5 + float64(i%32)*ulp, 0.5 + float64(i/32)*ulp, 0}
		corners := []domain.Point{start, {17.3, 17.3, 0}, {24.00000000000005, 24.00000000000005, 0}, {0, 24, 0}}
		// The first corner of the loop decides which ear is tried first.
		for first := range corners {
			checkTrianglesPointUp(t, mustLid(t, faceWithLoop(slices.Concat(corners[first:], corners[:first])...), 1))
		}
	}
}

func checkTrianglesPointUp(t *testing.T, lid domain.Face) {
	t.Helper()
	for _, c := range lid.Triangles {
		p, q, r := lid.Vertices[c[0]], lid.Vertices[c[1]], lid.Vertices[c[2]]
		if exactOrientation(p, q, r) <= 0 {
			t.Fatalf("triangle %v %v %v is flat or turned over", p, q, r)
		}
	}
}

func TestHydraulicDiameter(t *testing.T) {
	lid := mustLid(t, gridFace(flat, [2]int{1, 1}, [2]int{2, 1}), 1)
	if got, want := domain.HydraulicDiameter(lid), 4*2e-6/6e-3; math.Abs(got-want) > 1e-15 {
		t.Fatalf("got %g, want %g for 2 mm x 1 mm", got, want)
	}
	if got := domain.HydraulicDiameter(domain.Face{}); got != 0 {
		t.Fatalf("got %g for a face without facets, want 0", got)
	}
}
