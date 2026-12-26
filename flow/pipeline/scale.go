// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"math"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/study"
)

// studyScale is the PressureScale of a study before its run. It uses the largest
// speed that the conditions can give in the smallest opening.
//
// With a total pressure inlet the flow is not known. The speed is then
// sqrt(2 x dp) for the kinematic pressure difference dp: all of dp becomes speed and
// nothing is lost in friction, thus the real speed is lower. This is safe for the
// check of divergence: the scale is at least 2 x dp, and no pressure of a correct flow
// is far outside the pressures of the conditions. The limit is thus never too low.
func studyScale(s study.Study, sizes casegen.OpeningSizes, surface domain.Surface) (float64, error) {
	speed, err := largestSpeed(s, sizes)
	if err != nil {
		return 0, err
	}
	diameter := smallest(sizes.DiameterM)
	if speed == 0 { // nothing moves the fluid: Reynolds number 1 keeps the scale above 0
		speed = s.Fluid.KinematicViscosityM2S / diameter
	}
	reynolds := study.Reynolds(speed, diameter, s.Fluid.KinematicViscosityM2S)
	return PressureScale(speed, reynolds, diagonal(surface), diameter), nil
}

func largestSpeed(s study.Study, sizes casegen.OpeningSizes) (float64, error) {
	inflow, outflow, wall := 0.0, 0.0, 0.0
	lowest, highest := math.Inf(1), math.Inf(-1)
	for _, c := range s.Conditions {
		si, err := c.SI()
		if err != nil {
			return 0, err
		}
		inflow, outflow, wall = addConditionFlow(c, si, s.Fluid.DensityKgM3, sizes.AreaM2[c.Patch], inflow, outflow, wall)
		if c.Kind.IsPressure() {
			lowest, highest = min(lowest, si), max(highest, si)
		}
	}
	driven := math.Sqrt(2 * casegen.KinematicPressure(max(0, highest-lowest), s.Fluid.DensityKgM3))
	return max(max(inflow, outflow)/smallest(sizes.AreaM2), wall, driven), nil
}

func addConditionFlow(c study.Condition, si, densityKgM3, areaM2, inflow, outflow, wall float64) (float64, float64, float64) {
	switch c.Kind {
	case study.ConditionFlowRateInlet:
		return inflow + math.Abs(si), outflow, wall
	case study.ConditionMassFlowInlet:
		return inflow + math.Abs(si)/densityKgM3, outflow, wall
	case study.ConditionVelocityInlet:
		return inflow + math.Abs(si)*areaM2, outflow, wall
	case study.ConditionFlowRateOutlet:
		return inflow, outflow + math.Abs(si), wall
	case study.ConditionMassFlowOutlet:
		return inflow, outflow + math.Abs(si)/densityKgM3, wall
	case study.ConditionMovingWall:
		return inflow, outflow, max(wall, math.Abs(si))
	}
	return inflow, outflow, wall
}

func smallest(sizes map[study.PatchID]float64) float64 {
	least := math.Inf(1)
	for _, size := range sizes {
		least = min(least, size)
	}
	return least
}

func diagonal(surface domain.Surface) float64 {
	square := 0.0
	for axis := range surface.Min {
		side := surface.Max[axis] - surface.Min[axis]
		square += side * side
	}
	return math.Sqrt(square)
}
