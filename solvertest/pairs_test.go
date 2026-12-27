// SPDX-License-Identifier: GPL-3.0-or-later

//go:build solvers

package solvertest

import (
	"math"
	"testing"

	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

// shahTotalPressurePa gives the inlet total pressure in Pa that drives a laminar flow
// at speedMS through a pipe of diameterM and lengthM with the outlet at 0 Pa.
func shahTotalPressurePa(speedMS, lengthM, diameterM float64, fluid study.Fluid) float64 {
	reynolds := speedMS * diameterM / fluid.KinematicViscosityM2S
	x := lengthM / diameterM / reynolds
	root := 3.44 / math.Sqrt(x)
	frictionTimesRe := root + (1.25/(4*x)+16-root)/(1+0.00021/(x*x))
	dpKinematic := speedMS * speedMS / 2 * (1 + 4*frictionTimesRe*x)
	return dpKinematic * fluid.DensityKgM3
}

// TestAllInletOutletPairs proves every supported inlet x outlet combination on the
// laminar pipe (D = 10 mm, L = 100 mm, water, mean speed 2 mm/s) ends Complete with
// section pressure drop and centerline speed within 5 % of analytic (F05.5).
func TestAllInletOutletPairs(t *testing.T) {
	const (
		volumeLMin = 0.00942477796
		massGS     = 0.002 * math.Pi * 0.010 * 0.010 / 4 * 998.2 * 1000
	)
	base := pipeCase("pair-base", defaultCells, usualFacets, 1)
	totalPa := shahTotalPressurePa(meanSpeedMS, 0.100, 0.010, base.study.Fluid)
	pairs := []struct {
		name            string
		inKind, outKind study.ConditionKind
		inVal, outVal   study.Quantity
	}{
		{"velocity-pressure", study.ConditionVelocityInlet, study.ConditionPressureOutlet,
			study.Quantity{Value: 2, Unit: "mm/s"}, study.Quantity{Value: 0, Unit: "Pa"}},
		{"flowRate-pressure", study.ConditionFlowRateInlet, study.ConditionPressureOutlet,
			study.Quantity{Value: volumeLMin, Unit: "l/min"}, study.Quantity{Value: 0, Unit: "Pa"}},
		{"massFlow-pressure", study.ConditionMassFlowInlet, study.ConditionPressureOutlet,
			study.Quantity{Value: massGS, Unit: "g/s"}, study.Quantity{Value: 0, Unit: "Pa"}},
		{"totalPressure-pressure", study.ConditionTotalPressureInlet, study.ConditionPressureOutlet,
			study.Quantity{Value: totalPa, Unit: "Pa"}, study.Quantity{Value: 0, Unit: "Pa"}},
		{"totalPressure-flowRate", study.ConditionTotalPressureInlet, study.ConditionFlowRateOutlet,
			study.Quantity{Value: 100, Unit: "Pa"}, study.Quantity{Value: volumeLMin, Unit: "l/min"}},
		{"totalPressure-massFlow", study.ConditionTotalPressureInlet, study.ConditionMassFlowOutlet,
			study.Quantity{Value: 100, Unit: "Pa"}, study.Quantity{Value: massGS, Unit: "g/s"}},
	}
	for _, p := range pairs {
		t.Run(p.name, func(t *testing.T) {
			c := pipeCase("pair-"+p.name, defaultCells, usualFacets, 1)
			c.study.Conditions[0].Kind, c.study.Conditions[0].Value = p.inKind, p.inVal
			c.study.Conditions[1].Kind, c.study.Conditions[1].Value = p.outKind, p.outVal
			run := c.run(t)
			run.mustBe(t, pipeline.Complete)
			checkPipeValues(t, run, wantDropPa, wantCenterMS)
		})
	}
}
