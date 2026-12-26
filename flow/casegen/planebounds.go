// SPDX-License-Identifier: GPL-3.0-or-later

package casegen

import (
	"fmt"
	"math"

	"oblikovati.org/flow/flow/domain"
)

// checkPlaneBounds refuses a non-zero plane limit that is negative, below one surface
// cell, NaN, or infinite.
func checkPlaneBounds(p PlaneSample, mesh SampledMesh) error {
	if p.SizeM == 0 {
		return nil
	}
	if !(p.SizeM >= mesh.SurfaceCellM) || math.IsInf(p.SizeM, 0) {
		return fmt.Errorf("plane %q has a limit of %g m, expected 0 or one surface cell (%.3g m) or more",
			p.Name, p.SizeM, mesh.SurfaceCellM)
	}
	return nil
}

// planeBox is the axis-aligned cube around p.Origin with side length p.SizeM.
func planeBox(p PlaneSample) (low, high domain.Point) {
	half := p.SizeM / 2
	for axis := range low {
		low[axis] = p.Origin[axis] - half
		high[axis] = p.Origin[axis] + half
	}
	return withoutNegativeZero(low), withoutNegativeZero(high)
}

// planeTouchesOpening reports whether p can reach an opening with these corners. An
// unlimited plane reaches every opening; a limited plane reaches an opening when its
// cube expanded by one surface cell on each side overlaps the opening's box.
func planeTouchesOpening(p PlaneSample, corners []domain.Point, cell float64) bool {
	if p.SizeM == 0 {
		return true
	}
	half := p.SizeM/2 + cell
	var cubeLow, cubeHigh domain.Point
	for axis := range cubeLow {
		cubeLow[axis] = p.Origin[axis] - half
		cubeHigh[axis] = p.Origin[axis] + half
	}
	openLow, openHigh := cornersBox(corners)
	return boxesTouch(cubeLow, cubeHigh, openLow, openHigh)
}

func cornersBox(corners []domain.Point) (low, high domain.Point) {
	low, high = corners[0], corners[0]
	for _, corner := range corners[1:] {
		for axis := range low {
			low[axis] = min(low[axis], corner[axis])
			high[axis] = max(high[axis], corner[axis])
		}
	}
	return low, high
}

func boxesTouch(aLow, aHigh, bLow, bHigh domain.Point) bool {
	for axis := range aLow {
		if aHigh[axis] < bLow[axis] || bHigh[axis] < aLow[axis] {
			return false
		}
	}
	return true
}
