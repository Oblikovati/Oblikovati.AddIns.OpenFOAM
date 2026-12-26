// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"oblikovati.org/flow/flow/foamlog"
	"oblikovati.org/flow/flow/study"
)

// Outcome is the result class of a stage, of a report, and of each reported value.
type Outcome string

// The outcomes.
const (
	Complete     Outcome = "Complete"
	NotConverged Outcome = "NotConverged"
	Diverged     Outcome = "Diverged"
	Stopped      Outcome = "Stopped"
	Failed       Outcome = "Failed"
)

// CanSample tells if a run with this outcome gives fields that a display can show. A run that
// was stopped early can still have none.
//
//	offer := report.Outcome.CanSample()
func (o Outcome) CanSample() bool { return o == Complete || o == NotConverged || o == Stopped }

const (
	// divergenceFactor is far above each pressure of a correct flow. A narrow place
	// inside the part can increase the pressure drop by approximately 1e4.
	divergenceFactor = 1e6
	// smallPart of the scale is 0 for the check of stable values, so that the
	// last digits of a value near 0 are no change.
	smallPart = 1e-6
	// massLimit is the permitted difference between inflow and outflow, as a part
	// of the inflow.
	massLimit = 0.005
	// leastRows is the smallest number of iterations that can show a stable value.
	leastRows = 10
)

// SolveEvidence is what the solver wrote about its result. The rows are those of
// the opening monitors: kinematic pressures in m²/s² relative to the reference
// pressure of the case, and flows in m³/s that are above 0 for fluid that leaves.
// GrossFlows are the sums of the flows without their signs, for a flow that goes through
// an opening in both directions. AreasM2 are the areas of the openings. The speed of a flow without an area has no
// limit.
type SolveEvidence struct {
	Pressures, Flows, GrossFlows map[string][]foamlog.Row
	AreasM2                      map[string]float64
	Converged                    bool
	Iterations                   int
	PressureScale                float64 // kinematic, m²/s²
}

// PressureScale is the usual size of the kinematic pressure differences in m²/s²:
// the dynamic pressure and the friction of a laminar flow in a duct. Without the
// friction, a slow flow of oil would look like a divergence.
//
//	scale := pipeline.PressureScale(0.002, 20, 0.1, 0.01) // 1.32e-4
func PressureScale(speedMS, reynolds, lengthM, diameterM float64) float64 {
	return speedMS * speedMS * (1 + 64/reynolds*lengthM/diameterM)
}

// JudgeSolve gives the outcome of a solver run that ended by itself, and the
// reason when it is not Complete. The exit code is no evidence: a run with an inlet
// pressure of 1.9e21 ended with code 0 (ADR-0009).
//
//	outcome, reason := pipeline.JudgeSolve(evidence, s.Stop)
func JudgeSolve(ev SolveEvidence, stop study.StopRules) (Outcome, string) {
	if reason := missingRows(ev); reason != "" {
		return Failed, reason
	}
	if reason := unboundedValue(ev); reason != "" {
		return Diverged, reason
	}
	reasons := slices.Concat(openResiduals(ev, stop), unstableValues(ev, stop), massError(ev))
	if len(reasons) > 0 {
		return NotConverged, strings.Join(reasons, "; ")
	}
	return Complete, ""
}

func missingRows(ev SolveEvidence) string {
	if min(len(ev.Pressures), len(ev.Flows), len(ev.GrossFlows)) == 0 {
		return fmt.Sprintf("the solver wrote %d pressure monitors, %d flow monitors, and %d gross flow monitors, expected one of each for each opening",
			len(ev.Pressures), len(ev.Flows), len(ev.GrossFlows))
	}
	return cmp.Or(monitorGap("pressure", ev.Pressures), monitorGap("flow", ev.Flows), monitorGap("gross flow", ev.GrossFlows))
}

// monitorGap finds an opening without rows, or with a row that has no value.
func monitorGap(quantity string, monitors map[string][]foamlog.Row) string {
	for _, patch := range slices.Sorted(maps.Keys(monitors)) {
		rows := monitors[patch]
		if len(rows) == 0 {
			return fmt.Sprintf("the %s monitor of %s has no rows, expected one for each iteration", quantity, patch)
		}
		if i := slices.IndexFunc(rows, func(r foamlog.Row) bool { return len(r.Values) == 0 }); i >= 0 {
			return fmt.Sprintf("the %s monitor of %s has no value in the iteration %g, expected one", quantity, patch, rows[i].Time)
		}
	}
	return ""
}

func lastValue(rows []foamlog.Row) float64 { return rows[len(rows)-1].Values[0] }

// unboundedValue looks only at the last rows. A pressure can be very high in the
// second iteration of a run that then converges.
func unboundedValue(ev SolveEvidence) string {
	limit := divergenceFactor * ev.PressureScale
	for _, patch := range slices.Sorted(maps.Keys(ev.Pressures)) {
		pressure := lastValue(ev.Pressures[patch])
		if !(math.Abs(pressure) <= limit) { // the negated form also refuses NaN
			return fmt.Sprintf("the kinematic pressure on %s is %g m2/s2 relative to the reference, expected a difference of %g m2/s2 or less", patch, pressure, limit)
		}
	}
	return unboundedFlow(ev, limit)
}

// unboundedFlow uses the same limit for the dynamic pressure of the mean speed.
func unboundedFlow(ev SolveEvidence, limit float64) string {
	for _, patch := range slices.Sorted(maps.Keys(ev.Flows)) {
		flow, dynamic := lastValue(ev.Flows[patch]), 0.0
		if area := ev.AreasM2[patch]; area > 0 {
			dynamic = flow / area * (flow / area) / 2
		}
		if !isFinite(flow) || !(dynamic <= limit) {
			return fmt.Sprintf("the flow through %s is %g m3/s with a dynamic pressure of %g m2/s2, expected a finite flow with %g m2/s2 or less", patch, flow, dynamic, limit)
		}
	}
	return ""
}

func isFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func openResiduals(ev SolveEvidence, stop study.StopRules) []string {
	if ev.Converged {
		return nil
	}
	return []string{fmt.Sprintf("the residuals are above the target %g after %d of %d iterations", stop.ResidualTarget, ev.Iterations, stop.MaxIterations)}
}

func unstableValues(ev SolveEvidence, stop study.StopRules) []string {
	reasons := changes("pressure", ev.Pressures, smallPart*ev.PressureScale, stop)
	return append(reasons, changes("flow", ev.Flows, smallPart*totalInflow(ev.Flows), stop)...)
}

// changes names each monitor that is not stable in the last rows. small is the
// size below which a mean value counts as 0.
func changes(quantity string, monitors map[string][]foamlog.Row, small float64, stop study.StopRules) []string {
	var reasons []string
	for _, patch := range slices.Sorted(maps.Keys(monitors)) {
		rows := monitors[patch]
		if len(rows) < leastRows {
			return []string{fmt.Sprintf("the %s on %s has %d iterations, expected %d or more to see that it is stable", quantity, patch, len(rows), leastRows)}
		}
		window := stableWindow(len(rows), stop)
		change := relativeChange(rows[len(rows)-window:], small)
		if !(change < stop.StableTolerance) {
			reasons = append(reasons, fmt.Sprintf("the %s on %s changes by %.2g %% in the last %d iterations, expected less than %.2g %%", quantity, patch, 100*change, window, 100*stop.StableTolerance))
		}
	}
	return reasons
}

// stableWindow is not more than half of the iterations. A solver that converges in 66
// iterations stops by itself, and its first iterations are never stable.
func stableWindow(iterations int, stop study.StopRules) int {
	return max(leastRows, min(stop.StableWindow, iterations/2))
}

func relativeChange(rows []foamlog.Row, small float64) float64 {
	low, high, sum := math.Inf(1), math.Inf(-1), 0.0
	for _, row := range rows {
		value := row.Values[0]
		low, high, sum = min(low, value), max(high, value), sum+value
	}
	if low == high { // also for values that are all 0, where small can be 0 too
		return 0
	}
	return (high - low) / max(math.Abs(sum/float64(len(rows))), small)
}

func totalInflow(flows map[string][]foamlog.Row) float64 {
	inflow, _ := flowTotals(flows)
	return inflow
}

// flowTotals adds in the order of the patches, so that equal files give equal digits.
// net is above 0 when more fluid leaves than enters.
func flowTotals(flows map[string][]foamlog.Row) (inflow, net float64) {
	for _, patch := range slices.Sorted(maps.Keys(flows)) {
		flow := lastValue(flows[patch])
		inflow += max(0, -flow)
		net += flow
	}
	return inflow, net
}

func massError(ev SolveEvidence) []string {
	inflow, net := flowTotals(ev.Flows)
	if math.Abs(net) <= massLimit*inflow {
		return nil
	}
	return []string{fmt.Sprintf("mass balance: the openings have a net flow of %g m3/s with an inflow of %g m3/s, expected %g %% or less", net, inflow, 100*massLimit)}
}
