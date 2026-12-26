// SPDX-License-Identifier: GPL-3.0-or-later

package panels_test

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/hosttest"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
)

func solvingRun() panels.MonitorView {
	return panels.MonitorView{
		Study: "Pipe", Stage: pipeline.StageSolve, Iteration: 3, Maximum: 1000, Running: true,
		Residuals: []panels.Series{{Name: "Ux", X: []float64{1, 2, 3}, Y: []float64{1, 0.1, 0.01}}, {Name: "p", X: []float64{1, 2, 3}, Y: []float64{1, 0.5, 0.2}}},
		Log:       []string{"Time = 3", "End"},
	}
}

func monitorViews() map[string]panels.MonitorView {
	waiting := panels.MonitorView{Study: "Pipe", Waiting: true}
	meshing := panels.MonitorView{Study: "Pipe", Stage: pipeline.StageMesh, Running: true, Log: []string{"Create time"}}
	failed := solvingRun()
	failed.Running, failed.Stage = false, string(pipeline.Failed)
	failed.Log = []string{
		"Time = 3", "--> FOAM Warning : a small thing", "    From here", "Time = 4", "--> FOAM FATAL ERROR:", "no memory", "FOAM exiting", "Flow: the end",
	}
	return map[string]panels.MonitorView{"waiting": waiting, "meshing": meshing, "solving": solvingRun(), "failed": failed}
}

func TestMonitorIsTheGoldenOne(t *testing.T) {
	for name, v := range monitorViews() {
		window := panels.Monitor(v)
		compareGolden(t, name+".monitor.json", indented(t, window))
		if _, err := client.New(hosttest.NewDesk()).DockableWindows().Set(window); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestMonitorTellsTheStageAsAText(t *testing.T) {
	texts := map[string]string{
		"waiting": "Pipe: waiting for its start", "meshing": "Pipe: Meshing",
		"solving": "Pipe: Solving, iteration 3 of at most 1000", "failed": "Pipe: Failed, iteration 3 of at most 1000",
	}
	for name, v := range monitorViews() {
		if got := controlOf(t, panels.Monitor(v).Controls, "stage").Text; got != texts[name] {
			t.Errorf("%s: got %q, want %q", name, got, texts[name])
		}
	}
}

func TestOnlyARunThatGoesOnCanStop(t *testing.T) {
	for name, want := range map[string]bool{"waiting": true, "meshing": true, "solving": true, "failed": false} {
		button := controlOf(t, panels.Monitor(monitorViews()[name]).Controls, "stop")
		if button.CommandID != "Flow.Stop" || button.Visible == nil || *button.Visible != want {
			t.Errorf("%s: got the button %+v, want a visible one: %v", name, button, want)
		}
	}
}

// JSON has no form for a number that is not finite, and the axis is a logarithm.
func TestPlotHasOnlyNumbersThatItCanShow(t *testing.T) {
	v := solvingRun()
	v.Residuals = []panels.Series{{Name: "p", X: []float64{1, 2, 3, 4, 5}, Y: []float64{1, math.NaN(), math.Inf(1), 0, 0.5}}}
	window := panels.Monitor(v)
	if _, err := json.Marshal(window); err != nil {
		t.Fatal(err)
	}
	plot := controlOf(t, window.Controls, "residuals").Plot
	if len(plot.Series) != 1 || len(plot.Series[0].X) != 2 || plot.Series[0].X[1] != 5 || plot.Series[0].Y[1] != 0.5 {
		t.Errorf("got the series %+v, want the points 1 and 5", plot.Series)
	}
	if plot.YAxis.Scale != types.PlotScaleLog10 {
		t.Errorf("got the scale %q, want a logarithm", plot.YAxis.Scale)
	}
}

func TestFatalBlockIsRedInTheLog(t *testing.T) {
	want := []types.MessageSeverity{0, types.SeverityWarning, 0, 0, types.SeverityError, types.SeverityError, types.SeverityError, 0}
	lines := controlOf(t, panels.Monitor(monitorViews()["failed"]).Controls, "log").LogLines
	for i, line := range lines {
		if line.Severity != want[i] {
			t.Errorf("got the severity %v for %q, want %v", line.Severity, line.Text, want[i])
		}
	}
}

func TestLogLineHasALimit(t *testing.T) {
	v := solvingRun()
	v.Log = []string{strings.Repeat("x", 5000)}
	if text := controlOf(t, panels.Monitor(v).Controls, "log").LogLines[0].Text; len(text) > 500 {
		t.Errorf("got a line of %d characters, want 500 or less", len(text))
	}
}

func TestProgressIsNeverZero(t *testing.T) {
	v := solvingRun()
	v.Iteration = 0
	for _, c := range []struct {
		iteration, maximum int
		want               float64
	}{{0, 0, -1}, {0, 1000, -1}, {500, 1000, 0.5}, {2000, 1000, 1}} {
		v.Iteration, v.Maximum = c.iteration, c.maximum
		if got := controlOf(t, panels.Monitor(v).Controls, "progress").Progress; got != c.want {
			t.Errorf("%d of %d: got %g, want %g", c.iteration, c.maximum, got, c.want)
		}
	}
}

func windowWith(controls ...wire.PanelControlSpec) wire.DockableWindowSpec {
	return wire.DockableWindowSpec{ID: "w", Title: "w", Controls: controls}
}

func TestPatchHasOnlyTheChangedControls(t *testing.T) {
	before, after := solvingRun(), solvingRun()
	after.Log = append(after.Log, "new")
	patch, possible := panels.PatchOf(panels.Monitor(before), panels.Monitor(after))
	if !possible || len(patch) != 1 || patch[0].ID != "log" {
		t.Errorf("got %+v, %v; want only the log", patch, possible)
	}
	if patch, possible := panels.PatchOf(panels.Monitor(before), panels.Monitor(before)); !possible || len(patch) != 0 {
		t.Errorf("got %+v, %v for equal windows, want an empty patch", patch, possible)
	}
}

// The host reads an empty value in a patch as "no change".
func TestPatchCannotClearAValue(t *testing.T) {
	text := wire.PanelControlSpec{ID: "a", Text: "x"}
	for name, after := range map[string]wire.DockableWindowSpec{
		"an empty text":     windowWith(wire.PanelControlSpec{ID: "a"}),
		"a new control":     windowWith(text, wire.PanelControlSpec{ID: "b"}),
		"a different place": windowWith(wire.PanelControlSpec{ID: "b", Text: "x"}),
		"a new title":       {ID: "w", Title: "v", Controls: []wire.PanelControlSpec{text}},
	} {
		if patch, possible := panels.PatchOf(windowWith(text), after); possible {
			t.Errorf("%s: got the patch %+v, want none", name, patch)
		}
	}
	empty := solvingRun()
	empty.Log = nil
	if _, possible := panels.PatchOf(panels.Monitor(solvingRun()), panels.Monitor(empty)); possible {
		t.Error("got a patch that removes the log, want none")
	}
}

func TestMonitorShowsReportedValueCurves(t *testing.T) {
	v := solvingRun()
	v.Values = []panels.Series{
		{Name: "Pressure drop (Pa)", X: []float64{1, 2, 3, 4, 5}, Y: []float64{-0.5, 0, math.NaN(), math.Inf(1), 1.25}},
		{Name: "Flow error (%)", X: []float64{1, 2}, Y: []float64{12.5, 0.2}},
	}
	window := panels.Monitor(v)
	if _, err := json.Marshal(window); err != nil {
		t.Fatal(err)
	}
	plot := controlOf(t, window.Controls, "reportedValues").Plot
	if plot.YAxis.Scale != types.PlotScaleLinear || len(plot.Series) != 2 {
		t.Fatalf("got reportedValues plot %+v, want linear Y axis with 2 series", plot)
	}
	if !slices.Equal(plot.Series[0].X, []float64{1, 2, 5}) || !slices.Equal(plot.Series[0].Y, []float64{-0.5, 0, 1.25}) {
		t.Errorf("got curve %+v, want finite negative/zero values kept and NaN/Inf dropped", plot.Series[0])
	}
	patch, possible := panels.PatchOf(panels.Monitor(solvingRun()), window)
	if !possible || len(patch) != 1 || patch[0].ID != "reportedValues" {
		t.Errorf("got patch %+v (%v), want only reportedValues", patch, possible)
	}
}

func TestMonitorShowsWaitingQueueOrder(t *testing.T) {
	emptyWin := panels.Monitor(solvingRun())
	assertWaitingQueueLabel(t, emptyWin, false, "")

	first := solvingRun()
	first.WaitingItems = []panels.QueueItem{{StudyID: "S2", Name: "Study B"}, {StudyID: "S3", Name: "Study C"}}
	firstWin := panels.Monitor(first)
	assertWaitingQueueLabel(t, firstWin, true, "Waiting: 1. Study B, 2. Study C")
	assertWaitingQueuePatch(t, emptyWin, firstWin, "Waiting: 1. Study B, 2. Study C")

	reordered := solvingRun()
	reordered.WaitingItems = []panels.QueueItem{{StudyID: "S3", Name: "Study C"}, {StudyID: "S2", Name: "Study B"}}
	assertWaitingQueuePatch(t, firstWin, panels.Monitor(reordered), "Waiting: 1. Study C, 2. Study B")
}

func assertWaitingQueueLabel(t *testing.T, win wire.DockableWindowSpec, wantVisible bool, wantText string) {
	t.Helper()
	got := controlOf(t, win.Controls, "waitingQueue")
	if got.Visible == nil || *got.Visible != wantVisible || got.Text != wantText {
		t.Fatalf("got waitingQueue %+v, want visible=%v text=%q", got, wantVisible, wantText)
	}
}

func assertWaitingQueuePatch(t *testing.T, before, after wire.DockableWindowSpec, wantText string) {
	t.Helper()
	patch, ok := panels.PatchOf(before, after)
	if !ok || len(patch) != 1 || patch[0].ID != "waitingQueue" || patch[0].Text != wantText {
		t.Errorf("got patch %+v (%v), want waitingQueue=%q", patch, ok, wantText)
	}
}
