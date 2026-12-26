// SPDX-License-Identifier: GPL-3.0-or-later

package domain_test

import (
	"math"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
)

func faceByKey(t *testing.T, snap domain.Snapshot, key string) domain.Face {
	t.Helper()
	i := slices.IndexFunc(snap.Faces, func(f domain.Face) bool { return f.Key == key })
	if i < 0 {
		t.Fatalf("no face %q in the snapshot", key)
	}
	return snap.Faces[i]
}

func regularPolygonArea(radiusM float64, corners int) float64 {
	return 0.5 * float64(corners) * radiusM * radiusM * math.Sin(2*math.Pi/float64(corners))
}

// gridFace is a face of 4 x 4 cells of 1 mm without the cells in holes. The
// normal is +z when place gives (x, y, 0).
func gridFace(place func(x, y float64) domain.Point, holes ...[2]int) domain.Face {
	face := domain.Face{Key: "grid"}
	for i := range 25 {
		face.Vertices = append(face.Vertices, place(float64(i%5)/1000, float64(i/5)/1000))
	}
	for i := range 16 {
		if slices.Contains(holes, [2]int{i % 4, i / 4}) {
			continue
		}
		v := i/4*5 + i%4
		face.Triangles = append(face.Triangles, [3]int{v, v + 1, v + 6}, [3]int{v, v + 6, v + 5})
	}
	return face
}

func flat(x, y float64) domain.Point { return domain.Point{x, y, 0} }

func TestOuterLoopIsFirstAndHolesFollowByArea(t *testing.T) {
	face := gridFace(flat, [2]int{0, 0}, [2]int{2, 1}, [2]int{2, 2})
	loops, err := domain.BoundaryLoops(face)
	if err != nil {
		t.Fatal(err)
	}
	if len(loops) != 2 || !slices.Contains(loops[0], 24) || len(loops[1]) != 6 {
		t.Fatalf("got %v; want the outline and then the hole of 2 cells", loops)
	}
}

func TestSeamOfACylinderIsNotABoundary(t *testing.T) {
	bore := faceByKey(t, flowtest.PipeSnapshot(0.010, 0.014, 0.1, 16), "bore")
	loops, err := domain.BoundaryLoops(bore)
	if err != nil || len(loops) != 2 {
		t.Fatalf("got %d loops, %v; want the 2 circles", len(loops), err)
	}
	for i, x := range []float64{0, 0.1} {
		if len(loops[i]) != 16 || bore.Vertices[loops[i][0]][0] != x {
			t.Fatalf("loop %d has %d vertices at x = %g, want 16 at %g", i, len(loops[i]), bore.Vertices[loops[i][0]][0], x)
		}
	}
}

func TestHolesThatTouchInOnePointAreTwoLoops(t *testing.T) {
	face := gridFace(flat, [2]int{1, 1}, [2]int{2, 2})
	loops, err := domain.BoundaryLoops(face)
	if err != nil || len(loops) != 3 {
		t.Fatalf("got %v, %v; want 3 loops", loops, err)
	}
	// Equal holes follow in the order of their lowest corner.
	if !slices.Contains(loops[1], 6) || !slices.Contains(loops[2], 18) {
		t.Fatalf("got the holes %v and %v", loops[1], loops[2])
	}
}

func TestClosedFaceHasNoLoop(t *testing.T) {
	corners := []domain.Point{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	face := domain.Face{Key: "closed", Vertices: corners, Triangles: [][3]int{{0, 2, 1}, {0, 1, 3}, {1, 2, 3}, {0, 3, 2}}}
	if loops, err := domain.BoundaryLoops(face); err != nil || len(loops) != 0 {
		t.Fatalf("got %v, %v; want no loop", loops, err)
	}
}

func TestLoopsSkipATriangleWithEqualCorners(t *testing.T) {
	face := gridFace(flat)
	face.Vertices = append(face.Vertices, face.Vertices[6])
	face.Triangles = append(face.Triangles, [3]int{6, 25, 7})
	if loops, err := domain.BoundaryLoops(face); err != nil || len(loops) != 1 || len(loops[0]) != 16 {
		t.Fatalf("got %v, %v; want the outline", loops, err)
	}
}

func TestLoopsRefuseAnEdgeWithThreeTriangles(t *testing.T) {
	face := domain.Face{
		Key:       "fin",
		Vertices:  []domain.Point{{0, 0, 0}, {0.25, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}},
		Triangles: [][3]int{{0, 1, 2}, {1, 0, 3}, {0, 1, 4}},
	}
	checkLoopError(t, face, "fin", "[0 0 0]", "[0.25 0 0]", "3 triangles")
}

func TestLoopsRefuseFacetsThatAreNotValid(t *testing.T) {
	corners := []domain.Point{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}, {1, 1, 0}}
	flipped := domain.Face{Key: "flipped", Vertices: corners, Triangles: [][3]int{{0, 1, 2}, {1, 2, 3}}}
	checkLoopError(t, flipped, "flipped", "same direction")
	index := domain.Face{Key: "index", Vertices: corners, Triangles: [][3]int{{0, 1, 4}}}
	checkLoopError(t, index, "index", "[0 1 4]", "0 to 3")
	infinite := domain.Face{Key: "nan", Vertices: []domain.Point{{0, math.NaN(), 0}}, Triangles: [][3]int{{0, 0, 0}}}
	checkLoopError(t, infinite, "nan", "[0 NaN 0]", "finite")
	checkLoopError(t, domain.Face{Key: "empty"}, "empty", "no triangles")
}

func checkLoopError(t *testing.T, f domain.Face, parts ...string) {
	t.Helper()
	_, err := domain.BoundaryLoops(f)
	checkError(t, err, parts...)
}

func checkError(t *testing.T, err error, parts ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("got no error, want one with %q", parts)
	}
	for _, part := range parts {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("error %q does not contain %q", err, part)
		}
	}
}
