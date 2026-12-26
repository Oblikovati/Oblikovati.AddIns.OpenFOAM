// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import (
	"strings"
	"testing"
)

// lidOfCells joins squares of 1 m in the plane z = 0, each at its lowest corner.
func lidOfCells(cells ...[2]float64) Region {
	var r Region
	for _, cell := range cells {
		x, y := cell[0], cell[1]
		a, b, c, d := Point{x, y, 0}, Point{x + 1, y, 0}, Point{x + 1, y + 1, 0}, Point{x, y + 1, 0}
		r.Triangles = append(r.Triangles, [3]Point{a, b, c}, [3]Point{a, c, d})
	}
	return r
}

func TestStartPointOfALid(t *testing.T) {
	large := lidOfCells([2]float64{0, 0}, [2]float64{0, 1})
	large.Triangles = append(large.Triangles, [3]Point{{5, 0, 0}, {8, 0, 0}, {5, 3, 0}})
	cases := []struct {
		name string
		lid  Region
		want Point
	}{
		{"center on a common edge", lidOfCells([2]float64{0, 0}, [2]float64{1, 0}), Point{1, 0.5, 0}},
		// The center is at x = 1.36, in the gap of the C. All triangles are equal.
		{"C shape", lidOfCells([2]float64{0, 1}, [2]float64{0, 0}, [2]float64{0, 2}, [2]float64{1, 0}, [2]float64{1, 2},
			[2]float64{2, 0}, [2]float64{2, 2}), Point{2.0 / 3, 4.0 / 3, 0}},
		{"largest triangle is the last", large, Point{6, 1, 0}},
		// The center (1, 1) is on the rim, where the wall begins.
		{"center on the rim", lidOfCells([2]float64{0, 0}, [2]float64{1, 1}), Point{2.0 / 3, 1.0 / 3, 0}},
	}
	for _, c := range cases {
		start, inward := c.lid.startPoint(1e-9)
		if start.minus(c.want).length() > 1e-12 || inward != (Point{0, 0, -1}) {
			t.Errorf("%s: got %v in the direction %v, want %v and -z", c.name, start, inward, c.want)
		}
	}
}

// The center of this lid is 0.1 m below its ridge. A face between the two must
// not be missed, so the start point is on the ridge.
func TestStartPointIsOnALidThatIsNotFlat(t *testing.T) {
	left := [2][3]Point{{{0, 0, 0}, {1, 0, 0.2}, {1, 1, 0.2}}, {{0, 0, 0}, {1, 1, 0.2}, {0, 1, 0}}}
	right := [2][3]Point{{{1, 0, 0.2}, {2, 0, 0}, {2, 1, 0}}, {{1, 0, 0.2}, {2, 1, 0}, {1, 1, 0.2}}}
	lid := Region{Triangles: append(left[:], right[:]...)}
	start, _ := lid.startPoint(1e-9)
	if want := (Point{1, 0.5, 0.2}); start.minus(want).length() > 1e-12 {
		t.Fatalf("got %v, want %v", start, want)
	}
}

// Each open sheet covers almost 1/8 of the view from the outside point, so 8
// sheets give the winding number of a closed body.
func TestOutsidePointRefusesOpenFaces(t *testing.T) {
	sheet := Face{Vertices: []Point{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}, Triangles: [][3]int{{0, 1, 2}}}
	snap := Snapshot{Faces: []Face{sheet, sheet, sheet, sheet, sheet, sheet, sheet, sheet}}
	p, err := findOutside(snap, Surface{Max: Point{1, 1, 1}}, 1e-6)
	if err == nil || !strings.Contains(err.Error(), "winding number") || p != (Point{}) {
		t.Fatalf("got %v, %v; want an error with the winding number", p, err)
	}
}
