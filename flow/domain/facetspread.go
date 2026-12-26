// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import "math"

const (
	// axisLimit is the largest angle in radians between a direction and the best direction
	// of a face whose facets are tilted. A wall with this error in its direction pushes
	// 9 % of its speed through a part of its face.
	axisLimit = 5 * math.Pi / 180
	// knownAxis is the largest mean square of the tilt, as a part of the mean square for a
	// motion across the axis. With more, the best direction of the facets tells little
	// about the axis. The value is a choice and not a proof: it also refuses some faces
	// whose best direction is good.
	knownAxis = 0.1
)

// facetSpread is the sum of area × n nᵀ over the facets, divided by the area. d·M·d is the
// mean square of the normal part of a direction d. The direction with the least normal
// part is thus the vector of the smallest eigenvalue: the axis of a cylinder.
type facetSpread [3][3]float64

func (f Face) spread() facetSpread {
	var sum facetSpread
	area := 0.0
	for _, t := range f.corners() {
		normal := triangleNormal(t)
		area += normal.length()
		for i, part := range normal.unit() {
			for j := range normal {
				sum[i][j] += part * normal[j]
			}
		}
	}
	for i := range sum {
		sum[i] = Point(sum[i]).times(1 / area)
	}
	return sum
}

// isBest tells if a direction is almost the one with the least normal part. For the
// eigenvalues e1 ≤ e2 ≤ e3 and the angle a to the best direction, the normal part has at
// least the mean square e1 + (e2 - e1) sin²a. Its excess over e1 thus limits the angle:
//
//   - Regular facets of a cylinder have e1 = 0 and permit nothing.
//   - Other facets have an e1 that measures how much they are tilted. The excess can be as
//     large as e1, and the angle can be axisLimit.
//   - A sphere has e1 = e2 and no best direction. Such a case cannot be decided, and it
//     does not pass. In a flat face each direction is good, and MotionTilt does not ask.
func (m facetSpread) isBest(direction Point) bool {
	least, middle := m.lowEigenvalues()
	if least > knownAxis*middle {
		return false
	}
	excess, gap := m.meanSquare(direction)-least, middle-least
	sin := math.Sin(axisLimit)
	return excess <= min(least, gap*sin*sin)+gap*flatnessLimit*flatnessLimit
}

func (m facetSpread) meanSquare(d Point) float64 {
	return d.dot(Point{Point(m[0]).dot(d), Point(m[1]).dot(d), Point(m[2]).dot(d)})
}

// lowEigenvalues gives the two smaller eigenvalues of the matrix. They can be near 0 and
// near each other, where the trigonometric solution of the cubic equation has few correct
// digits. It thus gives only the largest one, and the others come from their sum and their
// product.
func (m facetSpread) lowEigenvalues() (least, middle float64) {
	largest := m.largestEigenvalue()
	sum := m[0][0] + m[1][1] + m[2][2] - largest
	product := m.determinant() / largest // the sum of all three is 1, so the largest is not 0
	middle = (sum + math.Sqrt(max(0, sum*sum-4*product))) / 2
	return sum - middle, middle
}

func (m facetSpread) determinant() float64 { return Point(m[0]).cross(m[1]).dot(m[2]) }

func (m facetSpread) largestEigenvalue() float64 {
	mean := (m[0][0] + m[1][1] + m[2][2]) / 3
	square := 0.0
	for i := range m {
		m[i][i] -= mean
		square += Point(m[i]).dot(m[i])
	}
	size := math.Sqrt(square / 6)
	if size == 0 { // a complete sphere
		return mean
	}
	angle := math.Acos(max(-1, min(1, m.determinant()/(2*size*size*size)))) / 3
	return mean + 2*size*math.Cos(angle)
}
