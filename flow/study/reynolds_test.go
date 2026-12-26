// SPDX-License-Identifier: GPL-3.0-or-later

package study_test

import (
	"math"
	"testing"

	"oblikovati.org/flow/flow/study"
)

func TestReynolds(t *testing.T) {
	if got := study.Reynolds(0.002, 0.010, 1e-6); math.Abs(got-20) > 1e-9 {
		t.Fatalf("got %v, want 20", got)
	}
}

var openingCases = []struct {
	name           string
	kind           study.ConditionKind
	value          study.Quantity
	patch          study.PatchID
	diameter, area float64
	want           float64
	ok             bool
}{
	{"velocity", study.ConditionVelocityInlet, study.Quantity{Value: -0.1, Unit: "m/s"}, "L0001", 0.01, 0, 1000, true},
	{"flow rate", study.ConditionFlowRateInlet, study.Quantity{Value: 1e-5, Unit: "m3/s"}, "L0001", 0.01, 1e-4, 1000, true},
	{"flow without area", study.ConditionFlowRateInlet, study.Quantity{Value: 1e-5, Unit: "m3/s"}, "L0001", 0.01, 0, 0, false},
	{"no diameter", study.ConditionVelocityInlet, study.Quantity{Value: 0.1, Unit: "m/s"}, "L0001", 0, 1e-4, 0, false},
	{"diameter not a number", study.ConditionVelocityInlet, study.Quantity{Value: 0.1, Unit: "m/s"}, "L0001", math.NaN(), 1e-4, 0, false},
	{"wrong unit", study.ConditionVelocityInlet, study.Quantity{Value: 0.1, Unit: "Pa"}, "L0001", 0.01, 1e-4, 0, false},
	{"pressure gives no speed", study.ConditionTotalPressureInlet, study.Quantity{Value: 5, Unit: "bar"}, "L0001", 0.01, 1e-4, 0, false},
	{"patch without condition", study.ConditionVelocityInlet, study.Quantity{Value: 0.1, Unit: "m/s"}, "L0009", 0.01, 1e-4, 0, false},
}

func TestOpeningReynolds(t *testing.T) {
	for _, c := range openingCases {
		s := pipeStudy()
		s.Fluid.KinematicViscosityM2S = 1e-6
		s.Conditions[0].Kind, s.Conditions[0].Value = c.kind, c.value
		got, ok := s.OpeningReynolds(c.patch, c.diameter, c.area)
		if ok != c.ok || math.Abs(got-c.want) > 1e-6 {
			t.Errorf("%s: got %v %v, want %v %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestOpeningReynoldsNeedsAViscosity(t *testing.T) {
	s := pipeStudy()
	s.Fluid = study.Fluid{}
	if got, ok := s.OpeningReynolds("L0001", 0.01, 1e-4); ok || got != 0 {
		t.Fatalf("got %v %v, want 0 false", got, ok)
	}
}
