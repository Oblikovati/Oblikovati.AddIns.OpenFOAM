// SPDX-License-Identifier: GPL-3.0-or-later

package picture_test

import (
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/vtp"
)

// largeTube has 2 triangles for each of rings x sides squares, along x from 0 to 0.1 m.
func largeTube(rings, sides int) vtp.PolyData {
	var tube vtp.PolyData
	for i := range (rings + 1) * sides {
		sine, cosine := math.Sincos(2 * math.Pi * float64(i%sides) / float64(sides))
		tube.Points = append(tube.Points, [3]float64{0.1 * float64(i/sides) / float64(rings), 0.005 * cosine, 0.005 * sine})
	}
	for i := range rings * sides {
		next := i - i%sides + (i+1)%sides
		tube.Triangles = append(tube.Triangles, [3]int{i, next, next + sides}, [3]int{i, next + sides, i + sides})
	}
	return tube
}

func TestReduceKeepsTheBudgetAndTheRange(t *testing.T) {
	tube := largeTube(1000, 100) // 200 000 triangles
	values := falling(tube, 5, 1)
	less, means := picture.Reduce(tube, values, picture.Budget)
	if len(less.Triangles) > picture.Budget || len(less.Triangles) < picture.Budget/4 || len(means) != len(less.Points) {
		t.Fatalf("got %d triangles with %d points and %d values, want at most %d, and not much less", len(less.Triangles), len(less.Points), len(means), picture.Budget)
	}
	low, high := slices.Min(means), slices.Max(means)
	if low < 1 || high > 5 || high-low < 0.98*4 {
		t.Errorf("got the values %g to %g, want almost 1 to 5 and none outside", low, high)
	}
	if got := less.Area(); math.Abs(got-tube.Area()) > 0.02*tube.Area() {
		t.Errorf("got the area %g, want almost the %g of the complete surface", got, tube.Area())
	}
}

// The window stops for each triangle that it reads (ADR-0016).
func TestSurfaceOf60000TrianglesIsReduced(t *testing.T) {
	tube := largeTube(300, 100)
	graphics, legend := shown(t, tube, falling(tube, 5, 1), pressures())
	if got := len(graphics.Nodes[0].Primitives[0].Indices) / 3; got > 50_000 {
		t.Errorf("got %d triangles for the window, want at most 50000", got)
	}
	if !strings.HasSuffix(legend.Title, "reduced") {
		t.Errorf("got the title %q for %d triangles, want the word reduced", legend.Title, len(tube.Triangles))
	}
}

func TestMergedPointsHaveTheMeanOfTheirValues(t *testing.T) {
	tube := largeTube(200, 50)
	less, means := picture.Reduce(tube, falling(tube, 5, 1), 5000)
	for i, p := range less.Points { // the values fall with x, so the mean of the places has the mean of the values
		if want := 5 - 4*p[0]/0.1; math.Abs(means[i]-want) > 1e-9 {
			t.Fatalf("got the value %g at x = %g m, want %g", means[i], p[0], want)
		}
	}
	for _, corners := range less.Triangles {
		if corners[0] == corners[1] || corners[1] == corners[2] || corners[2] == corners[0] {
			t.Fatalf("got the triangle %v, want three different points", corners)
		}
	}
}

func TestReduceIsDeterministic(t *testing.T) {
	tube := largeTube(200, 50)
	values := falling(tube, 5, 1)
	first, firstMeans := picture.Reduce(tube, values, 5000)
	for range 5 {
		again, means := picture.Reduce(tube, values, 5000)
		if !reflect.DeepEqual(again, first) || !slices.Equal(means, firstMeans) {
			t.Fatal("got two different surfaces from one")
		}
	}
}

func TestSurfaceInTheBudgetStays(t *testing.T) {
	tube := largeTube(10, 10)
	values := falling(tube, 5, 1)
	same, sameValues := picture.Reduce(tube, values, len(tube.Triangles))
	if !reflect.DeepEqual(same, tube) || !slices.Equal(sameValues, values) {
		t.Error("got a changed surface, want the complete one")
	}
}

// Triangles without an area give no size of a cell.
func TestReduceEndsForEachShape(t *testing.T) {
	line := largeTube(10, 10)
	for i := range line.Points {
		line.Points[i] = [3]float64{float64(i), 0, 0}
	}
	point := largeTube(10, 10)
	for i := range point.Points {
		point.Points[i] = [3]float64{1, 2, 3}
	}
	for name, shape := range map[string]vtp.PolyData{"line": line, "point": point, "tube": largeTube(10, 10)} {
		for _, budget := range []int{0, 1, 20} {
			if less, _ := picture.Reduce(shape, make([]float64, len(shape.Points)), budget); len(less.Triangles) > budget {
				t.Errorf("%s: got %d triangles, want at most %d", name, len(less.Triangles), budget)
			}
		}
	}
}
