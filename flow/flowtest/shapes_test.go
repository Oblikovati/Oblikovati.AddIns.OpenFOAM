// SPDX-License-Identifier: GPL-3.0-or-later

package flowtest_test

import (
	"fmt"
	"math"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/study"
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

func TestTeeIsClosed(t *testing.T) {
	snap := flowtest.TeeSnapshot(0.010, 0.014, 0.100, 0.030, 64)
	var solid domain.Face
	for _, f := range snap.Faces {
		solid = joined(solid, f)
	}
	if loops, err := domain.BoundaryLoops(solid); err != nil || len(loops) != 0 {
		t.Fatalf("got %d loops, %v; want a closed solid", len(loops), err)
	}
	if vol := signedVolume(solid); !(vol > 0) {
		t.Fatalf("got volume %g, want a positive volume", vol)
	}
	s := flowtest.PipeStudy(snap)
	branch := s.AddOpening("end-2", 1)
	s.Conditions = append(s.Conditions, study.Condition{
		ID: "branch", Kind: study.ConditionPressureOutlet, Patch: branch,
		Value: study.Quantity{Value: 0, Unit: "Pa"},
	})
	in, err := casegen.NewInput(s, snap, 1)
	if err != nil {
		t.Fatalf("tee input refused: %v", err)
	}
	if len(in.Surface.Regions) != len(snap.Faces)+3 {
		t.Errorf("got %d regions, want %d (faces plus 3 openings)", len(in.Surface.Regions), len(snap.Faces)+3)
	}
}
