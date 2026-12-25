// SPDX-License-Identifier: GPL-3.0-or-later

package flowtest_test

import (
	"testing"

	"oblikovati.org/flow/flow/flowtest"
)

func TestSteppedAndAngleFacetsAreClosedAndPointOutward(t *testing.T) {
	area := func(diameterM float64) float64 { return polygonArea(diameterM, 32) }
	checkSolid(t, flowtest.SteppedSnapshot(32), []string{"end-0", "outer", "end-1", "chamber", "step", "port"},
		0.1*area(0.030)-0.06*area(0.010)-0.04*area(0.020))
	checkSolid(t, flowtest.AngleSnapshot(), []string{"outside", "inside", "bore", "top", "base", "right", "bottom", "front", "back"},
		(0.040*0.040-0.030*0.030)*0.030-0.010*0.010*0.010)
}
