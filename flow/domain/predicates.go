// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import (
	"cmp"
	"math"
	"math/big"
)

// triangleDistance is the distance to the plane if p is above or below the
// triangle, and otherwise the distance to the nearest edge.
func triangleDistance(p Point, t [3]Point) float64 {
	normal := triangleNormal(t).unit()
	above := normal != Point{}
	nearest := math.Inf(1)
	for i, from := range t {
		edge, arm := t[(i+1)%3].minus(from), p.minus(from)
		above = above && normal.dot(edge.cross(arm)) >= 0
		nearest = min(nearest, edgeDistance(arm, edge))
	}
	if above {
		return math.Abs(normal.dot(p.minus(t[0])))
	}
	return nearest
}

// edgeDistance is the distance from arm to the line from the origin to edge.
func edgeDistance(arm, edge Point) float64 {
	square := edge.dot(edge)
	if square == 0 {
		return arm.length()
	}
	along := min(max(arm.dot(edge)/square, 0), 1)
	return arm.minus(edge.times(along)).length()
}

// firstTouch gives the distance along the line to the first triangle that it
// touches, and false when it touches none.
func firstTouch(triangles [][3]Point, from, to Point) (float64, bool) {
	first, found := math.Inf(1), false
	for _, t := range triangles {
		if triangleTouches(t, from, to) {
			first, found = min(first, touchDepth(t, from, to)), true
		}
	}
	return first, found
}

// touchDepth is the distance from a point to the plane of a triangle along a
// line that touches the triangle. It is 0 when the triangle is too small or too
// steep for a rounded result, so that no touch looks farther than it is.
func touchDepth(t [3]Point, from, to Point) float64 {
	normal, path := triangleNormal(t), to.minus(from)
	part := normal.dot(t[0].minus(from)) / normal.dot(path)
	if math.IsNaN(part) {
		return 0
	}
	return min(max(part, 0), 1) * path.length()
}

// triangleTouches tells if the line between two points has a point in common
// with the triangle. The signs are exact and an edge belongs to its triangle, so
// a line cannot go between two adjacent triangles. A line in the plane of the
// triangle does not touch it: it only goes along the surface, and a line that
// goes into a body there also touches an adjacent triangle.
func triangleTouches(t [3]Point, from, to Point) bool {
	ab, bc, ca := volumeSign(from, to, t[0], t[1]), volumeSign(from, to, t[1], t[2]), volumeSign(from, to, t[2], t[0])
	if min(ab, bc, ca) < 0 && max(ab, bc, ca) > 0 {
		return false
	}
	start, end := volumeSign(t[0], t[1], t[2], from), volumeSign(t[0], t[1], t[2], to)
	return start != end
}

// volumeErrorBound is the largest rounding error of the sum in volumeSign, as a
// part of the sum of its absolute products. Each product has at most 8 roundings
// on its way into the sum, and the sum of the absolute products has as many.
// With the unit roundoff u = 2^-53 this gives 16u.
const volumeErrorBound = 16.0 / (1 << 53)

// volumeSign is the exact sign of the volume of the tetrahedron a, b, c, d: 1
// when a, b, c is counterclockwise seen from d, and 0 for four points in one
// plane. As orientation, it uses the rounded value only when
// the rounding error cannot change the sign.
func volumeSign(a, b, c, d Point) int {
	u, v, w := b.minus(a), c.minus(a), d.minus(a)
	volume, size := 0.0, 0.0
	for i := range u {
		j, k := (i+1)%3, (i+2)%3
		left, right := float64(v[j]*w[k]), float64(v[k]*w[j])
		volume += float64(u[i] * (left - right))
		size += float64(math.Abs(u[i]) * (math.Abs(left) + math.Abs(right)))
	}
	if math.Abs(volume) > volumeErrorBound*size {
		return cmp.Compare(volume, 0)
	}
	return exactVolumeSign(a, b, c, d)
}

func exactVolumeSign(a, b, c, d Point) int {
	var u, v, w [3]*big.Rat
	for i := range a {
		u[i], v[i], w[i] = exactDifference(b[i], a[i]), exactDifference(c[i], a[i]), exactDifference(d[i], a[i])
	}
	volume := new(big.Rat)
	for i := range u {
		j, k := (i+1)%3, (i+2)%3
		left, right := new(big.Rat).Mul(v[j], w[k]), new(big.Rat).Mul(v[k], w[j])
		volume.Add(volume, left.Mul(u[i], left.Sub(left, right)))
	}
	return volume.Sign()
}
