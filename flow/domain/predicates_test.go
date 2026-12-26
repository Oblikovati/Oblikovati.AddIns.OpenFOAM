// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import (
	"math"
	"testing"
)

// The signs must be exact, or a line can go between two adjacent triangles. A
// base in the plane z = 0 and a tip at z = 1 give the sign of the base triangle.
// Its corners are on one line or a few units in the last place beside it.
func TestVolumeSignIsExactForPointsAlmostInOnePlane(t *testing.T) {
	ulp := math.Nextafter(0.5, 1) - 0.5
	b, c := flatCorner{12, 12}, flatCorner{24, 24}
	for i := range 64 * 64 {
		a := flatCorner{0.5 + float64(i%64)*ulp, 0.5 + float64(i/64)*ulp}
		got := volumeSign(Point{a[0], a[1], 0}, Point{b[0], b[1], 0}, Point{c[0], c[1], 0}, Point{0, 0, 1})
		if want := orientation(a, b, c); got != want {
			t.Fatalf("sign %d for the corner %v, want %d", got, a, want)
		}
	}
}

func TestTriangleTouches(t *testing.T) {
	triangle := [3]Point{{0, 0, 0}, {4, 0, 0}, {0, 4, 0}}
	cases := []struct {
		name     string
		from, to Point
		want     bool
	}{
		{"through the middle", Point{1, 1, 1}, Point{1, 1, -1}, true},
		{"through the middle from below", Point{1, 1, -1}, Point{1, 1, 1}, true},
		{"through an edge", Point{2, 0, 1}, Point{2, 0, -1}, true},
		{"through a corner", Point{4, 0, 1}, Point{4, 0, -1}, true},
		{"from a point of the triangle", Point{1, 1, 0}, Point{1, 1, 1}, true},
		{"to a point of the triangle", Point{1, 1, 1}, Point{1, 1, 0}, true},
		{"ends before the triangle", Point{1, 1, 2}, Point{1, 1, 1}, false},
		{"beside the triangle", Point{3, 3, 1}, Point{3, 3, -1}, false},
		{"along the surface", Point{-1, 1, 0}, Point{5, 1, 0}, false},
	}
	for _, c := range cases {
		if got := triangleTouches(triangle, c.from, c.to); got != c.want {
			t.Errorf("%s: got %t, want %t", c.name, got, c.want)
		}
	}
}

func TestTriangleDistance(t *testing.T) {
	triangle := [3]Point{{0, 0, 0}, {4, 0, 0}, {0, 4, 0}}
	cases := []struct {
		name string
		p    Point
		want float64
	}{
		{"above the middle", Point{1, 1, 3}, 3},
		{"below the middle", Point{1, 1, -3}, 3},
		{"beside an edge", Point{2, -3, 4}, 5},
		{"beyond a corner", Point{7, 0, 4}, 5},
		{"on the triangle", Point{1, 1, 0}, 0},
	}
	for _, c := range cases {
		if got := triangleDistance(c.p, triangle); math.Abs(got-c.want) > 1e-15 {
			t.Errorf("%s: got %g, want %g", c.name, got, c.want)
		}
	}
	if got := triangleDistance(Point{0, 3, 4}, [3]Point{}); got != 5 {
		t.Errorf("triangle without a size: got %g, want 5", got)
	}
}

func TestFirstTouch(t *testing.T) {
	at := func(z float64) [3]Point { return [3]Point{{0, 0, z}, {4, 0, z}, {0, 4, z}} }
	triangles := [][3]Point{at(-3), at(-1), at(-2), at(5)}
	if depth, found := firstTouch(triangles, Point{1, 1, 1}, Point{1, 1, -9}); !found || math.Abs(depth-2) > 1e-15 {
		t.Errorf("got %g, %t; want 2", depth, found)
	}
	if depth, found := firstTouch(triangles, Point{1, 1, 1}, Point{1, 1, 0}); found {
		t.Errorf("got %g before the first triangle, want none", depth)
	}
}

func TestTouchDepthOfATriangleWithoutASizeIsZero(t *testing.T) {
	if depth := touchDepth([3]Point{}, Point{0, 0, 1}, Point{0, 0, -1}); depth != 0 {
		t.Fatalf("got %g, want 0", depth)
	}
}
