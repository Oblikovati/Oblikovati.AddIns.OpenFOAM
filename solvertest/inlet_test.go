// SPDX-License-Identifier: GPL-3.0-or-later

//go:build solvers

package solvertest

import (
	"fmt"
	"math"
	"testing"

	"oblikovati.org/flow/flow/pipeline"
)

// shahSpeed is the mean velocity in m/s of a laminar flow that a total pressure drives
// through a round pipe with a uniform inlet and its outlet at 0. The pressure becomes
// speed and the loss of a developing flow by R. K. Shah, "A Correlation for Laminar
// Hydrodynamic Entry Length Solutions for Circular and Noncircular Ducts", J. Fluids
// Eng. 100 (1978). dp is the kinematic pressure in m2/s2.
// The paper was not read. A second source gives 2.12e-4 for the last constant.
func shahSpeed(dp, lengthM, diameterM, viscosity float64) float64 {
	low, high := 0.0, math.Sqrt(2*dp)
	for range 100 { // the pressure increases with the speed
		speed := (low + high) / 2
		reynolds := speed * diameterM / viscosity
		x := lengthM / diameterM / reynolds
		root := 3.44 / math.Sqrt(x)
		frictionTimesRe := root + (1.25/(4*x)+16-root)/(1+0.00021/(x*x))
		needed := speed * speed / 2 * (1 + 4*frictionTimesRe*x)
		if needed > dp {
			high = speed
		} else {
			low = speed
		}
	}
	return (low + high) / 2
}

func TestTotalPressurePipes(t *testing.T) {
	const area = math.Pi / 4 * 0.010 * 0.010
	for i, pa := range []float64{0.1, 1, 20} {
		run := pressureCase(fmt.Sprintf("total-pressure-%d", i), 0.100, pa).run(t)
		run.mustBe(t, pipeline.Complete)
		fluid := run.study.Fluid
		want := shahSpeed(pa/fluid.DensityKgM3, 0.100, 0.010, fluid.KinematicViscosityM2S)
		speed := run.value(t, "volumeFlow.L0002") / area
		t.Logf("%g Pa: Reynolds number %.0f, %d iterations, mass balance %.2g %%", pa,
			speed*0.010/fluid.KinematicViscosityM2S, lastIteration(t, run.folder).iteration, run.value(t, "massBalance"))
		checkNear(t, fmt.Sprintf("%g Pa: mean velocity in m/s", pa), speed, want, accuracy)
	}
}
