// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"math"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/study"
)

func pipeScale(t *testing.T, change func(*study.Study)) float64 {
	t.Helper()
	in := flowtest.PipeInput()
	change(&in.Study)
	made, err := casegen.Generate(in)
	if err != nil {
		t.Fatal(err)
	}
	scale, err := studyScale(in.Study, made.Openings, in.Surface)
	if err != nil {
		t.Fatal(err)
	}
	return scale
}

func setCondition(index int, kind study.ConditionKind, value float64, unit string) func(*study.Study) {
	return func(s *study.Study) {
		s.Conditions[index].Kind, s.Conditions[index].Value = kind, study.Quantity{Value: value, Unit: unit}
	}
}

func TestStudyScale(t *testing.T) {
	cases := []struct {
		name   string
		change func(*study.Study)
		want   float64
	}{
		{"flow rate of 2 mm/s", func(*study.Study) {}, 1.35e-4}, // 4e-6 x (1 + 3.2 x 10.2)
		{"mass flow inlet of 2 mm/s", setCondition(0, study.ConditionMassFlowInlet, 0.002*math.Pi*25e-6*998.2, "kg/s"), 1.35e-4},
		{"velocity of 2 mm/s", setCondition(0, study.ConditionVelocityInlet, 2, "mm/s"), 1.35e-4},
		{"total pressure with volume outflow of 2 mm/s", func(s *study.Study) {
			setCondition(0, study.ConditionTotalPressureInlet, 0, "Pa")(s)
			setCondition(1, study.ConditionFlowRateOutlet, 0.002*math.Pi*25e-6, "m3/s")(s)
		}, 1.35e-4},
		{"total pressure with mass outflow of 2 mm/s", func(s *study.Study) {
			setCondition(0, study.ConditionTotalPressureInlet, 0, "Pa")(s)
			setCondition(1, study.ConditionMassFlowOutlet, 0.002*math.Pi*25e-6*998.2, "kg/s")(s)
		}, 1.35e-4},
		{"total pressure of 1 Pa", setCondition(0, study.ConditionTotalPressureInlet, 1, "Pa"), 4.93e-3}, // 2 dp = 2.004e-3, Re 447
		{"outlet at 2 bar", setCondition(1, study.ConditionPressureOutlet, 2, "bar"), 1.35e-4},
		{"no driving force", setCondition(0, study.ConditionTotalPressureInlet, 0, "Pa"), 6.5e-6}, // Re 1
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := pipeScale(t, c.change); math.Abs(got-c.want) > 0.02*c.want {
				t.Fatalf("got %g, want %g", got, c.want)
			}
		})
	}
}

// Two outlets at different pressures move the fluid too, also without a pressure inlet.
func TestStudyScaleUsesTheDifferenceBetweenOutlets(t *testing.T) {
	in := flowtest.PipeInput()
	in.Study.Conditions[0].Kind, in.Study.Conditions[0].Value = study.ConditionPressureOutlet, study.Quantity{Value: 1, Unit: "Pa"}
	made, err := casegen.Generate(in)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := studyScale(in.Study, made.Openings, in.Surface); err != nil || got < 2.0/998.2 {
		t.Fatalf("got %g and the error %v, want 2 x dp or more", got, err)
	}
}

func TestStudyScaleRefusesAWrongUnit(t *testing.T) {
	in := flowtest.PipeInput()
	in.Study.Conditions[0].Value.Unit = "bar"
	if _, err := studyScale(in.Study, casegen.OpeningSizes{}, in.Surface); err == nil {
		t.Fatal("got no error for a flow in bar")
	}
}

func TestAMovingWallDrivesTheScale(t *testing.T) {
	belt := study.Condition{ID: "belt", Kind: study.ConditionMovingWall, Patch: "F0001", Value: study.Quantity{Value: 1, Unit: "m/s"}, Direction: [3]float64{1, 0, 0}}
	got := pipeScale(t, func(s *study.Study) { s.Conditions = append(s.Conditions, belt) })
	if got < 1 { // the square of the speed
		t.Fatalf("got %g, want 1 or more", got)
	}
}
