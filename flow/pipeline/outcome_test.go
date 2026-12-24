// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline_test

import (
	"math"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/foamlog"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

func constantRows(value float64, count int) []foamlog.Row {
	rows := make([]foamlog.Row, count)
	for i := range rows {
		rows[i] = foamlog.Row{Time: float64(i + 1), Values: []float64{value}}
	}
	return rows
}

// lastRow changes only the value of the last iteration.
func lastRow(rows []foamlog.Row, value float64) []foamlog.Row {
	rows[len(rows)-1].Values = []float64{value}
	return rows
}

// steadyEvidence is the usual pipe with an inlet L0001 and an outlet L0002.
func steadyEvidence() pipeline.SolveEvidence {
	return pipeline.SolveEvidence{
		Pressures:     map[string][]foamlog.Row{"L0001": constantRows(6.9e-5, 60), "L0002": constantRows(0, 60)},
		Flows:         map[string][]foamlog.Row{"L0001": constantRows(-1.57e-7, 60), "L0002": constantRows(1.57e-7, 60)},
		AreasM2:       map[string]float64{"L0001": 7.85e-5, "L0002": 7.85e-5},
		Converged:     true,
		Iterations:    60,
		PressureScale: pipeline.PressureScale(0.002, 20, 0.1, 0.01),
	}
}

// The v2512 spike ended with exit code 0 and this inlet pressure.
func TestExitCodeZeroWithAHugePressureIsDiverged(t *testing.T) {
	ev := steadyEvidence()
	ev.Pressures["L0001"] = []foamlog.Row{{Time: 199, Values: []float64{4.1e20}}, {Time: 200, Values: []float64{1.8736688e+21}}}
	ev.PressureScale = pipeline.PressureScale(20000, 2e8, 0.05, 0.01)
	if got, reason := pipeline.JudgeSolve(ev, study.New("S", "").Stop); got != pipeline.Diverged {
		t.Fatalf("got %s (%s), want Diverged", got, reason)
	}
}

func TestSlowFlowWithALargePressureDropIsNotDiverged(t *testing.T) {
	// Oil at Re 0.01: the pressure drop is large when it is compared with U².
	ev := steadyEvidence()
	ev.PressureScale = pipeline.PressureScale(0.001, 0.01, 1.0, 0.01)
	ev.Pressures["L0001"] = constantRows(0.32, 60)
	if got, reason := pipeline.JudgeSolve(ev, study.New("S", "").Stop); got != pipeline.Complete {
		t.Fatalf("got %s (%s), want Complete", got, reason)
	}
}

func TestPressureScaleHasTheDynamicPressureAndTheFriction(t *testing.T) {
	// U² = 4e-6, and 64/20 x 0.1/0.01 = 32
	if got := pipeline.PressureScale(0.002, 20, 0.1, 0.01); math.Abs(got-1.32e-4) > 1e-12 {
		t.Fatalf("got %g, want 1.32e-4", got)
	}
}

func TestJudgeSolve(t *testing.T) {
	drifting := constantRows(6.9e-5, 60)
	for i := range drifting {
		drifting[i].Values[0] *= 1 + 0.01*float64(i-10)/49
	}
	cases := []struct {
		name   string
		change func(*pipeline.SolveEvidence)
		want   pipeline.Outcome
		reason string
	}{
		{"steady", func(*pipeline.SolveEvidence) {}, pipeline.Complete, ""},
		{"pressure is not a number", func(ev *pipeline.SolveEvidence) { ev.Pressures["L0001"] = lastRow(constantRows(1, 60), math.NaN()) }, pipeline.Diverged, "L0001"},
		{"flow is infinite", func(ev *pipeline.SolveEvidence) { ev.Flows["L0002"] = lastRow(constantRows(1, 60), math.Inf(1)) }, pipeline.Diverged, "L0002"},
		{"no convergence", func(ev *pipeline.SolveEvidence) { ev.Converged, ev.Iterations = false, 2000 }, pipeline.NotConverged, "2000 of 2000"},
		{"pressure changes by 1 %", func(ev *pipeline.SolveEvidence) { ev.Pressures["L0001"] = drifting }, pipeline.NotConverged, "pressure on L0001"},
		{"flow changes by 1 %", func(ev *pipeline.SolveEvidence) {
			ev.Flows["L0002"][40].Values = []float64{1.5857e-7}
		}, pipeline.NotConverged, "flow on L0002"},
		{"imbalance of 1 %", func(ev *pipeline.SolveEvidence) { ev.Flows["L0002"] = constantRows(1.5857e-7, 60) }, pipeline.NotConverged, "mass balance"},
		{"imbalance of 0.4 %", func(ev *pipeline.SolveEvidence) { ev.Flows["L0002"] = constantRows(1.5763e-7, 60) }, pipeline.Complete, ""},
		{"9 rows", func(ev *pipeline.SolveEvidence) { ev.Pressures["L0001"] = constantRows(6.9e-5, 9) }, pipeline.NotConverged, "9 iterations, expected 10"},
		{"10 rows", func(ev *pipeline.SolveEvidence) { ev.Pressures["L0001"] = constantRows(6.9e-5, 10) }, pipeline.Complete, ""},
		{"flow of 1 m/s", func(ev *pipeline.SolveEvidence) {
			ev.Flows["L0001"], ev.Flows["L0002"] = constantRows(-7.85e-5, 60), constantRows(7.85e-5, 60)
		}, pipeline.Complete, ""},
		{"flow of 20 m/s", func(ev *pipeline.SolveEvidence) { // 200 m2/s2, and the limit is 132 m2/s2
			ev.Flows["L0001"], ev.Flows["L0002"] = constantRows(-1.57e-3, 60), constantRows(1.57e-3, 60)
		}, pipeline.Diverged, "dynamic pressure"},
		{"no flow at all", func(ev *pipeline.SolveEvidence) {
			ev.Flows["L0001"], ev.Flows["L0002"] = constantRows(0, 60), constantRows(0, 60)
		}, pipeline.Complete, ""},
		{"no rows", func(ev *pipeline.SolveEvidence) { ev.Pressures["L0002"] = nil }, pipeline.Failed, "L0002"},
		{"no value in a row", func(ev *pipeline.SolveEvidence) { ev.Flows["L0002"][59].Values = nil }, pipeline.Failed, "L0002"},
		{"no monitors", func(ev *pipeline.SolveEvidence) { ev.Pressures = nil }, pipeline.Failed, "0 pressure monitors"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ev := steadyEvidence()
			c.change(&ev)
			got, reason := pipeline.JudgeSolve(ev, study.New("S", "").Stop)
			if got != c.want || !strings.Contains(reason, c.reason) || (reason == "") != (got == pipeline.Complete) {
				t.Fatalf("got %s (%s), want %s with %q in the reason", got, reason, c.want, c.reason)
			}
		})
	}
}

// 2 bar in water is 200 m2/s2, which is more than 1e6 times the scale of this flow.
func TestOutletAtTwoBarWithASlowFlowIsComplete(t *testing.T) {
	ev := steadyEvidence()
	ev.PressureReference = 200.3606491685
	ev.Pressures["L0001"], ev.Pressures["L0002"] = constantRows(200.36071837, 60), constantRows(200.3606492, 60)
	if got, reason := pipeline.JudgeSolve(ev, study.New("S", "").Stop); got != pipeline.Complete {
		t.Fatalf("got %s (%s), want Complete", got, reason)
	}
	// A pressure of 0 is then far below the outlet, and not a small value.
	ev.Pressures["L0001"] = lastRow(ev.Pressures["L0001"], 0)
	if got, _ := pipeline.JudgeSolve(ev, study.New("S", "").Stop); got != pipeline.Diverged {
		t.Fatalf("got %s for a pressure that is 200 m2/s2 below the outlet, want Diverged", got)
	}
}

// The change is compared with the pressure drop. Compared with the pressure at 2
// bar, each change of this flow would look small.
func TestStabilityUsesTheDifferenceToTheOutlet(t *testing.T) {
	ev := steadyEvidence()
	ev.PressureReference = 200
	ev.Pressures["L0001"], ev.Pressures["L0002"] = lastRow(constantRows(200.0001, 60), 200.00011), constantRows(200, 60)
	if got, reason := pipeline.JudgeSolve(ev, study.New("S", "").Stop); got != pipeline.NotConverged {
		t.Fatalf("got %s (%s), want NotConverged for a drop that changes by 10 %%", got, reason)
	}
}

// A pipe with an outlet at 2 bar had 8500 bar in iteration 2 and then converged.
func TestAHighPressureInTheFirstIterationsIsNotDiverged(t *testing.T) {
	ev := steadyEvidence()
	ev.Pressures["L0001"][1].Values = []float64{8.5e5}
	if got, reason := pipeline.JudgeSolve(ev, study.New("S", "").Stop); got != pipeline.Complete {
		t.Fatalf("got %s (%s), want Complete", got, reason)
	}
}

// A pipe of 10 mm converged after 66 iterations. The last 50 of them include the start,
// where the pressure still changed by 10 %.
func TestTheStartOfAShortRunIsNotInTheWindow(t *testing.T) {
	shortRun := func(startRows int) pipeline.SolveEvidence {
		ev := steadyEvidence()
		ev.Pressures["L0001"] = append(constantRows(6e-5, startRows), constantRows(6.9e-5, 66-startRows)...)
		return ev
	}
	stop := study.New("S", "").Stop
	if got, reason := pipeline.JudgeSolve(shortRun(33), stop); got != pipeline.Complete {
		t.Errorf("got %s (%s), want Complete for a pressure that is stable in the last half", got, reason)
	}
	if got, reason := pipeline.JudgeSolve(shortRun(34), stop); got != pipeline.NotConverged || !strings.Contains(reason, "last 33 iterations") {
		t.Errorf("got %s (%s), want NotConverged for a change in the last half", got, reason)
	}
	// A long run still has the window of the study.
	ev := steadyEvidence()
	ev.Pressures["L0001"] = append(constantRows(6e-5, 150), constantRows(6.9e-5, 50)...)
	if got, reason := pipeline.JudgeSolve(ev, stop); got != pipeline.Complete {
		t.Errorf("got %s (%s), want Complete for 50 stable iterations", got, reason)
	}
}
