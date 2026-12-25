// SPDX-License-Identifier: GPL-3.0-or-later

package domain_test

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
)

var alongX = domain.Point{1, 0, 0}

// circle has points at the given angles around the x axis.
func circle(radius, x float64, angles []float64) []domain.Point {
	points := make([]domain.Point, len(angles))
	for i, a := range angles {
		points[i] = domain.Point{x, radius * math.Cos(a), radius * math.Sin(a)}
	}
	return points
}

func evenAngles(count int, first float64) []float64 {
	angles := make([]float64, count)
	for i := range angles {
		angles[i] = first + 2*math.Pi*float64(i)/float64(count)
	}
	return angles
}

// band joins two closed circles with different points, as a mesher of a CAD system does
// around a hole. Its facets are not parallel to the axis.
func band(low, high []float64, radius, lengthM float64) domain.Face {
	face := domain.Face{Key: "band", Vertices: append(circle(radius, 0, low), circle(radius, lengthM, high)...)}
	turn := func(angles []float64, i int) float64 { return angles[i%len(angles)] + 2*math.Pi*float64(i/len(angles)) }
	for i, j := 0, 0; i < len(low) || j < len(high); {
		a, b := i%len(low), len(low)+j%len(high)
		if j == len(high) || (i < len(low) && turn(low, i+1) <= turn(high, j+1)) {
			i++
			face.Triangles = append(face.Triangles, [3]int{a, i % len(low), b})
			continue
		}
		j++
		face.Triangles = append(face.Triangles, [3]int{a, len(low) + j%len(high), b})
	}
	return face
}

// moved turns a face around an axis that is parallel to no edge, and rounds it to the
// digits of a host with single precision.
func moved(f domain.Face, turned func(domain.Point) domain.Point) domain.Face {
	f.Vertices = slices.Clone(f.Vertices)
	for i, p := range f.Vertices {
		p = turned(p)
		f.Vertices[i] = domain.Point{float64(float32(p[0])), float64(float32(p[1])), float64(float32(p[2]))}
	}
	return f
}

func skew(p domain.Point) domain.Point {
	sin, cos := math.Sincos(0.7)
	p = domain.Point{cos*p[0] - sin*p[1], sin*p[0] + cos*p[1], p[2]}
	sin, cos = math.Sincos(-1.1)
	return domain.Point{p[0], cos*p[1] - sin*p[2], sin*p[1] + cos*p[2]}
}

func degrees(rad float64) float64 { return rad * 180 / math.Pi }

func TestACylinderCanMoveAlongItsAxis(t *testing.T) {
	staggered := func(count int, lengthM float64) domain.Face {
		return band(evenAngles(count, 0), evenAngles(count, math.Pi/float64(count)), 0.005, lengthM)
	}
	for name, face := range map[string]domain.Face{
		"8 facets":                     flowtest.PipeSnapshot(0.010, 0.014, 0.100, 8).Faces[0],
		"64 facets":                    flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64).Faces[0],
		"6 oblique facets":             staggered(6, 0.010),
		"64 oblique facets":            staggered(64, 0.0005),
		"fans between 7 and 40 points": band(evenAngles(7, 0.1), evenAngles(40, 0), 0.005, 0.004),
		"fans that start at a point":   band(evenAngles(8, 0), evenAngles(48, 0), 0.005, 0.010),
	} {
		if got := domain.MotionTilt(face, alongX); got != 0 {
			t.Errorf("%s: got %.3g degrees, want 0", name, degrees(got))
		}
		if got := domain.MotionTilt(moved(face, skew), skew(alongX)); got != 0 {
			t.Errorf("%s, turned and rounded: got %.3g degrees, want 0", name, degrees(got))
		}
	}
}

// irregularBand has the radius 1, and its points around the axis are random.
func irregularBand(random *rand.Rand, fewest, most int, lengthM float64) domain.Face {
	irregular := func() []float64 {
		angles := evenAngles(fewest+random.IntN(most-fewest+1), 0)
		for i := range angles {
			angles[i] += 0.8 * random.Float64() * 2 * math.Pi / float64(len(angles))
		}
		return angles
	}
	return band(irregular(), irregular(), 1, lengthM)
}

// The limits are the measured worst case of the comment at MotionTilt, rounded up.
func TestIrregularFacetsShowTheAxisApproximately(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	for _, c := range []struct {
		fewest, most    int
		shortest, limit float64 // the length, and the smallest wrong angle in degrees that never passes
	}{{5, 8, 5, 10}, {9, 20, 1, 10}, {21, 45, 0.5, 2}} {
		for range 200 {
			face := irregularBand(random, c.fewest, c.most, c.shortest+20*random.Float64())
			if got := domain.MotionTilt(face, alongX); got != 0 {
				t.Errorf("%d to %d points: got %.3g degrees along the axis, want 0", c.fewest, c.most, degrees(got))
			}
			for _, angle := range wrongAngles {
				for _, direction := range offAxis(angle) {
					if angle >= c.limit && domain.MotionTilt(face, direction) == 0 {
						t.Errorf("%d to %d points: %g degrees off the axis passes, want a refusal", c.fewest, c.most, angle)
					}
				}
			}
		}
	}
}

// These facets are tilted by 26 degrees, although their pattern is regular.
func TestFacetsThatDoNotShowTheAxisAreRefused(t *testing.T) {
	face := band(evenAngles(16, 0), evenAngles(16, math.Pi/16), 1, 0.04)
	if got := degrees(domain.MotionTilt(face, alongX)); math.Abs(got-25.6) > 0.1 {
		t.Errorf("got %.4g degrees along the axis, want 25.6: the case cannot be decided", got)
	}
}

// arc is a part of a cylinder around the x axis with its middle at -z.
func arc(facets int, angle float64) domain.Face {
	face := domain.Face{Key: "arc"}
	for i := range facets + 1 {
		sin, cos := math.Sincos(angle * (float64(i)/float64(facets) - 0.5))
		face.Vertices = append(face.Vertices, domain.Point{0, sin, -cos}, domain.Point{1, sin, -cos})
	}
	for i := range facets {
		a := 2 * i
		face.Triangles = append(face.Triangles, [3]int{a, a + 1, a + 3}, [3]int{a, a + 3, a + 2})
	}
	return face
}

// cone has its first radius at x = 0.
func cone(first, last, lengthM float64, segments int) domain.Face {
	face := band(evenAngles(segments, 0), evenAngles(segments, 0), first, lengthM)
	for i := segments; i < 2*segments; i++ {
		face.Vertices[i][1] *= last / first
		face.Vertices[i][2] *= last / first
	}
	return face
}

func TestAMotionThroughTheFaceHasItsLargestAngle(t *testing.T) {
	bore, sides := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64).Faces[0], flowtest.PipeSnapshot(0.010, 0.014, 0.100, 8).Faces[0]
	end := flowtest.FluidCylinder(0.010, 0.100, 64).Faces[1]
	tilted := func(angle float64) domain.Point { return domain.Point{math.Cos(angle), math.Sin(angle), 0} }
	for _, c := range []struct {
		name      string
		face      domain.Face
		direction domain.Point
		want      float64 // degrees
	}{
		{"across the cylinder", bore, domain.Point{0, 1, 0}, 87.2}, // the middle of a facet is 2.8 degrees from the y axis
		{"cylinder, 2 degrees off", bore, tilted(math.Pi / 90), 2},
		{"cylinder of 8 facets, 5 degrees off", sides, tilted(math.Pi / 36), 4.6},
		{"plane, across", end, alongX, 90},
		{"plane, 45 degrees", end, tilted(math.Pi / 4), 45},
		{"cone of 5 degrees", cone(0.005, 0.005+0.1*math.Tan(math.Pi/36), 0.1, 64), alongX, 5},
		{"short and coarse cone", cone(0.005, 0.007, 0.003, 8), alongX, 31.6},
		{"across a rounding of 3 facets", arc(3, math.Pi/2), domain.Point{0, 1, 0}, 30},
		{"across a rounding of 2 facets", arc(2, math.Pi/2), domain.Point{0, 1, 0}, 22.5},
	} {
		if got := degrees(domain.MotionTilt(c.face, c.direction)); math.Abs(got-c.want) > 0.1 {
			t.Errorf("%s: got %.4g degrees, want %g", c.name, got, c.want)
		}
	}
}

func TestADirectionWithFewDigitsIsInItsPlane(t *testing.T) {
	plane := domain.Face{Key: "plane", Vertices: []domain.Point{{0, 0, 0}, {1, 1, 0}, {0, 0, 1}}, Triangles: [][3]int{{0, 1, 2}}}
	if got := domain.MotionTilt(plane, domain.Point{0.707, 0.7075, 0}); got != 0 {
		t.Errorf("got %.3g degrees, want 0", degrees(got))
	}
	if got := domain.MotionTilt(plane, domain.Point{0.70, 0.71, 0}); got == 0 {
		t.Error("got 0 for a direction that is 0.4 degrees off, want its angle")
	}
}

// domain.Assemble gives the reason for facets that nobody can use.
func TestMotionOfAnInvalidFaceHasNoTilt(t *testing.T) {
	broken := domain.Face{Key: "broken", Vertices: []domain.Point{{0, 0, 0}}, Triangles: [][3]int{{0, 1, 2}}}
	if got := domain.MotionTilt(broken, alongX); got != 0 {
		t.Errorf("got %g, want 0", got)
	}
}
