// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"fmt"
	"math"
	"slices"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/foamlog"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/study"
)

// ReportedValue is one number of a study. Definition tells how it was calculated,
// and Outcome tells how far it can be trusted.
type ReportedValue struct {
	Name, Unit, Definition string
	Value                  float64
	Outcome                Outcome
}

// StageReport is the outcome of one stage. Reason is empty only for Complete. It
// starts with a code for a fault that has one: "leak" or "regime.turbulent".
// SourceID is the condition, the patch, or the field of the study that repairs the
// fault, as in casegen.SourceMap, and Fatal is the message of OpenFOAM.
type StageReport struct {
	Stage            string
	Outcome          Outcome
	Reason, SourceID string
	Fatal            *foamlog.Fatal
}

// Report is the result of a run. Its outcome is that of the last stage. DryPatches
// are the faces that are not in the fluid, and Warnings are facts that do not change
// the outcome. Fingerprint is empty for a run that got no snapshot.
type Report struct {
	StudyDigest, Fingerprint, RuntimeLabel string
	Version                                foamrun.Version
	Stages                                 []StageReport
	Values                                 []ReportedValue
	Mesh                                   foamlog.MeshReport
	DryPatches                             []study.PatchID
	Warnings                               []string
	Outcome                                Outcome
}

// reportedValues gives the values of the last iteration. A number that is not
// finite is not a value, and JSON cannot have it.
func reportedValues(s study.Study, referencePa float64, ev SolveEvidence, outcome Outcome) []ReportedValue {
	var values []ReportedValue
	for _, o := range s.Openings {
		values = append(values, openingValues(s, o.Patch, referencePa, ev)...)
	}
	values = append(values, pressureDrop(s, ev)...)
	values = append(values, massBalance(s, ev)...)
	if len(values) > 0 { // without results there is nothing to add it to
		values = append(values, referencePressure(referencePa))
	}
	values = slices.DeleteFunc(values, func(v ReportedValue) bool { return !isFinite(v.Value) })
	for i := range values {
		values[i].Outcome = outcome
	}
	return values
}

func openingValues(s study.Study, patch study.PatchID, referencePa float64, ev SolveEvidence) []ReportedValue {
	var values []ReportedValue
	id := string(patch)
	name := fmt.Sprintf("%s (condition %q)", id, conditionOn(s, patch).ID)
	if rows := ev.Pressures[id]; hasValue(rows) {
		values = append(values, ReportedValue{Name: "meanPressure." + id, Unit: "Pa", Value: referencePa + casegen.PressurePa(lastValue(rows), s.Fluid.DensityKgM3),
			Definition: "area mean of the static pressure on the opening " + name})
	}
	if rows := ev.Flows[id]; hasValue(rows) {
		values = append(values, ReportedValue{Name: "volumeFlow." + id, Unit: "m3/s", Value: lastValue(rows),
			Definition: "volume flow through the opening " + name + ", above 0 for fluid that leaves"})
	}
	return values
}

// referencePressure is a value of its own, because the fields and the surfaces of a
// run have relative pressures.
func referencePressure(pa float64) ReportedValue {
	return ReportedValue{Name: "referencePressure", Unit: "Pa", Value: pa,
		Definition: "pressure that is 0 in the case: add it to each pressure of the result files, after the multiplication with the density"}
}

func pressureDrop(s study.Study, ev SolveEvidence) []ReportedValue {
	inlet, outlet, single := singlePath(s)
	if !single || !hasValue(ev.Pressures[inlet]) || !hasValue(ev.Pressures[outlet]) {
		return nil
	}
	drop := lastValue(ev.Pressures[inlet]) - lastValue(ev.Pressures[outlet])
	return []ReportedValue{{Name: "pressureDrop", Unit: "Pa", Value: casegen.PressurePa(drop, s.Fluid.DensityKgM3),
		Definition: fmt.Sprintf("area mean of the static pressure on the inlet %s minus that on the outlet %s", inlet, outlet)}}
}

// massBalance is absent when a flow is not known. Without an inflow it is not finite,
// and thus also no value.
func massBalance(s study.Study, ev SolveEvidence) []ReportedValue {
	for _, o := range s.Openings {
		if !hasValue(ev.Flows[string(o.Patch)]) {
			return nil
		}
	}
	inflow, net := flowTotals(ev.Flows)
	return []ReportedValue{{Name: "massBalance", Unit: "%", Value: 100 * math.Abs(net) / inflow,
		Definition: "difference between the volume flows into and out of all openings, as a percentage of the inflow"}}
}

func hasValue(rows []foamlog.Row) bool {
	return len(rows) > 0 && len(rows[len(rows)-1].Values) > 0
}

// conditionOn gives an empty condition for a patch without one.
func conditionOn(s study.Study, patch study.PatchID) study.Condition {
	i := slices.IndexFunc(s.Conditions, func(c study.Condition) bool { return c.Patch == patch })
	if i < 0 {
		return study.Condition{}
	}
	return s.Conditions[i]
}

// singlePath finds the inlet and the outlet of a study that has one of each.
func singlePath(s study.Study) (inlet, outlet string, single bool) {
	inlets, outlets := 0, 0
	for _, o := range s.Openings {
		if conditionOn(s, o.Patch).Kind == study.ConditionPressureOutlet {
			outlet = string(o.Patch)
			outlets++
			continue
		}
		inlet = string(o.Patch)
		inlets++
	}
	return inlet, outlet, inlets == 1 && outlets == 1
}
