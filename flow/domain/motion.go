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
	around Point   // direction of the rest of the normal
	areaM2 float64 // seen along the direction
	widthM float64 // the longest side, seen along the direction
}

// MotionTilt is the largest angle in radians between a direction and the facets of a
// face. It is 0 when the face can move in this direction on itself, for example a
// cylinder along its axis: only then a moving wall pushes no fluid through itself. It is
// also 0 for facets that are not valid, as Area is.
//
// The facets of a curved face are only approximate, and a facet can be tilted although
// the face is not. The corners of the facets are on the face, so the size of this error
// is known, and no larger tilt passes: see isApproximation.
//
//	tilt := domain.MotionTilt(bore, domain.Point{1, 0, 0}) // 0 for a bore along x
func MotionTilt(f Face, direction Point) float64 {
	if f.check() != nil {
		return 0
	}
	facets := f.seenAlong(direction.unit())
	if !slices.ContainsFunc(facets, facetView.isTilted) {
		return 0
	}
	touching, worst := f.facetsAtCorners(), 0.0
	for i, facet := range facets {
		tilt := math.Asin(min(1, math.Abs(facet.along)))
		if facet.isTilted() && tilt > worst && !facet.isApproximation(facets, touching[i]) {
			worst = tilt
		}
	}
	return worst
}

func (f Face) seenAlong(direction Point) []facetView {
	facets := make([]facetView, len(f.Triangles))
	for i, t := range f.corners() {
		normal := triangleNormal(t)
		along := normal.unit().dot(direction)
		facets[i] = facetView{
			along:  along,
			around: normal.unit().minus(direction.times(along)).unit(),
			areaM2: math.Abs(normal.dot(direction)) / 2,
		}
		for corner := range t {
			side := t[(corner+1)%3].minus(t[corner])
			facets[i].widthM = max(facets[i].widthM, side.minus(direction.times(side.dot(direction))).length())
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
//     side or not at all. A cone and a wrong direction have only one side.
//   - The curve turns from the middle of a facet to the middle of its neighbour by the
//     angle between their normals, and so by not more than two times this angle from one
//     corner to another. A triangle with the longest side w between points of a curve that
//     turns by 2a has at most the area w²/4 tan(a). A face that curves in the direction
//     of the motion does not turn at all when it is seen like this.
func (v facetView) isApproximation(facets []facetView, touching []int) bool {
	turn, otherSide := 0.0, false
	for _, i := range touching {
		neighbour := facets[i]
		if angle := math.Atan2(v.around.cross(neighbour.around).length(), v.around.dot(neighbour.around)); angle < math.Pi/2 {
			turn = max(turn, angle) // a larger angle is no part of the same curve
		}
		otherSide = otherSide || !neighbour.isTilted() || neighbour.along*v.along < 0
	}
	return otherSide && v.areaM2 <= v.widthM*v.widthM/4*math.Tan(turn)
}
