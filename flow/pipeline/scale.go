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
	inflow, wall := 0.0, 0.0
	lowest, highest := math.Inf(1), math.Inf(-1)
	for _, c := range s.Conditions {
		si, err := c.SI()
		if err != nil {
			return 0, err
		}
		switch c.Kind {
		case study.ConditionFlowRateInlet:
			inflow += math.Abs(si)
		case study.ConditionVelocityInlet:
			inflow += math.Abs(si) * sizes.AreaM2[c.Patch]
		case study.ConditionMovingWall:
			wall = max(wall, math.Abs(si))
		case study.ConditionTotalPressureInlet, study.ConditionPressureOutlet:
			lowest, highest = min(lowest, si), max(highest, si)
		}
	}
	driven := math.Sqrt(2 * casegen.KinematicPressure(max(0, highest-lowest), s.Fluid.DensityKgM3))
	return max(inflow/smallest(sizes.AreaM2), wall, driven), nil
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
