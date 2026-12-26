// SPDX-License-Identifier: GPL-3.0-or-later

package domain_test

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"oblikovati.org/flow/flow/domain"
)

// withAxis gives a face the x axis, turned as the face. The host gives no unit vector, and
// the origin is each point of the axis.
func withAxis(f domain.Face, turned func(domain.Point) domain.Point) domain.Face {
	f.Axis = &domain.Axis{Origin: turned(domain.Point{-7, 0, 0}), Direction: turned(domain.Point{-3, 0, 0})}
	return f
}

func unturned(p domain.Point) domain.Point { return p }

// awayFromX has 8 directions with an angle to the x axis.
func awayFromX(degree float64) []domain.Point {
	sin, cos := math.Sincos(degree * math.Pi / 180)
	var directions []domain.Point
	for _, side := range evenAngles(8, 0.1) {
		directions = append(directions, domain.Point{cos, sin * math.Cos(side), sin * math.Sin(side)})
	}
	return directions
}

// Without the axis, 37 % or more of these bores refuse it, and 31 degrees can pass.
func TestTiltFromTheAxis(t *testing.T) {
	random := rand.New(rand.NewPCG(5, 6))
	for i := range 40 {
		bore := irregularBand(random, 4, 4, []float64{0.5, 1, 5, 20}[i%4])
		for name, turned := range map[string]func(domain.Point) domain.Point{"along x": unturned, "turned": skew} {
			face := withAxis(moved(bore, turned), turned)
			expectTilt(t, name, face, turned(alongX), 0)
			for _, angle := range []float64{0.5, 31, 90} {
				for _, direction := range awayFromX(angle) {
					expectTilt(t, name, face, turned(direction), angle)
				}
			}
		}
	}
}

func expectTilt(t *testing.T, name string, face domain.Face, direction domain.Point, want float64) {
	t.Helper()
	got := degrees(domain.MotionTilt(face, direction))
	if math.Abs(got-want) > 1e-3 || (want == 0 && got != 0) {
		t.Errorf("%s along %.3v: got %.5g degrees, want %g", name, direction, got, want)
	}
}

// Four digits in a direction are sufficient, as for a face without an axis.
func TestTiltFromTheAxisAcceptsADirectionWithFewDigits(t *testing.T) {
	face := withAxis(round(8, math.Pi, 2), unturned)
	expectTilt(t, "rounding", face, domain.Point{1, 0.0009, 0}, 0)
	expectTilt(t, "rounding", face, domain.Point{1, 0.0011, 0}, 0.063)
}

func TestConeNeverSlides(t *testing.T) {
	for _, half := range []float64{0.1, 1, 20, 60, 85} {
		for _, corners := range []int{3, 32} {
			face := cone(1, 1+3*math.Tan(half*math.Pi/180), 3, corners)
			name := fmt.Sprintf("cone of %g degrees with %d corners", half, corners)
			expectTilt(t, name, withAxis(face, unturned), alongX, half)
			expectTilt(t, name+", turned", withAxis(moved(face, skew), skew), skew(alongX), half)
			for _, angle := range []float64{0.05, 5, 45, 90} {
				for _, direction := range awayFromX(angle) {
					expectTilt(t, name, withAxis(face, unturned), direction, max(half, angle))
				}
			}
		}
	}
}

// A part of a cone, and a cone with irregular facets, have the same half angle.
func TestHalfAngleDoesNotDependOnTheFacets(t *testing.T) {
	random := rand.New(rand.NewPCG(7, 8))
	for range 20 {
		face := irregularBand(random, 3, 5, 2)
		for i, p := range face.Vertices {
			radius := 3 - p[0]*math.Tan(math.Pi/18) // it becomes narrower along x
			face.Vertices[i] = domain.Point{p[0], p[1] * radius, p[2] * radius}
		}
		expectTilt(t, "irregular cone", withAxis(face, unturned), alongX, 10)
		face.Triangles = face.Triangles[:3]
		expectTilt(t, "part of a cone", withAxis(face, unturned), alongX, 10)
	}
}

func TestAnAxisThatCannotBeUsedLeavesTheFacetsToDecide(t *testing.T) {
	for name, axis := range map[string]domain.Axis{
		"no direction":        {},
		"infinite direction":  {Direction: domain.Point{math.Inf(1), 0, 0}},
		"direction not known": {Direction: domain.Point{math.NaN(), 0, 1}},
		"origin not known":    {Origin: domain.Point{0, math.NaN(), 0}, Direction: domain.Point{0, 1, 0}},
	} {
		face := round(8, 2*math.Pi, 2)
		face.Axis = &axis
		if got := domain.MotionTilt(face, alongX); got != 0 {
			t.Errorf("%s: got %.3g degrees along x, want 0 from the facets", name, degrees(got))
		}
		if got := domain.MotionTilt(face, domain.Point{0, 1, 0}); got == 0 {
			t.Errorf("%s: the direction across passes, want a refusal from the facets", name)
		}
	}
}
