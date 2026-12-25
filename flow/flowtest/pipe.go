// SPDX-License-Identifier: GPL-3.0-or-later

// Package flowtest makes geometry and studies for the tests of the other packages.
package flowtest

import (
	"fmt"
	"math"
	"slices"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/study"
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

// PipeStudy is a complete study of water in the bore of a PipeSnapshot, or of a
// different snapshot of this package with the faces "end-0" and "end-1". All
// faces have a patch ID in the order of the snapshot. The condition "inlet" is on
// the lid of end-0 and "outlet" on the lid of end-1. In a bore of 10 mm the mean
// velocity is 2 mm/s, and thus the Reynolds number is 20.
//
//	s := flowtest.PipeStudy(snap)
func PipeStudy(snap domain.Snapshot) study.Study {
	s := study.New("S1", "Pipe")
	s.Fluid = study.Fluid{Name: "water", DensityKgM3: 998.2, KinematicViscosityM2S: 1e-6}
	for _, f := range snap.Faces {
		s.BindFace(f.Key)
	}
	inlet, outlet := s.AddOpening("end-0", 1), s.AddOpening("end-1", 1)
	s.Conditions = []study.Condition{
		{ID: "inlet", Kind: study.ConditionFlowRateInlet, Patch: inlet, Value: study.Quantity{Value: 0.00942477796, Unit: "l/min"}},
		{ID: "outlet", Kind: study.ConditionPressureOutlet, Patch: outlet, Value: study.Quantity{Value: 0, Unit: "Pa"}},
	}
	return s
}

// PipeInput is the complete input of the case generator for a pipe with a bore of
// 10 mm, an outer diameter of 14 mm, and a length of 100 mm, for 4 ranks. Each call
// gives a new input, so a test can change it.
//
//	got, err := casegen.Generate(flowtest.PipeInput())
func PipeInput() casegen.Input {
	snap := PipeSnapshot(0.010, 0.014, 0.100, 64)
	in, err := casegen.NewInput(PipeStudy(snap), snap, 4)
	if err != nil {
		panic(fmt.Sprintf("the pipe of the tests is refused: %v, expected a valid input", err))
	}
	return in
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

// strip joins rings, or equal parts of rings, one after the other. Its normal points
// away from the axis when each ring is farther along the pipe than the ring before it.
func strip(key string, rings ...[]domain.Point) domain.Face {
	face := domain.Face{Key: key, Vertices: slices.Concat(rings...)}
	corners := len(rings[0])
	for first := 0; first < corners*(len(rings)-1); first += corners {
		for i := first; i < first+corners-1; i++ {
			j := i + corners
			face.Triangles = append(face.Triangles, [3]int{i, i + 1, j + 1}, [3]int{i, j + 1, j})
		}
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
