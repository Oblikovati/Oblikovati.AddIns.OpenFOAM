// SPDX-License-Identifier: GPL-3.0-or-later

package flowtest

import (
	"fmt"
	"math"
	"slices"

	"oblikovati.org/flow/flow/domain"
)

const (
	// facetsPerPart is the number of facets around the bore for each part of a
	// DividedPipeSnapshot.
	facetsPerPart = 6
	// bendParts is the number of rings along the bend of an ElbowSnapshot.
	bendParts = 24
)

// DividedPipeSnapshot is a PipeSnapshot whose bore has many faces: around parts
// around the axis and along parts along it. The faces "bore-<ring>-<part>" come
// first, then "outer", "end-0", and "end-1". It shows if small CAD faces keep their
// identity in the mesh.
//
//	snap := flowtest.DividedPipeSnapshot(0.010, 0.014, 0.100, 10, 20) // 200 faces in the bore
func DividedPipeSnapshot(innerDiameterM, outerDiameterM, lengthM float64, around, along int) domain.Snapshot {
	segments := around * facetsPerPart
	pipe := PipeSnapshot(innerDiameterM, outerDiameterM, lengthM, segments)
	var bore []domain.Face
	for j := range along {
		low := ring(innerDiameterM, lengthM*float64(j)/float64(along), segments)
		high := ring(innerDiameterM, lengthM*float64(j+1)/float64(along), segments)
		for i := range around {
			from, to := i*facetsPerPart, (i+1)*facetsPerPart+1
			bore = append(bore, strip(fmt.Sprintf("bore-%03d-%03d", j, i), high[from:to], low[from:to]))
		}
	}
	return domain.Snapshot{BodyKey: "divided-pipe", Faces: append(bore, pipe.Faces[1:]...)}
}

// ElbowSnapshot is a solid pipe with a bend of 90 degrees between two straight legs.
// The fluid enters at the origin along x and leaves along y. The faces are "bore-in",
// "bore-bend", "bore-out", the same three with "outer", "end-0", and "end-1", which
// have the meaning of a PipeSnapshot. The bend has 24 straight parts.
//
//	snap := flowtest.ElbowSnapshot(0.010, 0.014, 0.015, 0.040, 64)
func ElbowSnapshot(innerDiameterM, outerDiameterM, bendRadiusM, legM float64, segments int) domain.Snapshot {
	inner := elbowRings(innerDiameterM, bendRadiusM, legM, segments)
	outer := elbowRings(outerDiameterM, bendRadiusM, legM, segments)
	last := len(inner) - 1
	faces := []domain.Face{
		strip("end-0", inner[0], outer[0]),
		strip("end-1", outer[last], inner[last]),
	}
	for _, piece := range []struct {
		name     string
		from, to int
	}{{"in", 0, 1}, {"bend", 1, last - 1}, {"out", last - 1, last}} {
		bore := slices.Clone(inner[piece.from : piece.to+1])
		slices.Reverse(bore) // the normal of the solid points into the bore
		faces = append(faces, strip("bore-"+piece.name, bore...), strip("outer-"+piece.name, outer[piece.from:piece.to+1]...))
	}
	return domain.Snapshot{BodyKey: "elbow", Faces: faces}
}

// elbowRings are the rings from the inlet to the outlet: one at each end, and
// bendParts + 1 along the bend.
func elbowRings(diameterM, bendRadiusM, legM float64, segments int) [][]domain.Point {
	flat := ring(diameterM, 0, segments)
	rings := [][]domain.Point{flat}
	for i := range bendParts + 1 {
		angle := math.Pi / 2 * float64(i) / bendParts
		center := domain.Point{legM + bendRadiusM*math.Sin(angle), bendRadiusM * (1 - math.Cos(angle)), 0}
		rings = append(rings, turnedRing(flat, center, angle))
	}
	return append(rings, turnedRing(flat, domain.Point{legM + bendRadiusM, bendRadiusM + legM, 0}, math.Pi/2))
}

// turnedRing turns a ring at x = 0 around the z axis and moves it to its center.
func turnedRing(flat []domain.Point, center domain.Point, angle float64) []domain.Point {
	turned := make([]domain.Point, len(flat))
	for i, p := range flat {
		turned[i] = domain.Point{
			picometres(center[0] - p[1]*math.Sin(angle)),
			picometres(center[1] + p[1]*math.Cos(angle)),
			p[2],
		}
	}
	return turned
}
