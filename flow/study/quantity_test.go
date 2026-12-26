// SPDX-License-Identifier: GPL-3.0-or-later

package study_test

import (
	"math"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/study"
)

func TestQuantityConvertsUserUnits(t *testing.T) {
	cases := []struct {
		q    study.Quantity
		dim  study.Dimension
		want float64
	}{
		{study.Quantity{Value: 6, Unit: "l/min"}, study.VolumeFlow, 1e-4},
		{study.Quantity{Value: 3.6, Unit: "m3/h"}, study.VolumeFlow, 1e-3},
		{study.Quantity{Value: 2, Unit: "bar"}, study.Pressure, 2e5},
		{study.Quantity{Value: 1, Unit: "psi"}, study.Pressure, 6894.757293168},
		{study.Quantity{Value: 3, Unit: "kPa"}, study.Pressure, 3000},
		{study.Quantity{Value: 36, Unit: "km/h"}, study.Velocity, 10},
		{study.Quantity{Value: -2, Unit: "m/s"}, study.Velocity, -2},
		{study.Quantity{Value: 25.4, Unit: "mm"}, study.Length, 0.0254},
		{study.Quantity{Value: 1, Unit: "in"}, study.Length, 0.0254},
	}
	for _, c := range cases {
		got, err := c.q.In(c.dim)
		if err != nil || math.Abs(got-c.want) > 1e-12*math.Abs(c.want) {
			t.Errorf("%v: got %v, %v; want %v", c.q, got, err, c.want)
		}
	}
}

// The list of a control offers these units, so the value of each one must be correct.
func TestEachUnitOfAKindGivesAValue(t *testing.T) {
	for kind, first := range map[study.ConditionKind]string{
		study.ConditionFlowRateInlet: "l/min", study.ConditionVelocityInlet: "m/s", study.ConditionMovingWall: "m/s",
		study.ConditionTotalPressureInlet: "Pa", study.ConditionPressureOutlet: "Pa",
	} {
		units := study.Units(kind)
		if len(units) < 3 || units[0] != first {
			t.Errorf("%s: got the units %q, want %s first", kind, units, first)
		}
		for _, unit := range units {
			if _, err := (study.Condition{Kind: kind, Value: study.Quantity{Value: 1, Unit: unit}}).SI(); err != nil {
				t.Errorf("%s: %v", kind, err)
			}
		}
	}
	if units := study.Units(study.ConditionSlipWall); units != nil {
		t.Errorf("got the units %q of a slip wall, want none", units)
	}
}

func TestQuantityNamesTheWrongValueAndTheExpectedForm(t *testing.T) {
	cases := []struct {
		q     study.Quantity
		dim   study.Dimension
		parts []string
	}{
		{study.Quantity{Value: 1, Unit: "bar"}, study.Velocity, []string{`"bar"`, "velocity", "m/s"}},
		{study.Quantity{Value: 1}, study.Pressure, []string{`""`, "pressure", "Pa"}},
		{study.Quantity{Value: math.NaN(), Unit: "Pa"}, study.Pressure, []string{"NaN", "finite"}},
		{study.Quantity{Value: math.Inf(1), Unit: "m"}, study.Length, []string{"+Inf", "finite"}},
		{study.Quantity{Value: 1, Unit: "m"}, study.Dimension(99), []string{"99", "dimension"}},
	}
	for _, c := range cases {
		_, err := c.q.In(c.dim)
		for _, part := range c.parts {
			if err == nil || !strings.Contains(err.Error(), part) {
				t.Errorf("%v: got %v, want an error with %q", c.q, err, part)
			}
		}
	}
}

func TestPascalsOfAUnit(t *testing.T) {
	for unit, want := range map[string]float64{"Pa": 1, "kPa": 1e3, "bar": 1e5, "psi": 6894.757293168} {
		if got, err := study.PascalsOf(unit); err != nil || got != want {
			t.Errorf("%s: got %g and the error %v, want %g", unit, got, err, want)
		}
	}
	if _, err := study.PascalsOf("m/s"); err == nil || !strings.Contains(err.Error(), "m/s") {
		t.Errorf("got %v, want an error that names m/s", err)
	}
}

func TestPressureUnitIsThatOfTheFirstPressure(t *testing.T) {
	var s study.Study
	if got := s.PressureUnit(); got != "Pa" {
		t.Errorf("got the unit %q for a study without a condition, want Pa", got)
	}
	s.Conditions = []study.Condition{
		{Kind: study.ConditionFlowRateInlet, Value: study.Quantity{Value: 1, Unit: "l/min"}}, {Kind: study.ConditionSlipWall},
		{Kind: study.ConditionPressureOutlet, Value: study.Quantity{Value: 2, Unit: "bar"}},
		{Kind: study.ConditionTotalPressureInlet, Value: study.Quantity{Value: 2, Unit: "psi"}},
	}
	if got := s.PressureUnit(); got != "bar" {
		t.Errorf("got the unit %q, want bar", got)
	}
}
