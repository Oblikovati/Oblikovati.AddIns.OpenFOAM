// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import (
	"math"
	"slices"
)

// A rim is a closed loop of edges between two sides of a body. For the fluid in a pipe, the end
// ring is on one side and the wall of the bore is on the other side. Each of the two can be many
// CAD faces. A lid closes the rim.
//
// The angle of a side is the angle between the lid and the side through the empty space, which
// is the space that the solid does not have. The usual values are:
//
//	end ring 180 degrees, wall of a bore 90 degrees
//	countersink of 90 degrees at its small rim: 135 degrees, and 90 degrees for the bore behind it
//	the same countersink at its large rim: 45 degrees, and 180 degrees for the ring around it
//	outer chamfer that goes to a sharp edge: 225 degrees, and 90 degrees for the bore

const (
	// noNeighbourAngle is for an edge that no second face has. It is the middle between the wall
	// of a bore and an end ring, so a face alone is the wall up to this angle.
	noNeighbourAngle = 3 * math.Pi / 4
	// flatAngle is the largest angle, from 0 and from a full turn, of a face that is on its lid.
	// It is far above rounding errors, and far below the angle of a facet of a round edge.
	flatAngle = 1e-3
	// convexAngle is how much more than a half turn the empty space at an opening has. The
	// facets of a round edge have more. Two parts of one channel with the same width have 0 in
	// the mean.
	convexAngle = math.Pi / 180
	// equalAngle is the largest difference of two equal angles, from rounding errors.
	equalAngle = 1e-6
)

// pointEdge is an edge of a facet between two places. Neighbours have equal points on their
// common edge and use it in opposite directions.
type pointEdge struct{ from, to Point }

func (e pointEdge) reversed() pointEdge { return pointEdge{e.to, e.from} }

func rimEdges(rim []Point) []pointEdge {
	edges := make([]pointEdge, len(rim))
	for i, p := range rim {
		edges[i] = pointEdge{p, rim[(i+1)%len(rim)]}
	}
	return edges
}

// rimAngles are the mean angles of the two sides of a rim, from 0 to a full turn. own is the
// side of the face that gives the loop, and other is the side of its neighbours.
type rimAngles struct{ own, other float64 }

// anglesAt measures the sides of a loop. rim has the points in the direction of the loop, and
// facets has the edges of the rim, see facetsAt.
func anglesAt(facets map[pointEdge]edgeFacet, rim []Point) rimAngles {
	loop := loopNormal(rim).unit()
	var own, other angleSum
	for _, e := range rimEdges(rim) {
		along := e.to.minus(e.from)
		inLid := loop.cross(along.unit()) // from the edge into the lid
		own.add(facets[e].normal, along, inLid)
		other.add(facets[e.reversed()].normal, along.times(-1), inLid)
	}
	return rimAngles{own.mean(), other.mean()}
}

// edgeFacet is the triangle that uses an edge: its face, and its normal of length 1.
type edgeFacet struct {
	faceKey string
	normal  Point
}

// facetsAt gives the triangle that uses an edge, for each edge in its two directions.
func facetsAt(faces []Face, edges []pointEdge) map[pointEdge]edgeFacet {
	wanted := make(map[pointEdge]bool, 2*len(edges))
	for _, e := range edges {
		wanted[e], wanted[e.reversed()] = true, true
	}
	facets := make(map[pointEdge]edgeFacet, len(wanted))
	for _, f := range faces {
		if f.check() != nil {
			continue // a fault of a different face
		}
		for _, t := range f.corners() {
			for i, from := range t {
				if e := (pointEdge{from, t[(i+1)%3]}); wanted[e] && triangleNormal(t) != (Point{}) {
					facets[e] = edgeFacet{f.Key, triangleNormal(t).unit()}
				}
			}
		}
	}
	return facets
}

// angleSum adds directions and not numbers, because 1 degree and 359 degrees have the mean 0.
type angleSum struct{ cosine, sine float64 }

// add has the weight of the length of the edge. The solid is below the facet, thus the empty
// space goes from the facet through its normal to the lid.
func (s *angleSum) add(normal, along, inLid Point) {
	length := along.length()
	sine, cosine := math.Sincos(noNeighbourAngle)
	if normal != (Point{}) {
		inFacet := normal.cross(along.unit())
		cosine, sine = inLid.dot(inFacet), inLid.dot(normal)
	}
	s.cosine += float64(length * cosine)
	s.sine += float64(length * sine)
}

func (s angleSum) mean() float64 {
	angle := math.Atan2(s.sine, s.cosine)
	if angle < 0 {
		angle += 2 * math.Pi
	}
	return angle
}

// isWall tells if the face of the loop is the wall of the channel, and not a face around the
// opening. The fluid is on the side of the lid with the smaller angle, because the space there
// is narrower: outside the part, the space opens. The same is true where a port goes into a wider
// chamber of the part, and the side of the port then counts as the fluid. With equal angles, as
// at a sharp edge in the middle of a channel, the face counts as one around the opening.
//
// The geometry of the face alone cannot give the answer. A countersink around a bore and a bore
// that becomes wider can be the same cone, with the fluid on different sides of the same rim.
func (a rimAngles) isWall() bool { return a.own < a.other-equalAngle }

// isOnOwnFace tells if the lid lies on the face that gives the loop, as over the outline of an
// end ring.
func (a rimAngles) isOnOwnFace() bool { return isFlatAngle(a.own) }

// isOnNeighbour tells if the lid lies on the face at the other side.
func (a rimAngles) isOnNeighbour() bool { return isFlatAngle(a.other) }

func isFlatAngle(angle float64) bool { return min(angle, 2*math.Pi-angle) < flatAngle }

// isOpening tells if fluid can pass a lid on this rim to the outside. It is false for these rims:
//
//   - A face is on the lid, for example at the outline of an end ring or at the flat bottom of
//     a hole.
//   - The solid is in the plane of the lid, as at the foot of a boss. The angles then go through
//     the solid and are more than a full turn.
//   - The solid goes around the rim, as between a hole and its bottom, or the rim is between two
//     parts of one channel with the same width. The angles are then a half turn or less.
//
// The rule looks only at the angles. It thus also accepts a rim inside the part where a port goes
// into a wider chamber: there the space opens in the same way as outside the part. RoomsInFront
// looks for free space in front of a rim that the part goes beyond, and the user gets a warning.
// It is no refusal, because an opening at an inner side of a part, for example of an L, or beside
// a feature that goes farther, has the same space. A very shallow step gives no warning.
func (a rimAngles) isOpening() bool {
	empty := a.own + a.other
	return !a.isOnOwnFace() && !a.isOnNeighbour() && empty > math.Pi+convexAngle && empty < 2*math.Pi
}

// rimLoop is a loop of a face, with its points in the direction of the loop.
type rimLoop struct {
	loopSource
	rim []Point
}

func rimLoops(f Face) ([]rimLoop, error) {
	loops, err := BoundaryLoops(f)
	found := make([]rimLoop, len(loops))
	for i, loop := range loops {
		found[i] = rimLoop{loopSource{f.Key, i}, loopPoints(f, loop)}
	}
	return found, err
}

// touchingLoops gives the loops of a face, and those of its neighbours that have an edge in
// common with it, in the order of the snapshot.
func touchingLoops(snap Snapshot, face Face) ([]rimLoop, error) {
	own, err := rimLoops(face)
	if err != nil {
		return nil, err
	}
	touched := map[pointEdge]bool{}
	for _, l := range own {
		for _, e := range rimEdges(l.rim) {
			touched[e], touched[e.reversed()] = true, true
		}
	}
	var found []rimLoop
	for _, f := range snap.Faces {
		loops, err := rimLoops(f)
		if err != nil {
			continue // a fault of a different face
		}
		found = append(found, slices.DeleteFunc(loops, func(l rimLoop) bool {
			return !slices.ContainsFunc(rimEdges(l.rim), func(e pointEdge) bool { return touched[e] })
		})...)
	}
	return found, nil
}

// place is a loop at which a lid closes an opening.
type place struct {
	loopSource
	corners []Point // of the rim, sorted, so that two faces give an equal list
	rank    int
}

// placesAt gives the openings whose rim a face touches, in the order of the snapshot. One rim
// has one place, also when more than one face has it as a loop. A rim whose two sides are both
// divided into faces is no loop of a face, and thus has no place.
func placesAt(snap Snapshot, face Face) ([]place, error) {
	loops, err := touchingLoops(snap, face)
	if err != nil {
		return nil, err
	}
	var edges []pointEdge
	for _, l := range loops {
		edges = append(edges, rimEdges(l.rim)...)
	}
	facets := facetsAt(snap.Faces, edges) // one time for all loops, because it reads all facets
	var places []place
	for _, l := range loops {
		if angles := anglesAt(facets, l.rim); angles.isOpening() && !l.isBentOutline() {
			places = addPlace(places, place{l.loopSource, sortedPoints(l.rim), rankOf(angles, l.faceKey == face.Key)})
		}
	}
	return places, nil
}

// isBentOutline is true for the outline of a part of a wall, for example of a half of a bore.
// It is no rim of an opening. A hole that is not flat stays, so that the user sees the reason.
func (l rimLoop) isBentOutline() bool {
	return l.loop == 0 && checkFlat(l.rim, loopNormal(l.rim)) != nil
}

func sortedPoints(rim []Point) []Point { return slices.SortedFunc(slices.Values(rim), comparePoints) }

// addPlace keeps the best face of each rim.
func addPlace(places []place, found place) []place {
	same := slices.IndexFunc(places, func(p place) bool { return slices.Equal(p.corners, found.corners) })
	if same < 0 {
		return append(places, found)
	}
	if found.rank > places[same].rank {
		places[same] = found
	}
	return places
}

// rankOf prefers a face around the opening to the wall of the channel, and then the clicked
// face. The first face of the snapshot wins between equal ranks.
func rankOf(angles rimAngles, isClicked bool) int {
	rank := 0
	if !angles.isWall() {
		rank += 2
	}
	if isClicked {
		rank++
	}
	return rank
}
