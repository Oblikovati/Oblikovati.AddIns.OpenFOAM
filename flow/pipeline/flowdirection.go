// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"oblikovati.org/flow/flow/study"
)

const (
	// knownFlow is the part of the largest flow that a flow must have so that its
	// direction is known. The mass balance permits an error of this size, so a smaller
	// flow can have each sign.
	knownFlow = massLimit
	// localReversal is the reverse part of a flow that gives a warning (feature F05.1).
	localReversal = 0.01
	// codeReversed starts the reason for a flow against the kind of its condition.
	codeReversed = "flow.reversed"
)

// flowFault is a flow that the case is not correct for, and the condition that repairs
// it. The reason is empty without a fault.
type flowFault struct{ sourceID, reason string }

// checkFlow uses the measured flow, because before the run nobody knows the flow through
// an opening with a pressure. Only a flow that is Complete is evidence. The flow of a run
// that did not converge can be wrong, so it gives warnings, and the outcome keeps its
// true reason. The direction is first, because a wrong one can also be the reason for a
// wrong Reynolds number.
func (r *caseRun) checkFlow(report StageReport, ev SolveEvidence) StageReport {
	if report.Outcome != Complete && report.Outcome != NotConverged {
		return report
	}
	flows := r.knownFlows(ev)
	for _, flow := range flows {
		r.warnOfLocalReversal(flow, report.Outcome)
	}
	for _, fault := range []flowFault{reversedFlows(flows), r.regimeFault(ev)} {
		if fault.reason == "" {
			continue
		}
		if report.Outcome == Complete {
			return StageReport{Outcome: Failed, SourceID: fault.sourceID, Reason: fault.reason}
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

// knownFlows are the flows of the last iteration, without those of about 0.
func (r *caseRun) knownFlows(ev SolveEvidence) []openingFlow {
	var flows []openingFlow
	largest := 0.0
	for _, o := range r.study.Openings {
		id := string(o.Patch)
		flows = append(flows, openingFlow{conditionOn(r.study, o.Patch), lastValue(ev.Flows[id]), lastValue(ev.GrossFlows[id])})
		largest = max(largest, math.Abs(lastValue(ev.Flows[id])))
	}
	return slices.DeleteFunc(flows, func(f openingFlow) bool { return math.Abs(f.net) <= knownFlow*largest })
}

func (f openingFlow) isReversed() bool {
	return (f.net < 0) == (f.condition.Kind == study.ConditionPressureOutlet)
}

// reversedFlows finds the openings whose net flow does not fit the condition. The case
// then gives wrong numbers, although the solver converges: fluid that comes back through
// an outlet has no speed there, and fluid that leaves through a total pressure inlet has
// the total pressure as its static pressure.
func reversedFlows(flows []openingFlow) flowFault {
	var fault flowFault
	var reasons []string
	for _, flow := range flows {
		if !flow.isReversed() {
			continue
		}
		reasons = append(reasons, flow.reversal())
		if fault.sourceID == "" {
			fault.sourceID = flow.condition.ID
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

// warnOfLocalReversal looks for fluid that goes against the net flow of its opening, for
// example in a vortex. The outlet permits it, and its share tells how good the values
// near this opening are.
func (r *caseRun) warnOfLocalReversal(f openingFlow, outcome Outcome) {
	reverse := (f.gross - math.Abs(f.net)) / 2
	share := reverse / math.Abs(f.net)
	if share <= localReversal {
		return
	}
	r.warnOfFlow(fmt.Sprintf("local reverse flow: %.3g m3/s goes through a part of the opening %s (condition %q) against its flow of %.4g m3/s, a share of %.2g %%, expected %g %% or less",
		reverse, f.condition.Patch, f.condition.ID, math.Abs(f.net), 100*share, 100*localReversal), outcome)
}
