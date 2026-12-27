// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"fmt"
	"math"
	"strings"

	"oblikovati.org/flow/flow/study"
)

const (
	// knownFlow is the part of the largest flow that a flow must have to be more than an
	// error. The mass balance permits an error of this size, so a smaller net flow can
	// have each sign.
	knownFlow = massLimit
	// localReversal is the reverse part of the fluid that goes through an opening that
	// gives a warning (feature F05.1).
	localReversal = 0.01
	// codeReversed starts the reason for a flow against the kind of its condition.
	codeReversed = "flow.reversed"
)

// flowFault is a flow that the case is not correct for, and the condition that repairs
// it. The reason is empty without a fault.
type flowFault struct {
	source *study.Source
	reason string
}

// checkFlow uses the measured flow, because before the run nobody knows the flow through
// an opening with a pressure. Only a flow that is Complete is evidence. The flow of a run
// that did not converge can be wrong, so it gives warnings, and the outcome keeps its
// true reason. The direction is first, because a wrong one can also be the reason for a
// wrong Reynolds number.
func (r *caseRun) checkFlow(report StageReport, ev SolveEvidence) StageReport {
	if report.Outcome != Complete && report.Outcome != NotConverged {
		return report
	}
	flows := r.openingFlows(ev)
	for _, warning := range localReversals(flows) {
		r.warnOfFlow(warning, report.Outcome)
	}
	for _, fault := range []flowFault{reversedFlows(flows), r.regimeFault(ev)} {
		if fault.reason == "" {
			continue
		}
		if report.Outcome == Complete {
			return StageReport{Outcome: Failed, Source: fault.source, Reason: fault.reason}
		}
		r.warnOfFlow(fault.reason, report.Outcome)
	}
	return report
}

func (r *caseRun) warnOfFlow(warning string, outcome Outcome) {
	if outcome == NotConverged {
		warning += ", with a flow that did not converge"
	}
	r.report.Warnings = append(r.report.Warnings, warning)
}

// openingFlow is the flow through one opening in m³/s. net is above 0 for fluid that
// leaves, and gross is the sum of the flows in the two directions.
type openingFlow struct {
	condition  study.Condition
	net, gross float64
}

// openingFlows are the flows of the last iteration.
func (r *caseRun) openingFlows(ev SolveEvidence) []openingFlow {
	var flows []openingFlow
	for _, o := range r.study.Openings {
		id := string(o.Patch)
		c, _ := r.study.ConditionOn(o.Patch)
		flows = append(flows, openingFlow{c, lastValue(ev.Flows[id]), lastValue(ev.GrossFlows[id])})
	}
	return flows
}

func (f openingFlow) isReversed() bool {
	return (f.net < 0 && f.condition.Kind.IsOutlet()) || (f.net > 0 && f.condition.Kind.IsInlet())
}

// reversedFlows finds the openings whose net flow does not fit the condition. The case
// then gives wrong numbers, although the solver converges: fluid that comes back through
// an outlet has no speed there, and fluid that leaves through a total pressure inlet has
// the total pressure as its static pressure. A net flow of about 0 has no known direction.
func reversedFlows(flows []openingFlow) flowFault {
	var fault flowFault
	var reasons []string
	largest := 0.0
	for _, flow := range flows {
		largest = max(largest, math.Abs(flow.net))
	}
	for _, flow := range flows {
		if math.Abs(flow.net) <= knownFlow*largest || !flow.isReversed() {
			continue
		}
		reasons = append(reasons, flow.reversal())
		if fault.source == nil {
			fault.source = conditionSource(flow.condition.ID)
		}
	}
	if len(reasons) > 0 {
		fault.reason = codeReversed + ": " + strings.Join(reasons, "; ")
	}
	return fault
}

func (f openingFlow) reversal() string {
	direction, remedy := "leaves, expected fluid that enters", "use a pressure outlet for an opening where fluid leaves"
	if f.net < 0 {
		direction, remedy = "enters, expected fluid that leaves", "use a total pressure inlet for an opening where fluid enters"
	}
	return fmt.Sprintf("opening %s (condition %q of kind %s) has a flow of %.4g m3/s that %s: %s",
		f.condition.Patch, f.condition.ID, f.condition.Kind, math.Abs(f.net), direction, remedy)
}

// localReversals looks at each opening for fluid that goes against the net flow, for
// example in a vortex. The outlet permits it, and its share tells how good the values
// near this opening are. The share is relative to all fluid that goes through the opening:
// the net flow can be 0 in a vortex, and then it is no measure. An opening through which
// almost nothing goes in the two directions has only an error to show, and no vortex.
func localReversals(flows []openingFlow) []string {
	largest := 0.0
	for _, flow := range flows {
		largest = max(largest, flow.gross)
	}
	var warnings []string
	for _, f := range flows {
		reverse := (f.gross - math.Abs(f.net)) / 2
		if f.gross <= knownFlow*largest || reverse <= localReversal*f.gross {
			continue
		}
		warnings = append(warnings, fmt.Sprintf("local reverse flow: %.3g m3/s goes through a part of the opening %s (condition %q) against its net flow of %.4g m3/s, a share of %.2g %% of the fluid that goes through the opening, expected %g %% or less",
			reverse, f.condition.Patch, f.condition.ID, math.Abs(f.net), 100*reverse/f.gross, 100*localReversal))
	}
	return warnings
}
