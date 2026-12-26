// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import (
	"fmt"
	"math"
	"math/big"
	"slices"

	"oblikovati.org/flow/flow/study"
)

// flatnessLimit is the largest distance of a loop vertex from the mean plane,
// as a part of the loop size. Facets of a plane face have only rounding errors,
// far below it. A study permits at most 200 cells across an opening, so a lid
// within the limit is wrong by less than a cell.
const flatnessLimit = 1e-3

// LidForOpening gives the triangles that close an opening. Their normal looks out of
// the fluid.
//
// For a body that is the fluid, loop 0 gives the face itself. For the fluid inside a
// part, each loop gives a lid over this loop, and loop 0 is the outline of the face. The
// face can be around the opening, as an end ring, or it can be the wall of the channel,
// see rimAngles.isWall. The lid of a wall is turned over.
//
//	lid, err := domain.LidForOpening(snap, s.Openings[0], s.Domain)
func LidForOpening(snap Snapshot, o study.Opening, kind study.DomainKind) (Face, error) {
	i := slices.IndexFunc(snap.Faces, func(f Face) bool { return f.Key == o.FaceKey })
	if i < 0 {
		return Face{}, fmt.Errorf("the face key %q is not in the snapshot, expected a face of the body", o.FaceKey)
	}
	if kind == study.DomainFluidBody {
		return LidForLoop(snap.Faces[i], o.Loop)
	}
	lid, rim, err := lidOverLoop(snap.Faces[i], o.Loop)
	if err != nil {
		return Face{}, err
	}
	return lookOut(snap, o, lid, rim)
}

// lookOut turns a lid whose normal points into the fluid. It refuses a lid that lies on a face
// of the body, because no fluid is there.
func lookOut(snap Snapshot, o study.Opening, lid Face, rim []Point) (Face, error) {
	facets := facetsAt(snap.Faces, rimEdges(rim))
	angles := anglesAt(facets, rim)
	if angles.isOnOwnFace() {
		return Face{}, fmt.Errorf("face %q: the lid over loop %d lies on this face, expected the rim of an opening", o.FaceKey, o.Loop)
	}
	if angles.isOnNeighbour() {
		neighbour := facets[rimEdges(rim)[0].reversed()].faceKey
		return Face{}, fmt.Errorf("face %q: the opening at loop %d is blocked: the face %q lies on its lid, expected a free opening", o.FaceKey, o.Loop, neighbour)
	}
	if angles.isWall() {
		turnOver(lid)
	}
	return lid, nil
}

func turnOver(lid Face) {
	for i, t := range lid.Triangles {
		lid.Triangles[i] = [3]int{t[0], t[2], t[1]}
	}
}

// LidForLoop gives the triangles that close one loop of a face. It uses only
// vertices of the loop, and its normal continues the normal of the face. Loop 0
// means the face itself, and gives the face.
//
//	lid, err := domain.LidForLoop(endFace, 1)
func LidForLoop(f Face, loop int) (Face, error) {
	if loop == 0 {
		_, err := BoundaryLoops(f)
		return f, err
	}
	lid, _, err := lidOverLoop(f, loop)
	return lid, err
}

// lidOverLoop also gives the points of the loop in its direction.
func lidOverLoop(f Face, loop int) (lid Face, rim []Point, err error) {
	loops, err := BoundaryLoops(f)
	if err != nil {
		return Face{}, nil, err
	}
	if len(loops) == 0 {
		return Face{}, nil, fmt.Errorf("face %q has no loop %d: the face is closed, expected a face with a rim", f.Key, loop)
	}
	if loop < 0 || loop >= len(loops) {
		return Face{}, nil, fmt.Errorf("face %q has no loop %d, expected a loop from 0 to %d", f.Key, loop, len(loops)-1)
	}
	if lid, err = closeLoop(loopPoints(f, loops[loop])); err != nil {
		return Face{}, nil, fmt.Errorf("face %q: loop %d %w", f.Key, loop, err)
	}
	lid.Key = f.Key
	return lid, loopPoints(f, loops[loop]), nil
}

// closeLoop makes a lid. The lid uses each edge of the rim in the direction
// opposite to the face, and thus its normal continues that of the face.
func closeLoop(rim []Point) (Face, error) {
	slices.Reverse(rim)
	normal := loopNormal(rim)
	if err := checkFlat(rim, normal); err != nil {
		return Face{}, err
	}
	triangles, err := clipEars(flatCorners(rim, normal))
	return Face{Vertices: rim, Triangles: triangles}, err
}

func checkFlat(rim []Point, normal Point) error {
	var center Point
	for _, p := range rim {
		center = center.plus(p.times(1 / float64(len(rim))))
	}
	distance, radius := 0.0, 0.0
	for _, p := range rim {
		arm := p.minus(center)
		distance = max(distance, math.Abs(arm.dot(normal.unit())))
		radius = max(radius, arm.length())
	}
	if limit := flatnessLimit * 2 * radius; distance > limit {
		return fmt.Errorf("is not flat: a vertex is %.3g m from the mean plane, expected at most %.3g m; use a fluid body for this opening", distance, limit)
	}
	return nil
}

// flatCorner is a loop vertex in the plane of two coordinate axes.
type flatCorner [2]float64

// flatCorners omits the coordinate along which the normal is longest. The other
// two stay exact, so an orientation test on them can be exact too. The order of
// the axes makes the loop counterclockwise.
//
// The normal is rounded, so its sign can be wrong for a loop with almost no area.
// The loop is then clockwise, and its exact signed area is negative. The signed
// areas of the triangles of clipEars always have this same sum, but each of them
// is positive by an exact test. clipEars can thus not finish and gives an error,
// and never a lid that is turned over.
func flatCorners(rim []Point, normal Point) []flatCorner {
	longest := 0
	for axis := range normal {
		if math.Abs(normal[axis]) > math.Abs(normal[longest]) {
			longest = axis
		}
	}
	u, v := (longest+1)%3, (longest+2)%3
	if normal[longest] < 0 {
		u, v = v, u
	}
	corners := make([]flatCorner, len(rim))
	for i, p := range rim {
		corners[i] = flatCorner{p[u], p[v]}
	}
	return corners
}

// clipEars cuts a counterclockwise loop into triangles that use all corners.
func clipEars(corners []flatCorner) ([][3]int, error) {
	ring := make([]int, len(corners))
	for i := range ring {
		ring[i] = i
	}
	triangles := make([][3]int, 0, len(corners))
	for start := 0; len(ring) >= 3; {
		ear := findEar(corners, ring, start)
		if ear < 0 {
			return nil, fmt.Errorf("cannot be closed: %d corners remain without a triangle, expected a loop that has an area and does not cross itself", len(ring))
		}
		triangles = append(triangles, earTriangle(ring, ear))
		ring = slices.Delete(ring, ear, ear+1)
		// Go past the neighbour. Ears one after the other would all share one
		// corner and be long and thin.
		start = ear + 1
	}
	return triangles, nil
}

func earTriangle(ring []int, at int) [3]int {
	n := len(ring)
	return [3]int{ring[(at+n-1)%n], ring[at], ring[(at+1)%n]}
}

// findEar gives the place of the first ear in ring from start on, or -1.
func findEar(corners []flatCorner, ring []int, start int) int {
	for i := range ring {
		at := (start + i) % len(ring)
		if isEar(corners, ring, earTriangle(ring, at)) {
			return at
		}
	}
	return -1
}

// isEar is true for a triangle with an area that no other corner of the ring
// touches. A corner on the edge of the triangle also refuses it, because the
// remaining loop would then touch itself.
func isEar(corners []flatCorner, ring []int, ear [3]int) bool {
	a, b, c := corners[ear[0]], corners[ear[1]], corners[ear[2]]
	if orientation(a, b, c) <= 0 {
		return false
	}
	return !slices.ContainsFunc(ring, func(i int) bool {
		p := corners[i]
		return !slices.Contains(ear[:], i) &&
			orientation(a, b, p) >= 0 && orientation(b, c, p) >= 0 && orientation(c, a, p) >= 0
	})
}

// orientationErrorBound is the largest rounding error of the cross product in
// orientation, as a part of the sum of its two products. Each product has three
// roundings, and the difference and the sum have one each. With the unit
// roundoff u = 2^-53 this gives 3u and terms in u², which 4u covers.
const orientationErrorBound = 4.0 / (1 << 53)

// orientation is the exact sign of the area of the triangle a, b, c: 1 for
// counterclockwise, -1 for clockwise, 0 for three points on one line. It uses
// the rounded value only when the rounding error cannot change the sign.
func orientation(a, b, c flatCorner) int {
	left := (b[0] - a[0]) * (c[1] - a[1])
	right := (b[1] - a[1]) * (c[0] - a[0])
	area := float64(left) - float64(right) // see the conversions in cross
	bound := orientationErrorBound * (math.Abs(left) + math.Abs(right))
	if area > bound {
		return 1
	}
	if area < -bound {
		return -1
	}
	return exactOrientation(a, b, c)
}

func exactOrientation(a, b, c flatCorner) int {
	left := new(big.Rat).Mul(exactDifference(b[0], a[0]), exactDifference(c[1], a[1]))
	right := new(big.Rat).Mul(exactDifference(b[1], a[1]), exactDifference(c[0], a[0]))
	return left.Cmp(right)
}

func exactDifference(a, b float64) *big.Rat {
	return new(big.Rat).Sub(new(big.Rat).SetFloat64(a), new(big.Rat).SetFloat64(b))
}

// HydraulicDiameter is 4 times the area divided by the perimeter, in metres. All
// loops of the face are part of the perimeter. It is 0 for a face without a
// perimeter or with facets that are not valid.
//
//	d := domain.HydraulicDiameter(lid)
func HydraulicDiameter(lid Face) float64 {
	rim, err := boundaryEdges(lid)
	if err != nil || len(rim) == 0 {
		return 0
	}
	perimeter := 0.0
	for _, e := range rim {
		perimeter += lid.Vertices[e.to].minus(lid.Vertices[e.from]).length()
	}
	return 4 * Area(lid) / perimeter
}
