// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import (
	"fmt"
	"maps"
	"math"
	"slices"

	"oblikovati.org/flow/flow/study"
)

// CodeFrontInPart is the code of an opening with free space in front of it that the part goes
// beyond, in the direction in which the opening looks. It does not block a run: the channel can
// go on there, as from a port into a wider chamber, or the part only has an inner side there, as
// an L has.
const CodeFrontInPart = "opening.frontInPart"

// RoomsInFront gives the openings with free space in front of their lids that the part goes
// beyond, each with the largest distance in metres that a point there has from all faces. The
// other lids of the study count as open. A study whose body is the fluid has none, because the
// fluid is then only the body. An opening without a lid is not in the result.
//
//	found := domain.CheckFronts(domain.RoomsInFront(s, snap), size.SurfaceM)
func RoomsInFront(s study.Study, snap Snapshot) map[study.PatchID]float64 {
	rooms := map[study.PatchID]float64{}
	if s.Domain != study.DomainInternal {
		return rooms
	}
	for _, o := range s.Openings {
		lid, err := LidForOpening(snap, o, s.Domain)
		if err != nil {
			continue // CheckWitnesses and Assemble name it
		}
		if room := roomInFront(snap, lid); room > 0 {
			rooms[o.Patch] = room
		}
	}
	return rooms
}

// CheckFronts gives a finding for each opening with room for one cell or more in front of it, in
// the order of the patch IDs. cellM is the edge of a surface cell in metres.
//
//	found := domain.CheckFronts(map[study.PatchID]float64{"L0002": 0.005}, 0.0008)
func CheckFronts(roomM map[study.PatchID]float64, cellM float64) []study.Finding {
	var found []study.Finding
	for _, patch := range slices.Sorted(maps.Keys(roomM)) {
		if !HasFrontRoom(roomM[patch], cellM) {
			continue
		}
		found = append(found, study.Finding{Code: CodeFrontInPart, Target: string(patch), Message: fmt.Sprintf(
			"the space in front of %s is within the outer limits of the part, and Flow does not calculate the flow there", patch)})
	}
	return found
}

// HasFrontRoom tells if a room in front of a lid has a place for a surface cell.
//
//	inPart := domain.HasFrontRoom(candidate.FrontRoomM, 0.0008)
func HasFrontRoom(roomM, cellM float64) bool { return cellM > 0 && roomM >= cellM }

// roomInFront looks for the proof of FindSeeds on the front side of a lid: a point with a free
// path from the lid and in empty space, which is not beyond the part. It gives the largest
// distance of such a point from all faces, or 0 without a point.
//
// FindSeeds compares with the box of the part along the axes. Here this would be wrong: when the
// part is not parallel to the axes, the space in front of each real end is in this box. How far
// the part goes in the direction of the lid does not change when the part turns, and for a lid
// that looks along an axis it gives the same answer as the box.
func roomInFront(snap Snapshot, lid Face) float64 {
	diameter := HydraulicDiameter(lid)
	if !(diameter > 0) || slices.ContainsFunc(snap.Faces, func(f Face) bool { return f.check() != nil }) {
		return 0
	}
	search, path := frontSearch(snap, lid, diameter)
	endM, room := path.endOf(snap.Faces)-path.marginM, 0.0
	for _, part := range seedDepths {
		p := path.at(part * diameter)
		if part*diameter < endM && search.check(p, path) == nil { // the end first, because it is quick
			room = max(room, search.surface.distance(p))
		}
	}
	return room
}

// endOf is the distance from the lid to the farthest corner of the faces, along the path.
func (p inwardPath) endOf(faces []Face) float64 {
	end := math.Inf(-1)
	for _, f := range faces {
		for _, t := range f.corners() {
			for _, corner := range t {
				end = max(end, corner.minus(p.start).dot(p.inward))
			}
		}
	}
	return end
}

// frontLid is the patch of the lid in a frontSearch. The faces have no patch there.
const frontLid study.PatchID = "front"

// frontSearch asks for no distance, because the caller does not know the size of the cells. Its
// box has no limits, because roomInFront has its own rule for the end of the part.
func frontSearch(snap Snapshot, lid Face, diameterM float64) (insideSearch, inwardPath) {
	own := Region{Patch: frontLid, Triangles: lid.corners()}
	path := inwardPath{opening: study.Opening{Patch: frontLid}, marginM: pathMargin * diameterM, lidDiameterM: diameterM}
	start, inward := own.startPoint(path.marginM)
	path.start, path.inward = start, inward.times(-1)
	var surface Surface
	for _, f := range snap.Faces {
		surface.Regions = append(surface.Regions, Region{Triangles: f.corners()})
	}
	surface.Regions = append(surface.Regions, own)
	for axis := range surface.Min {
		surface.Min[axis], surface.Max[axis] = math.Inf(-1), math.Inf(1)
	}
	return insideSearch{faces: snap.Faces, surface: surface, winding: insideWinding[study.DomainInternal]}, path
}

func (s Surface) distance(p Point) float64 {
	nearest := s.Regions[0].distance(p)
	for _, r := range s.Regions[1:] {
		nearest = min(nearest, r.distance(p))
	}
	return nearest
}
