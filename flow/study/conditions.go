// SPDX-License-Identifier: GPL-3.0-or-later

package study

import (
	"fmt"
	"math"
	"slices"
)

// flowBalanceLimit is the largest permitted difference between total inflow and
// total outflow when no opening fixes the pressure.
const flowBalanceLimit = 0.005

// IsInlet tells if fluid enters through a patch with this condition kind.
//
//	if c.Kind.IsInlet() { /* arrow points into the fluid */ }
func (k ConditionKind) IsInlet() bool {
	switch k {
	case ConditionFlowRateInlet, ConditionMassFlowInlet, ConditionVelocityInlet, ConditionTotalPressureInlet:
		return true
	}
	return false
}

// IsOutlet tells if fluid leaves through a patch with this condition kind.
//
//	if c.Kind.IsOutlet() { /* arrow points out of the fluid */ }
func (k ConditionKind) IsOutlet() bool {
	switch k {
	case ConditionPressureOutlet, ConditionFlowRateOutlet, ConditionMassFlowOutlet:
		return true
	}
	return false
}

// IsFlow tells if fluid can pass through a patch with this condition kind.
//
//	if c.Kind.IsFlow() { /* patch must be an opening */ }
func (k ConditionKind) IsFlow() bool { return k.IsInlet() || k.IsOutlet() }

// IsPressure tells if a condition kind fixes static or total pressure.
//
//	if c.Kind.IsPressure() { /* gives a pressure reference */ }
func (k ConditionKind) IsPressure() bool {
	return k == ConditionTotalPressureInlet || k == ConditionPressureOutlet
}

// IsWall tells if a condition kind applies to a solid wall face.
//
//	if c.Kind.IsWall() { /* patch must be a face */ }
func (k ConditionKind) IsWall() bool {
	return k == ConditionSlipWall || k == ConditionMovingWall || k == ConditionRotatingWall
}

// givesSpeed tells if the value of the condition fixes the mean speed in an opening.
func givesSpeed(kind ConditionKind) bool {
	return kind.IsFlow() && !kind.IsPressure()
}

// needsArea tells if the condition needs the opening area to find the mean speed.
func needsArea(kind ConditionKind) bool {
	return givesSpeed(kind) && kind != ConditionVelocityInlet
}

// openingSpeed returns the mean speed in m/s of a velocity, volume-flow, or mass-flow condition.
func openingSpeed(c Condition, areaM2, densityKgM3 float64) (float64, bool) {
	switch c.Kind {
	case ConditionVelocityInlet:
		speed, err := c.Value.In(Velocity)
		return math.Abs(speed), err == nil
	case ConditionFlowRateInlet, ConditionFlowRateOutlet:
		flow, err := c.Value.In(VolumeFlow)
		return math.Abs(flow) / areaM2, err == nil && isPositive(areaM2)
	case ConditionMassFlowInlet, ConditionMassFlowOutlet:
		massFlow, err := c.Value.In(MassFlow)
		return math.Abs(massFlow) / (densityKgM3 * areaM2), err == nil && isPositive(densityKgM3) && isPositive(areaM2)
	}
	return 0, false
}

// openingVolumeFlowM3S gives the positive volume flow in m³/s of a fixed-flow or witnessed
// velocity condition. It is false when the flow cannot be found from the study alone.
func openingVolumeFlowM3S(o Opening, c Condition, densityKgM3 float64) (float64, bool) {
	si, err := c.SI()
	if err != nil || !isPositive(si) {
		return 0, false
	}
	switch c.Kind {
	case ConditionFlowRateInlet, ConditionFlowRateOutlet:
		return si, true
	case ConditionMassFlowInlet, ConditionMassFlowOutlet:
		return si / densityKgM3, isPositive(densityKgM3)
	case ConditionVelocityInlet:
		return si * witnessAreaM2(o), o.Witness != nil && isPositive(o.Witness.AreaM2)
	}
	return 0, false
}

func witnessAreaM2(o Opening) float64 {
	if o.Witness == nil {
		return 0
	}
	return o.Witness.AreaM2
}

// checkFlowBalance refuses a study whose openings all fix flow rates (with no pressure
// opening) when total inflow and total outflow differ by more than 0.5 %.
func checkFlowBalance(s Study) []Finding {
	if !allOpeningsFixedFlow(s) {
		return nil
	}
	inflow, outflow, ok := fixedFlowTotals(s)
	scale := max(inflow, outflow)
	if !ok || scale == 0 || math.Abs(inflow-outflow) <= flowBalanceLimit*scale {
		return nil
	}
	diff := 100 * math.Abs(inflow-outflow) / scale
	message := fmt.Sprintf("openings have %.4g m3/s entering and %.4g m3/s leaving (difference %.2g %%): expected a flow balance within 0.5 %% or a pressure opening",
		inflow, outflow, diff)
	return []Finding{{CodeFlowImbalance, "openings", message}}
}

func allOpeningsFixedFlow(s Study) bool {
	if len(s.Openings) < 2 {
		return false
	}
	for _, o := range s.Openings {
		c, found := s.ConditionOn(o.Patch)
		if !found || !c.Kind.IsFlow() || c.Kind.IsPressure() {
			return false
		}
	}
	return !slices.ContainsFunc(s.Conditions, func(c Condition) bool { return s.hasOpening(c.Patch) && c.Kind.IsPressure() })
}

func fixedFlowTotals(s Study) (inflow, outflow float64, ok bool) {
	for _, o := range s.Openings {
		c, _ := s.ConditionOn(o.Patch)
		flow, known := openingVolumeFlowM3S(o, c, s.Fluid.DensityKgM3)
		if !known {
			return 0, 0, false
		}
		if c.Kind.IsInlet() {
			inflow += flow
		} else {
			outflow += flow
		}
	}
	return inflow, outflow, true
}
