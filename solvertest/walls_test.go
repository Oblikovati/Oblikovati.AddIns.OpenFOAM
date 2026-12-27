// SPDX-License-Identifier: GPL-3.0-or-later

//go:build solvers

package solvertest

import (
	"math"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/vtp"
)

// TestRotatingPipeWall rotates the pipe bore at 1.0 rad/s around +X while water flows
// through it at Re = 20. In laminar Poiseuille flow the axial and azimuthal equations
// decouple: the axial pressure gradient matches the stationary pipe and the developed
// interior fluid rotates as a rigid body at u_theta / r = +1.0 rad/s.
func TestRotatingPipeWall(t *testing.T) {
	c := pipeCase("rotating-pipe", defaultCells, usualFacets, 1)
	c.study.Conditions = append(c.study.Conditions, study.Condition{
		ID:        "W1",
		Kind:      study.ConditionRotatingWall,
		Patch:     c.study.Faces[0].Patch,
		Value:     study.Quantity{Value: 1.0, Unit: "rad/s"},
		Origin:    [3]float64{0, 0, 0},
		Direction: [3]float64{1, 0, 0},
	})
	run := c.run(t)
	run.mustBe(t, pipeline.Complete)

	got := run.pipeValues(t, 0.100)
	checkNear(t, "axial section pressure drop in Pa", got.dropPa, wantDropPa, accuracy)

	shapes := run.sample(t, casegen.SampleRequest{
		Planes: []casegen.PlaneSample{{
			Name:   "swirl",
			Origin: domain.Point{0.08, 0, 0},
			Normal: domain.Point{1, 0, 0},
		}},
	})
	omega, count := meanAzimuthalRate(t, shapes["swirl"], 0.001, 0.0045)
	if count == 0 {
		t.Fatal("sampled plane at x = 0.08 m has no points in 1 mm < r < 4.5 mm")
	}
	t.Logf("x = 0.08 m: %d interior points in 1 mm < r < 4.5 mm", count)
	checkNear(t, "interior azimuthal rotation rate mean(u_theta/r) in rad/s", omega, 1.0, accuracy)
}

func meanAzimuthalRate(t *testing.T, plane vtp.PolyData, minR, maxR float64) (mean float64, count int) {
	t.Helper()
	vel, err := plane.Field("U")
	if err != nil {
		t.Fatal(err)
	}
	if vel.Components != 3 || vel.OnCells {
		t.Fatalf("got U field components=%d onCells=%v, want 3-component point field", vel.Components, vel.OnCells)
	}
	sum := 0.0
	for i, p := range plane.Points {
		r := math.Hypot(p[1], p[2])
		if r <= minR || r >= maxR {
			continue
		}
		uy, uz := vel.Values[3*i+1], vel.Values[3*i+2]
		sum += (p[1]*uz - p[2]*uy) / (r * r)
		count++
	}
	if count == 0 {
		return 0, 0
	}
	return sum / float64(count), count
}
