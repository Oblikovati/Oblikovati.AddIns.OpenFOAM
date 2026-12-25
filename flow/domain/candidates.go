// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import (
	"cmp"
	"fmt"
	"slices"

	"oblikovati.org/flow/flow/study"
)

const (
	// flatPart is the length of the area vector of a flat face, as a part of its area. The
	// facets of a flat face all look to one direction, so only rounding errors make it less.
	flatPart = 1 - 1e-6
	// directedPart is the smallest such part of a face that still looks to one side. A closed
	// ring of facets, for example the side of a cylinder, has 0.
	directedPart = 0.1
)

// Candidate is a place where a user can open the flow domain. The opening has no patch ID
// yet.
type Candidate struct {
	Opening   study.Opening
	Lid       Face // empty with a Fault about the rim
	DiameterM float64
	Fault     error // why it cannot be an opening, or nil
}

// OpeningsAt gives the openings that a click on a face can mean, the largest first. For the
// fluid inside a part, these are the holes of the face. For a body that is the fluid, it is
// the face itself.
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
		return []Candidate{candidate(face, 0)}, nil
	}
	places, err := holesAt(snap, face)
	found := make([]Candidate, len(places))
	for i, p := range places {
		found[i] = candidate(faces[p.faceKey], p.loop)
	}
	slices.SortStableFunc(found, func(a, b Candidate) int { return cmp.Compare(b.DiameterM, a.DiameterM) })
	return found, err
}

// holesAt gives the holes of a flat face, or those at the rims of a curved one. Fluid flows
// along a curved wall, so a lid that continues the wall looks into the fluid. The neighbour
// behind the rim has the same hole with a lid that looks out of it.
func holesAt(snap Snapshot, face Face) ([]loopSource, error) {
	loops, err := BoundaryLoops(face)
	if err != nil {
		return nil, err
	}
	curved := !isFlat(face)
	var places []loopSource
	for i, loop := range loops {
		place := loopSource{face.Key, i}
		if curved {
			place = behindRim(snap, place, sortedRim(face, loop))
		}
		if place.loop != 0 { // loop 0 is the outline of a face and no hole in it
			places = append(places, place)
		}
	}
	return places, nil
}

// behindRim gives the loop of the neighbour that has all points of a rim. Neighbours have equal
// points on their common edge, so this compares the same points and not places. The loop itself
// stays when more than one neighbour is behind it.
func behindRim(snap Snapshot, own loopSource, rim []Point) loopSource {
	for _, f := range snap.Faces {
		if f.Key == own.faceKey {
			continue
		}
		loops, err := BoundaryLoops(f)
		if err != nil {
			continue // a fault of a different face
		}
		if i := slices.IndexFunc(loops, func(loop []int) bool { return slices.Equal(sortedRim(f, loop), rim) }); i >= 0 {
			return loopSource{f.Key, i}
		}
	}
	return own
}

func sortedRim(f Face, loop []int) []Point {
	points := loopPoints(f, loop)
	slices.SortFunc(points, comparePoints)
	return points
}

func candidate(f Face, loop int) Candidate {
	c := Candidate{Opening: study.Opening{FaceKey: f.Key, Loop: loop}}
	witness, err := Witness(f, loop)
	if err != nil {
		c.Fault = err
		return c
	}
	c.Opening.Witness = &witness
	c.Lid, c.Fault = LidForLoop(f, loop)
	c.DiameterM = HydraulicDiameter(c.Lid)
	if c.Fault == nil && areaVector(c.Lid).length() < directedPart*Area(c.Lid) {
		c.Fault = fmt.Errorf("face %q looks to all sides, expected a face at an end of the fluid", f.Key)
	}
	return c
}

func isFlat(f Face) bool { return areaVector(f).length() > flatPart*Area(f) }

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
