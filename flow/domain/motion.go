// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import (
	"math"
	"slices"
)

// facetView is one facet, seen along the direction of a motion. For a direction in the
// face, all facets are seen from their edge.
type facetView struct {
	along  float64 // part of the normal along the direction, the sine of the tilt
	around Point   // the rest of the normal, with the length of two times the area
	sides  [3]Point
	seen   [3]Point // the sides without their part along the direction
}

// MotionTilt tells in radians how far a direction is away from a motion of a face on
// itself. It is 0 when the face can move in this direction on itself, for example a
// cylinder along its axis: only then a moving wall pushes no fluid through itself. It is
// also 0 for facets that are not valid, as Area is.
//
// A face with an Axis is a cylinder or a cone, and the result is the angle between the
// direction and the axis. It is never below the half angle of a cone, because a cone does
// not move on itself along its axis. The shape of the facets has no effect, and the
// limits below do not apply. An axis with a wrong number is not used.
//
// Without an axis, the result is the largest angle between the direction and the facets.
// The facets of a curved face are only approximate, and a facet can be tilted although
// the face is not. Such a tilt passes when the direction is almost the best one of the
// face (see facetSpread.isBest) and the tilt can come from the facets (see
// isApproximation). All other directions have their angle, also when the facets are too
// coarse to show the axis.
//
// With regular facets, which have sides along the axis, only the axis passes. Irregular
// facets show the axis less exactly: a wrong direction can pass, and the correct axis can
// be refused. These are the largest wrong angles that passed, rounded up. They are measured
// with random facets between the two ends of a face, not proved. The lengths were 0.5 to 20
// times the radius, with 40,000 faces for each of 9 lengths (10,000 for 21 to 30 points):
//
//	points around a bore    3 or 4: 31°   5 to 8: 24°   9 to 20: 11°   21 to 30: 2°
//	facets on a quarter     2: 28°        3: 13°        8: 1°
//
// The axis itself was refused for 37 % or more of the bores with 3 or 4 points and for 12 %
// or more of the quarters with 2 facets. With 5 to 8 points it was 81 % at the length 0.5,
// 23 % at 1, and less than 0.1 % from 3. With 9 or more points it was less than 0.1 %. More
// rows of random points between the ends make it worse: 12 points around and 20 rows were
// refused in all cases up to the length 2. A cone of 1 degree can also pass when its
// irregular facets are tilted by more than that.
//
//	tilt := domain.MotionTilt(bore, domain.Point{1, 0, 0}) // 0 for a bore along x
func MotionTilt(f Face, direction Point) float64 {
	if f.check() != nil {
		return 0
	}
	direction = direction.unit()
	if f.Axis != nil && f.Axis.check() == nil {
		return f.tiltFromAxis(direction)
	}
	return f.tiltOfFacets(direction)
}

// tiltOfFacets needs a direction with the length 1.
func (f Face) tiltOfFacets(direction Point) float64 {
	facets := f.seenAlong(direction)
	if !slices.ContainsFunc(facets, facetView.isTilted) {
		return 0
	}
	touching, best, worst := f.facetsAtCorners(), f.spread().isBest(direction), 0.0
	for i, facet := range facets {
		if !facet.isTilted() || (best && facet.isApproximation(facets, touching[i])) {
			continue
		}
		worst = max(worst, math.Asin(min(1, math.Abs(facet.along))))
	}
	return worst
}

func (f Face) seenAlong(direction Point) []facetView {
	acrossOnly := func(p Point) Point { return p.minus(direction.times(p.dot(direction))) }
	facets := make([]facetView, len(f.Triangles))
	for i, t := range f.corners() {
		normal := triangleNormal(t)
		facets[i] = facetView{along: normal.unit().dot(direction), around: acrossOnly(normal)}
		for corner := range t {
			side := t[(corner+1)%3].minus(t[corner])
			facets[i].sides[corner], facets[i].seen[corner] = side, acrossOnly(side)
		}
	}
	return facets
}

// facetsAtCorners gives for each facet the facets that have a corner at the same place,
// also over a seam, where the points are there two times.
func (f Face) facetsAtCorners() [][]int {
	at := map[Point][]int{}
	for i, t := range f.corners() {
		for _, corner := range t {
			at[corner] = append(at[corner], i)
		}
	}
	touching := make([][]int, len(f.Triangles))
	for i, t := range f.corners() {
		touching[i] = slices.Concat(at[t[0]], at[t[1]], at[t[2]])
	}
	return touching
}

// isTilted uses the limit that also calls a loop flat. A direction with 4 digits and
// facets in single precision are far below it. For a flat wall that still passes, the
// check of the mass balance after the solve finds a flow that is not small.
func (v facetView) isTilted() bool { return !(math.Abs(v.along) <= flatnessLimit) }

// isApproximation tells if the tilt of a facet can come from the facets, and not from
// the face. A face that moves on itself is a curve when it is seen along the direction,
// and the corners of each facet are on this curve. Two facts follow:
//
//   - Beside a facet that is tilted to one side there is one that is tilted to the other
//     side or not at all. A regular cone and a wrong direction have only one side.
//   - Each side of a facet is seen as a chord of the curve. It goes along the curve, and
//     not across it, within the angle by which the curve turns at the facet. A side along
//     a bend, a sphere, or a cone goes across.
func (v facetView) isApproximation(facets []facetView, touching []int) bool {
	var normal Point
	otherSide := false
	for _, i := range touching {
		normal = normal.plus(facets[i].around)
		otherSide = otherSide || !facets[i].isTilted() || facets[i].along*v.along < 0
	}
	normal = normal.unit()
	turn := 0.0
	for _, i := range touching {
		angle := math.Atan2(facets[i].around.cross(normal).length(), facets[i].around.dot(normal))
		if angle < math.Pi/2 { // a larger angle is no part of the same curve
			turn = max(turn, angle)
		}
	}
	return otherSide && v.goesAlongTheCurve(normal, math.Sin(turn))
}

func (v facetView) goesAlongTheCurve(normal Point, sinTurn float64) bool {
	for i, seen := range v.seen {
		if math.Abs(seen.dot(normal)) > sinTurn*seen.length()+flatnessLimit*v.sides[i].length() {
			return false
		}
	}
	return true
}
