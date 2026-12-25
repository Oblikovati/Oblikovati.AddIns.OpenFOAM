// SPDX-License-Identifier: GPL-3.0-or-later

//go:build solvers

package solvertest

import (
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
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
