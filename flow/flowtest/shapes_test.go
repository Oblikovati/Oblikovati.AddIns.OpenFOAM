// SPDX-License-Identifier: GPL-3.0-or-later

package flowtest_test

import (
	"fmt"
	"math"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/flowtest"
)

func TestDividedPipeFacetsAreClosedAndPointOutward(t *testing.T) {
	var keys []string
	for j := range 4 {
		for i := range 5 {
			keys = append(keys, fmt.Sprintf("bore-%03d-%03d", j, i))
		}
	}
	want := 0.1 * (polygonArea(0.014, 30) - polygonArea(0.010, 30))
	checkSolid(t, flowtest.DividedPipeSnapshot(0.010, 0.014, 0.100, 5, 4), append(keys, "outer", "end-0", "end-1"), want)
}

// Each of the 24 parts of the bend is straight, so its volume is that of the rule
// of Pappus for a chord in place of an arc.
func TestElbowFacetsAreClosedAndPointOutward(t *testing.T) {
	keys := []string{"end-0", "end-1", "bore-in", "outer-in", "bore-bend", "outer-bend", "bore-out", "outer-out"}
	centerLine := 2*0.040 + 0.015*24*math.Sin(math.Pi/2/24)
	want := centerLine * (polygonArea(0.014, 64) - polygonArea(0.010, 64))
	checkSolid(t, flowtest.ElbowSnapshot(0.010, 0.014, 0.015, 0.040, 64), keys, want)
}

func TestPipeStudyFitsTheOtherShapes(t *testing.T) {
	divided, elbow := flowtest.DividedPipeSnapshot(0.010, 0.014, 0.100, 10, 20), flowtest.ElbowSnapshot(0.010, 0.014, 0.015, 0.040, 64)
	if _, err := casegen.NewInput(flowtest.PipeStudy(divided), divided, 1); err != nil {
		t.Errorf("divided pipe: %v", err)
	}
	if _, err := casegen.NewInput(flowtest.PipeStudy(elbow), elbow, 1); err != nil {
		t.Errorf("elbow: %v", err)
	}
}
