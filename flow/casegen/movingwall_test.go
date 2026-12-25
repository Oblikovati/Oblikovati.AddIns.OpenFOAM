// SPDX-License-Identifier: GPL-3.0-or-later

package casegen_test

import (
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/study"
)

// inputWithBelt is the input of the usual pipe with a moving wall.
func inputWithBelt(patch study.PatchID, direction [3]float64) (casegen.Input, error) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
	s := flowtest.PipeStudy(snap)
	s.Conditions = append(s.Conditions, study.Condition{ID: "belt", Kind: study.ConditionMovingWall, Patch: patch,
		Value: study.Quantity{Value: 1, Unit: "mm/s"}, Direction: direction})
	return casegen.NewInput(s, snap, 1)
}

// Such a wall pushed fluid through itself, and the run was Complete (OpenFOAM v2512).
func TestAWallThatMovesThroughItselfIsRefused(t *testing.T) {
	for _, c := range []struct {
		patch     study.PatchID
		direction [3]float64
		want      string
	}{
		{"F0001", [3]float64{0, 1, 0}, `condition "belt" moves F0001 (CAD face "bore") in the direction [0 1 0], and a part of the face is 87.2 degrees`},
		{"F0001", [3]float64{1, 1, 0}, "44.9 degrees"},
		{"F0003", [3]float64{1e300, 0, 0}, "90.0 degrees"},
	} {
		_, err := inputWithBelt(c.patch, c.direction)
		if err == nil || !strings.Contains(err.Error(), "condition.notTangent (belt)") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s along %v: got the error %v, want condition.notTangent with %q", c.patch, c.direction, err, c.want)
		}
	}
}

func TestAWallThatMovesOnItselfIsAccepted(t *testing.T) {
	for patch, direction := range map[study.PatchID][3]float64{"F0001": {-1e-300, 0, 0}, "F0003": {0, 3, 4}} {
		if _, err := inputWithBelt(patch, direction); err != nil {
			t.Errorf("%s along %v: got the error %v", patch, direction, err)
		}
	}
}

// The facets of a bore with 4 sides were so wide that each angle was "approximate".
func TestAWallWithFewFacetsMovesOnlyAlongItsAxis(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 4)
	s := flowtest.PipeStudy(snap)
	s.Conditions = append(s.Conditions, study.Condition{ID: "belt", Kind: study.ConditionMovingWall, Patch: "F0001",
		Value: study.Quantity{Value: 1, Unit: "mm/s"}, Direction: [3]float64{1, 1, 0}})
	if _, err := casegen.NewInput(s, snap, 1); err == nil || !strings.Contains(err.Error(), "condition.notTangent (belt)") || !strings.Contains(err.Error(), "use finer facets") {
		t.Errorf("got the error %v, want condition.notTangent with the remedy", err)
	}
	s.Conditions[2].Direction = [3]float64{1, 0, 0}
	if _, err := casegen.NewInput(s, snap, 1); err != nil {
		t.Errorf("got the error %v along the axis", err)
	}
}

// The axis of the CAD face decides also where the facets are too coarse, and finer facets
// are then no remedy.
func TestAWallWithAnAxisNeedsNoFineFacets(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 4)
	snap.Faces[0].Axis = &domain.Axis{Direction: domain.Point{1, 0, 0}}
	s := flowtest.PipeStudy(snap)
	s.Conditions = append(s.Conditions, study.Condition{ID: "belt", Kind: study.ConditionMovingWall, Patch: "F0001",
		Value: study.Quantity{Value: 1, Unit: "mm/s"}, Direction: [3]float64{1, 1, 0}})
	_, err := casegen.NewInput(s, snap, 1)
	if err == nil || !strings.Contains(err.Error(), "condition.notTangent (belt)") || !strings.Contains(err.Error(), "45.0 degrees") || strings.Contains(err.Error(), "finer facets") {
		t.Errorf("got the error %v, want condition.notTangent with 45 degrees and no word about facets", err)
	}
	s.Conditions[2].Direction = [3]float64{-1, 0, 0}
	if _, err := casegen.NewInput(s, snap, 1); err != nil {
		t.Errorf("got the error %v along the axis", err)
	}
}

// With a speed of 0 it is a wall without slip, and nothing goes through it.
func TestAMovingWallThatStandsCanHaveEachDirection(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
	s := flowtest.PipeStudy(snap)
	s.Conditions = append(s.Conditions, study.Condition{ID: "belt", Kind: study.ConditionMovingWall, Patch: "F0001",
		Value: study.Quantity{Unit: "mm/s"}, Direction: [3]float64{0, 1, 0}})
	if _, err := casegen.NewInput(s, snap, 1); err != nil {
		t.Errorf("got the error %v, want none for a speed of 0", err)
	}
}

// The check of the direction needs a direction, and the study already says what is wrong.
func TestAWallWithoutADirectionHasOneFinding(t *testing.T) {
	_, err := inputWithBelt("F0001", [3]float64{})
	if err == nil || !strings.Contains(err.Error(), "1 findings") || !strings.Contains(err.Error(), "condition.direction") {
		t.Errorf("got the error %v, want only condition.direction", err)
	}
}
