// SPDX-License-Identifier: GPL-3.0-or-later

package domain_test

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"oblikovati.org/flow/flow/domain"
)

// wrongAngles are the angles in degrees between a direction and the axis of a face.
var wrongAngles = []float64{2, 10, 30, 45, 60, 90}

// patch joins rows of points. Each row goes along one line of the face, and all rows have
// the same number of points.
func patch(rows, columns int, at func(row, column float64) domain.Point) domain.Face {
	face := domain.Face{Key: "patch"}
	for r := range rows + 1 {
		for c := range columns + 1 {
			face.Vertices = append(face.Vertices, at(float64(r)/float64(rows), float64(c)/float64(columns)))
		}
	}
	for i := range rows * columns {
		a := i + i/columns
		b := a + columns + 1
		face.Triangles = append(face.Triangles, [3]int{a, a + 1, b + 1}, [3]int{a, b + 1, b})
	}
	return face
}

// round is a part of a cylinder with the radius 1 around the x axis. The middle of the
// part is at z = 1. Its facets have two sides along the axis.
func round(facets int, angle, lengthM float64) domain.Face {
	return patch(facets, 1, func(row, column float64) domain.Point {
		sin, cos := math.Sincos(angle * (row - 0.5))
		return domain.Point{lengthM * column, sin, cos}
	})
}

// offAxis turns the x axis by an angle to the middle of the part, and along the part.
func offAxis(degree float64) [2]domain.Point {
	sin, cos := math.Sincos(degree * math.Pi / 180)
	return [2]domain.Point{{cos, 0, sin}, {cos, sin, 0}}
}

// normalPart is the largest part of a direction that goes through a facet.
func normalPart(f domain.Face, d domain.Point) float64 {
	largest := 0.0
	for _, t := range f.Triangles {
		a, b, c := f.Vertices[t[0]], f.Vertices[t[1]], f.Vertices[t[2]]
		u, v := domain.Point{b[0] - a[0], b[1] - a[1], b[2] - a[2]}, domain.Point{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
		n := domain.Point{u[1]*v[2] - u[2]*v[1], u[2]*v[0] - u[0]*v[2], u[0]*v[1] - u[1]*v[0]}
		size := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
		largest = max(largest, math.Abs(n[0]*d[0]+n[1]*d[1]+n[2]*d[2])/size)
	}
	return largest
}

// The facets of this face have sides along the axis, so they show the axis exactly.
func TestOnlyTheAxisPassesOnRegularFacets(t *testing.T) {
	for angle, counts := range map[float64][]int{2 * math.Pi: {3, 4, 6, 12, 64}, math.Pi / 2: {1, 2, 3, 8}, math.Pi / 36: {2, 5}} {
		for _, facets := range counts {
			for _, lengthM := range []float64{0.5, 5, 20} {
				face := round(facets, angle, lengthM)
				name := fmt.Sprintf("%d facets around %.0f degrees, length %g", facets, degrees(angle), lengthM)
				expectOnlyTheAxis(t, name, face, func(p domain.Point) domain.Point { return p })
				expectOnlyTheAxis(t, name+", turned and rounded", moved(face, skew), skew)
			}
		}
	}
}

func expectOnlyTheAxis(t *testing.T, name string, face domain.Face, turned func(domain.Point) domain.Point) {
	t.Helper()
	if got := domain.MotionTilt(face, turned(alongX)); got != 0 {
		t.Errorf("%s: got %.3g degrees along the axis, want 0", name, degrees(got))
	}
	for _, angle := range wrongAngles {
		for _, direction := range offAxis(angle) {
			direction = turned(direction)
			want := degrees(math.Asin(min(1, normalPart(face, direction))))
			if want < 0.06 { // one flat facet has more than one good direction
				want = 0
			}
			if got := degrees(domain.MotionTilt(face, direction)); math.Abs(got-want) > 1e-3 {
				t.Errorf("%s, %g degrees off along %.3v: got %.4g degrees, want %.4g", name, angle, direction, got, want)
			}
		}
	}
}

func TestEachDirectionInAFlatFacePasses(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))
	flat := patch(5, 7, func(row, column float64) domain.Point { return domain.Point{3 * row, column, 0} })
	for i, p := range flat.Vertices {
		flat.Vertices[i] = domain.Point{p[0] + 0.05*random.Float64(), p[1] + 0.05*random.Float64(), 0}
	}
	face := moved(flat, skew)
	for angle := range 180 {
		sin, cos := math.Sincos(float64(angle) * math.Pi / 180)
		if got := domain.MotionTilt(face, skew(domain.Point{cos, sin, 0})); got != 0 {
			t.Errorf("%d degrees in the plane: got %.3g degrees, want 0", angle, degrees(got))
		}
	}
}

// ringPart is a part of a pipe bend with a bore of 1 and the bend radius 3. The middle of
// the bend goes along x.
func ringPart(bend, around float64, rings, facets int) domain.Face {
	return patch(facets, rings, func(row, column float64) domain.Point {
		sinBend, cosBend := math.Sincos(bend * (column - 0.5))
		sin, cos := math.Sincos(around * (row - 0.5))
		return domain.Point{(3 + cos) * sinBend, sin, (3+cos)*cosBend - 3}
	})
}

// ballPart is a part of a sphere with its middle at z = 1.
func ballPart(angle float64, count int) domain.Face {
	return patch(count, count, func(row, column float64) domain.Point {
		x, y := math.Tan(angle*(column-0.5)), math.Tan(angle*(row-0.5))
		length := math.Sqrt(1 + x*x + y*y)
		return domain.Point{x / length, y / length, 1 / length}
	})
}

// No direction is good for these faces.
func TestAFaceThatCannotMoveOnItselfIsRefusedInEachDirection(t *testing.T) {
	quarter, complete := math.Pi/2, 2*math.Pi
	shapes := map[string]domain.Face{
		"cone of 2 degrees":            cone(1, 1+3*math.Tan(quarter/45), 3, 32),
		"cone of 20 degrees":           cone(1, 1+3*math.Tan(quarter/4.5), 3, 12),
		"sphere, 90 degrees, coarse":   ballPart(quarter, 2),
		"sphere, 90 degrees":           ballPart(quarter, 8),
		"sphere, 10 degrees, coarse":   ballPart(quarter/9, 3),
		"bend of 90 degrees":           ringPart(quarter, complete, 12, 24),
		"bend of 90 degrees, coarse":   ringPart(quarter, complete, 2, 6),
		"bend of 10 degrees, coarse":   ringPart(quarter/9, complete, 2, 8),
		"outer part of a bend":         ringPart(quarter, quarter, 6, 6),
		"outer part of a bend, coarse": ringPart(quarter/3, quarter, 2, 2),
	}
	for name, face := range shapes {
		for _, angle := range append([]float64{0}, wrongAngles...) {
			for _, direction := range offAxis(angle) {
				if domain.MotionTilt(face, direction) == 0 {
					t.Errorf("%s: the direction %.3v passes, want a refusal", name, direction)
				}
			}
		}
	}
}
