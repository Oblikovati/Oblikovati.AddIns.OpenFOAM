// SPDX-License-Identifier: GPL-3.0-or-later

package study_test

import (
	"math"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/study"
)

func TestMassFlowUnits(t *testing.T) {
	cases := []struct {
		q    study.Quantity
		want float64
	}{
		{study.Quantity{Value: 1.5, Unit: "kg/s"}, 1.5},
		{study.Quantity{Value: 250, Unit: "g/s"}, 0.25},
		{study.Quantity{Value: 3600, Unit: "kg/h"}, 1},
	}
	for _, c := range cases {
		got, err := c.q.In(study.MassFlow)
		if err != nil || math.Abs(got-c.want) > 1e-12*math.Abs(c.want) {
			t.Errorf("%v: got %v, %v; want %v", c.q, got, err, c.want)
		}
	}
	wantUnits := []string{"kg/s", "g/s", "kg/h"}
	for _, kind := range []study.ConditionKind{study.ConditionMassFlowInlet, study.ConditionMassFlowOutlet} {
		if got := study.Units(kind); !slices.Equal(got, wantUnits) {
			t.Errorf("%s: got units %q, want %q", kind, got, wantUnits)
		}
	}
	if _, err := (study.Quantity{Value: 1, Unit: "l/min"}).In(study.MassFlow); err == nil || !strings.Contains(err.Error(), "kg/s") {
		t.Errorf("got %v, want error naming kg/s", err)
	}
}

func TestFlowImbalanceIsRefused(t *testing.T) {
	imbalanced := []string{"flow.imbalance openings", "pressure.noReference openings"}
	cases := []struct {
		name            string
		inKind, outKind study.ConditionKind
		inVal, outVal   study.Quantity
		witnessAreaM2   float64
		want            []string
	}{
		{
			"unbalanced volume flow",
			study.ConditionFlowRateInlet, study.ConditionFlowRateOutlet,
			study.Quantity{Value: 1, Unit: "l/min"}, study.Quantity{Value: 1.02, Unit: "l/min"},
			0, imbalanced,
		},
		{
			"unbalanced mass and volume flow",
			study.ConditionMassFlowInlet, study.ConditionFlowRateOutlet,
			study.Quantity{Value: 0.5, Unit: "kg/s"}, study.Quantity{Value: 0.001, Unit: "m3/s"},
			0, imbalanced,
		},
		{
			"balanced mass and volume flow has only noReference",
			study.ConditionMassFlowInlet, study.ConditionFlowRateOutlet,
			study.Quantity{Value: 0.9982, Unit: "kg/s"}, study.Quantity{Value: 0.001, Unit: "m3/s"},
			0, []string{"pressure.noReference openings"},
		},
		{
			"pressure opening prevents imbalance",
			study.ConditionTotalPressureInlet, study.ConditionMassFlowOutlet,
			study.Quantity{Value: 1, Unit: "Pa"}, study.Quantity{Value: 0.001, Unit: "kg/s"},
			0, nil,
		},
		{
			"velocity inlet with witness area is checked",
			study.ConditionVelocityInlet, study.ConditionFlowRateOutlet,
			study.Quantity{Value: 0.1, Unit: "m/s"}, study.Quantity{Value: 2e-5, Unit: "m3/s"},
			1e-4, imbalanced,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := pipeStudy()
			s.Conditions[0] = study.Condition{ID: "inlet", Kind: c.inKind, Patch: "L0001", Value: c.inVal}
			s.Conditions[1] = study.Condition{ID: "outlet", Kind: c.outKind, Patch: "L0002", Value: c.outVal}
			if c.witnessAreaM2 > 0 {
				s.SetWitness("L0001", study.LoopWitness{AreaM2: c.witnessAreaM2, Holes: 1})
			}
			if got := summaries(study.Check(s)); !slices.Equal(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestOutflowRateZeroIsRefused(t *testing.T) {
	cases := []struct {
		name  string
		kind  study.ConditionKind
		value study.Quantity
		want  string
	}{
		{"mass flow inlet zero", study.ConditionMassFlowInlet, study.Quantity{Value: 0, Unit: "kg/s"}, "condition.notPositive inlet"},
		{"mass flow inlet negative", study.ConditionMassFlowInlet, study.Quantity{Value: -1, Unit: "g/s"}, "condition.notPositive inlet"},
		{"flow rate outlet zero", study.ConditionFlowRateOutlet, study.Quantity{Value: 0, Unit: "l/min"}, "condition.notPositive outlet"},
		{"flow rate outlet negative", study.ConditionFlowRateOutlet, study.Quantity{Value: -0.5, Unit: "l/min"}, "condition.notPositive outlet"},
		{"mass flow outlet zero", study.ConditionMassFlowOutlet, study.Quantity{Value: 0, Unit: "kg/s"}, "condition.notPositive outlet"},
		{"mass flow outlet negative", study.ConditionMassFlowOutlet, study.Quantity{Value: -0.2, Unit: "kg/h"}, "condition.notPositive outlet"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := pipeStudy()
			if c.kind == study.ConditionMassFlowInlet {
				s.Conditions[0].Kind, s.Conditions[0].Value = c.kind, c.value
			} else {
				s.Conditions[0] = study.Condition{ID: "inlet", Kind: study.ConditionTotalPressureInlet, Patch: "L0001", Value: study.Quantity{Unit: "Pa"}}
				s.Conditions[1].Kind, s.Conditions[1].Value = c.kind, c.value
			}
			if got := summaries(study.Check(s)); !slices.Equal(got, []string{c.want}) {
				t.Errorf("got %v, want [%s]", got, c.want)
			}
		})
	}
}

func TestMassFlowReynoldsNumber(t *testing.T) {
	const diameter = 0.010
	const area = math.Pi * diameter * diameter / 4
	const rho = 998.2
	laminarMass, turbulentMass := 0.1*area*rho, 0.3*area*rho
	diameters := map[study.PatchID]float64{"L0001": diameter, "L0002": diameter}
	areas := map[study.PatchID]float64{"L0001": area, "L0002": area}

	s := pipeStudy()
	s.Conditions[0] = study.Condition{ID: "inlet", Kind: study.ConditionMassFlowInlet, Patch: "L0001", Value: study.Quantity{Value: laminarMass, Unit: "kg/s"}}
	checkOpeningRe(t, s, "L0001", diameter, area, 1000)
	if got := summaries(study.CheckRegime(s, diameters, areas)); len(got) != 0 {
		t.Errorf("laminar massFlowInlet: got %v, want none", got)
	}

	s.Conditions[0].Value = study.Quantity{Value: turbulentMass, Unit: "kg/s"}
	if got := summaries(study.CheckRegime(s, diameters, areas)); !slices.Equal(got, []string{"regime.turbulent inlet"}) {
		t.Errorf("turbulent massFlowInlet: got %v, want [regime.turbulent inlet]", got)
	}

	s.Conditions[0] = study.Condition{ID: "inlet", Kind: study.ConditionTotalPressureInlet, Patch: "L0001", Value: study.Quantity{Unit: "Pa"}}
	s.Conditions[1] = study.Condition{ID: "outlet", Kind: study.ConditionFlowRateOutlet, Patch: "L0002", Value: study.Quantity{Value: 0.3 * area, Unit: "m3/s"}}
	if got := summaries(study.CheckRegime(s, diameters, areas)); !slices.Equal(got, []string{"regime.turbulent outlet"}) {
		t.Errorf("turbulent flowRateOutlet: got %v, want [regime.turbulent outlet]", got)
	}

	s.Conditions[1] = study.Condition{ID: "outlet", Kind: study.ConditionMassFlowOutlet, Patch: "L0002", Value: study.Quantity{Value: turbulentMass, Unit: "kg/s"}}
	checkOpeningRe(t, s, "L0002", diameter, area, 3000)
	if got := summaries(study.CheckRegime(s, diameters, areas)); !slices.Equal(got, []string{"regime.turbulent outlet"}) {
		t.Errorf("turbulent massFlowOutlet: got %v, want [regime.turbulent outlet]", got)
	}
	s.Fluid.DensityKgM3 = 0
	if reZero, okZero := s.OpeningReynolds("L0002", diameter, area); okZero || reZero != 0 {
		t.Errorf("zero density massFlowOutlet: got %v %v, want 0 false", reZero, okZero)
	}
	if got := summaries(study.CheckRegime(s, diameters, map[study.PatchID]float64{"L0002": 0})); !slices.Equal(got, []string{"regime.noGeometry L0002"}) {
		t.Errorf("zero area massFlowOutlet: got %v, want [regime.noGeometry L0002]", got)
	}
}

func checkOpeningRe(t *testing.T, s study.Study, patch study.PatchID, diameter, area, want float64) {
	t.Helper()
	got, ok := s.OpeningReynolds(patch, diameter, area)
	if !ok || math.Abs(got-want) > 1e-6 {
		t.Fatalf("%s: got Re=%v ok=%v, want %v true", patch, got, ok, want)
	}
}

func TestConditionKindPredicates(t *testing.T) {
	cases := []struct {
		kind                             study.ConditionKind
		inlet, outlet, flow, press, wall bool
	}{
		{study.ConditionFlowRateInlet, true, false, true, false, false},
		{study.ConditionMassFlowInlet, true, false, true, false, false},
		{study.ConditionVelocityInlet, true, false, true, false, false},
		{study.ConditionTotalPressureInlet, true, false, true, true, false},
		{study.ConditionPressureOutlet, false, true, true, true, false},
		{study.ConditionFlowRateOutlet, false, true, true, false, false},
		{study.ConditionMassFlowOutlet, false, true, true, false, false},
		{study.ConditionSlipWall, false, false, false, false, true},
		{study.ConditionMovingWall, false, false, false, false, true},
		{study.ConditionRotatingWall, false, false, false, false, true},
	}
	for _, c := range cases {
		got := [5]bool{c.kind.IsInlet(), c.kind.IsOutlet(), c.kind.IsFlow(), c.kind.IsPressure(), c.kind.IsWall()}
		want := [5]bool{c.inlet, c.outlet, c.flow, c.press, c.wall}
		if got != want {
			t.Errorf("%s: got %v, want %v", c.kind, got, want)
		}
	}
}

func TestAngularVelocityUnits(t *testing.T) {
	cases := []struct {
		q    study.Quantity
		want float64
	}{
		{study.Quantity{Value: 2.5, Unit: "rad/s"}, 2.5},
		{study.Quantity{Value: 60, Unit: "rpm"}, 2 * math.Pi},
		{study.Quantity{Value: 180, Unit: "deg/s"}, math.Pi},
		{study.Quantity{Value: -30, Unit: "rpm"}, -math.Pi},
	}
	for _, c := range cases {
		got, err := c.q.In(study.AngularVelocity)
		if err != nil || math.Abs(got-c.want) > 1e-12*max(1, math.Abs(c.want)) {
			t.Errorf("%v: got %v, %v; want %v", c.q, got, err, c.want)
		}
	}
	wantUnits := []string{"rad/s", "rpm", "deg/s"}
	if got := study.Units(study.ConditionRotatingWall); !slices.Equal(got, wantUnits) {
		t.Errorf("rotatingWall units: got %q, want %q", got, wantUnits)
	}
	if _, err := (study.Quantity{Value: 1, Unit: "m/s"}).In(study.AngularVelocity); err == nil || !strings.Contains(err.Error(), "rad/s") {
		t.Errorf("got %v, want error naming rad/s", err)
	}
}

func TestRotatingWallNeedsAxis(t *testing.T) {
	cases := []struct {
		name   string
		origin [3]float64
		dir    [3]float64
		want   []string
	}{
		{"valid axis", [3]float64{0, 0.01, 0}, [3]float64{1, 0, 0}, nil},
		{"zero direction", [3]float64{}, [3]float64{}, []string{"condition.direction spin"}},
		{"nan direction", [3]float64{}, [3]float64{math.NaN(), 0, 0}, []string{"condition.direction spin"}},
		{"inf origin", [3]float64{math.Inf(1), 0, 0}, [3]float64{1, 0, 0}, []string{"condition.direction spin"}},
		{"nan origin", [3]float64{0, math.NaN(), 0}, [3]float64{0, 1, 0}, []string{"condition.direction spin"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := pipeStudy()
			patch := s.BindFace("bore")
			s.Conditions = append(s.Conditions, study.Condition{
				ID: "spin", Kind: study.ConditionRotatingWall, Patch: patch,
				Value: study.Quantity{Value: 10, Unit: "rpm"}, Origin: c.origin, Direction: c.dir,
			})
			if got := summaries(study.Check(s)); !slices.Equal(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}
