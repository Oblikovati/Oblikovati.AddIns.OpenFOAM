// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import (
	"cmp"
	"fmt"
	"slices"

	"oblikovati.org/flow/flow/study"
)

// directedPart is the smallest length of the area vector, as a part of the area, of a face that
// still looks to one side. A closed ring of facets, for example the side of a cylinder, has 0.
const directedPart = 0.1

// Candidate is a place where a user can open the flow domain. The opening has no patch ID
// yet.
type Candidate struct {
	Opening   study.Opening
	Lid       Face // empty with a Fault about the rim
	DiameterM float64
	Fault     error // why it cannot be an opening, or nil
}

// OpeningsAt gives the openings that a click on a face can mean, the largest first. For the
// fluid inside a part, these are the openings whose rim the face touches: a click on the end
// ring or on a part of it gives the bore, and a click on the wall of the bore gives both ends.
// For a body that is the fluid, it is the face itself.
//
//	found, err := domain.OpeningsAt(snap, "0a1b2c", study.DomainInternal)
func OpeningsAt(snap Snapshot, faceKey string, kind study.DomainKind) ([]Candidate, error) {
	faces, err := facesByKey(snap)
	if err != nil {
		return nil, err
	}
	face, known := faces[faceKey]
	if !known {
		return nil, fmt.Errorf("the face key %q is not in the snapshot, expected a face of the body", faceKey)
	}
	if kind == study.DomainFluidBody {
		return []Candidate{candidate(snap, face, 0, kind)}, nil
	}
	places, err := placesAt(snap, face)
	found := make([]Candidate, len(places))
	for i, p := range places {
		found[i] = candidate(snap, faces[p.faceKey], p.loop, kind)
	}
	slices.SortStableFunc(found, func(a, b Candidate) int { return cmp.Compare(b.DiameterM, a.DiameterM) })
	return found, err
}

func candidate(snap Snapshot, f Face, loop int, kind study.DomainKind) Candidate {
	c := Candidate{Opening: study.Opening{FaceKey: f.Key, Loop: loop}}
	if c.Lid, c.Fault = LidForOpening(snap, c.Opening, kind); c.Fault != nil {
		return c
	}
	witness, err := witnessOfLid(f, loop, c.Lid)
	if err != nil {
		c.Fault = err
		return c
	}
	c.Opening.Witness, c.DiameterM = &witness, HydraulicDiameter(c.Lid)
	if areaVector(c.Lid).length() < directedPart*Area(c.Lid) {
		c.Fault = fmt.Errorf("face %q looks to all sides, expected a face at an end of the fluid", f.Key)
	}
	return c
}

// areaVector is the sum of the area of each triangle in the direction of its normal.
func areaVector(f Face) Point {
	var sum Point
	for _, t := range f.corners() {
		sum = sum.plus(triangleNormal(t).times(0.5))
	}
	return sum
}

// LidAxis gives the center of the area of a lid, and the direction of length 1 out of the
// fluid.
//
//	center, outward := domain.LidAxis(lid)
func LidAxis(lid Face) (center, outward Point) {
	return Region{Triangles: lid.corners()}.centerAndNormal()
}
