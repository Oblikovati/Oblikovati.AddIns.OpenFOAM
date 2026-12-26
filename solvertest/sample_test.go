// SPDX-License-Identifier: GPL-3.0-or-later

//go:build solvers

package solvertest

import (
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/vtp"
)

// The analytic values at the wall of the usual pipe. The outlet is at 0 Pa and 50 mm from the
// middle: 998.2 kg/m3 * 6.4e-4 m/s2 * 0.050 m.
const (
	wantMiddlePa = 0.0319424
	wantBoreM2   = 3.14159e-3
)

func TestSectionAndStreamlinesOfThePipe(t *testing.T) {
	run := usualPipe(t, defaultCells)
	shapes := run.sample(t, casegen.SampleRequest{
		Planes:      []casegen.PlaneSample{{Name: "mid", Origin: domain.Point{0.050, 0, 0}, Normal: domain.Point{1, 0, 0}}},
		Streamlines: []casegen.StreamlineSample{{Name: "lines", FromPatch: run.study.Openings[0].Patch, Count: 40}},
	})
	checkNear(t, "area of the section in m2", shapes["mid"].Area(), wantAreaM2, 0.02)
	checkNear(t, "largest velocity in m/s", largestSpeed(t, shapes["mid"]), wantCenterMS, 0.05)
	// Each of the 40 points gives a second line upstream, which is very short.
	long := 0
	for _, length := range shapes["lines"].LineLengths() {
		if length > 0.090 {
			long++
		}
	}
	t.Logf("%d of %d lines are longer than 90 mm", long, len(shapes["lines"].Lines))
	if long < 1 {
		t.Errorf("no line is longer than 90 mm, want one or more of 40")
	}
}

// The request names no patch, so it asks for all walls. The area shows that the outer face of
// the part, which is not in the fluid, is not in the result.
func TestWallPressureOfThePipe(t *testing.T) {
	run := usualPipe(t, defaultCells)
	walls := run.sample(t, casegen.SampleRequest{Patches: []casegen.PatchSample{{Name: "walls"}}})["walls"]
	checkNear(t, "area of the bore in m2", walls.Area(), wantBoreM2, 0.02)
	reference, err := casegen.ReferencePressurePa(run.study)
	if err != nil {
		t.Fatal(err)
	}
	middle := areaMean(t, between(walls, 0.045, 0.055), "p")
	checkNear(t, "pressure on the wall at 50 mm in Pa", casegen.StudyPressurePa(middle, run.study.Fluid.DensityKgM3, reference), wantMiddlePa, accuracy)
}

// between has only the triangles whose center has an x between two values in metres.
func between(shape vtp.PolyData, from, to float64) vtp.PolyData {
	all := shape.Triangles
	shape.Triangles = nil
	for _, t := range all {
		x := (shape.Points[t[0]][0] + shape.Points[t[1]][0] + shape.Points[t[2]][0]) / 3
		if from <= x && x <= to {
			shape.Triangles = append(shape.Triangles, t)
		}
	}
	return shape
}
