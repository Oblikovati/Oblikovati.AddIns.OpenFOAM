// SPDX-License-Identifier: GPL-3.0-or-later

package flowtest_test

import (
	"math"
	"testing"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
)

// 120 degrees around the diagonal puts x on y, y on z, and z on x. The first part stays as it is.
func TestTiltedTurnsEachCornerOfACopy(t *testing.T) {
	snap := flowtest.AngleSnapshot()
	turned := flowtest.Tilted(snap, domain.Point{2, 2, 2}, 120)
	for i, f := range flowtest.AngleSnapshot().Faces {
		for j, v := range f.Vertices {
			got := turned.Faces[i].Vertices[j]
			if math.Abs(got[0]-v[2])+math.Abs(got[1]-v[0])+math.Abs(got[2]-v[1]) > 1e-15 {
				t.Fatalf("got the corner %v for %v, want its numbers in the order z, x, y", got, v)
			}
			if snap.Faces[i].Vertices[j] != v {
				t.Fatalf("got the corner %v in the first part, want %v as before", snap.Faces[i].Vertices[j], v)
			}
		}
	}
}

func TestSteppedAndAngleFacetsAreClosedAndPointOutward(t *testing.T) {
	area := func(diameterM float64) float64 { return polygonArea(diameterM, 32) }
	checkSolid(t, flowtest.SteppedSnapshot(32), []string{"end-0", "outer", "end-1", "chamber", "step", "port"},
		0.1*area(0.030)-0.06*area(0.010)-0.04*area(0.020))
	checkSolid(t, flowtest.AngleSnapshot(), []string{"outside", "inside", "bore", "top", "base", "right", "bottom", "front", "back"},
		(0.040*0.040-0.030*0.030)*0.030-0.010*0.010*0.010)
}
