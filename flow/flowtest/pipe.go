// SPDX-License-Identifier: GPL-3.0-or-later

// Package flowtest makes geometry for the tests of the other packages.
package flowtest

import (
	"math"

	"oblikovati.org/flow/flow/domain"
)

// PipeSnapshot is a solid pipe along x from 0 to lengthM, with the faces "bore",
// "outer", "end-0" (x = 0), and "end-1" (x = lengthM). The circles are regular
// polygons with segments corners, at least 3.
//
//	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
func PipeSnapshot(innerDiameterM, outerDiameterM, lengthM float64, segments int) domain.Snapshot {
	inner := func(x float64) []domain.Point { return ring(innerDiameterM, x, segments) }
	outer := func(x float64) []domain.Point { return ring(outerDiameterM, x, segments) }
	return domain.Snapshot{BodyKey: "pipe", Faces: []domain.Face{
		strip("bore", inner(lengthM), inner(0)),
		strip("outer", outer(0), outer(lengthM)),
		strip("end-0", inner(0), outer(0)),
		strip("end-1", outer(lengthM), inner(lengthM)),
	}}
}

// FluidCylinder is a solid cylinder along x from 0 to lengthM, with the faces
// "side", "end-0" (x = 0), and "end-1" (x = lengthM).
//
//	snap := flowtest.FluidCylinder(0.010, 0.100, 64)
func FluidCylinder(diameterM, lengthM float64, segments int) domain.Snapshot {
	first, last := ring(diameterM, 0, segments), ring(diameterM, lengthM, segments)
	return domain.Snapshot{BodyKey: "cylinder", Faces: []domain.Face{
		strip("side", first, last),
		disk("end-0", domain.Point{0, 0, 0}, first, true),
		disk("end-1", domain.Point{lengthM, 0, 0}, last, false),
	}}
}

// ring is a circle around the x axis, counterclockwise seen from +x. The last
// point repeats the first, as the host does along the seam of a cylinder.
func ring(diameterM, x float64, segments int) []domain.Point {
	points := make([]domain.Point, segments+1)
	for i := range points {
		angle := 2 * math.Pi * float64(i%segments) / float64(segments)
		points[i] = domain.Point{x, picometres(diameterM / 2 * math.Cos(angle)), picometres(diameterM / 2 * math.Sin(angle))}
	}
	return points
}

// picometres removes the last digits, which are not equal on all processors.
// Files that the tests compare byte by byte contain these coordinates.
func picometres(v float64) float64 { return math.Round(v*1e12) / 1e12 }

// strip joins two rings. Its normal points away from the axis when the second
// ring is at a larger x.
func strip(key string, a, b []domain.Point) domain.Face {
	face := domain.Face{Key: key, Vertices: append(append([]domain.Point{}, a...), b...)}
	for i := range len(a) - 1 {
		j := len(a) + i
		face.Triangles = append(face.Triangles, [3]int{i, i + 1, j + 1}, [3]int{i, j + 1, j})
	}
	return face
}

// disk fills a ring. Its normal is +x, or -x when flipped is true.
func disk(key string, center domain.Point, rim []domain.Point, flipped bool) domain.Face {
	face := domain.Face{Key: key, Vertices: append([]domain.Point{center}, rim...)}
	for i := 1; i < len(rim); i++ {
		corners := [3]int{0, i, i + 1}
		if flipped {
			corners = [3]int{0, i + 1, i}
		}
		face.Triangles = append(face.Triangles, corners)
	}
	return face
}
