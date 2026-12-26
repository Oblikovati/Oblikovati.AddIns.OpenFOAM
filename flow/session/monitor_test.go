// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/flowtest"
)

// residualHeader has the columns of OpenFOAM for two fields.
const residualHeader = "# Solver information\n# Time\tU_solver\tUx_initial\tUx_final\tUx_iters\tU_converged\tp_solver\tp_initial\tp_final\tp_iters\tp_converged\n"

// writeInCase adds a text to a file of the case, as the solver does.
func (b solverBench) writeInCase(name, text string) {
	b.Helper()
	path := filepath.Join(b.computer.root, "S1", filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		b.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		b.Fatal(err)
	}
	_, writeErr := file.WriteString(text)
	if err := file.Close(); err != nil || writeErr != nil {
		b.Fatal(err, writeErr)
	}
}

func residualRows(first, last int) string {
	var rows strings.Builder
	for i := first; i <= last; i++ {
		fmt.Fprintf(&rows, "%d\tsmoothSolver\t%g\t1e-9\t3\tfalse\tGAMG\t%g\t1e-9\t5\tfalse\n", i, 1/float64(i), 2/float64(i))
	}
	return rows.String()
}

// watching runs a test while the solver goes on. The test writes the files of the solver.
func watching(t *testing.T, test func(b solverBench)) {
	t.Helper()
	solving(t, func(b solverBench) {
		release := b.hold()
		b.press("Flow.Solve")
		b.writeInCase(casegen.ResidualFile, residualHeader)
		b.pause(1500 * time.Millisecond) // between two looks at the files
		test(b)
		release()
	})
}

func (b solverBench) monitorCalls() int {
	calls := b.desk.Calls()
	return count(calls, wire.MethodDockableWindowsSet) + count(calls, wire.MethodDockableWindowsPatchControls) + count(calls, wire.MethodDockableWindowsAppendLog)
}

func TestMonitorSendsOneCallEachSecond(t *testing.T) {
	watching(t, func(b solverBench) {
		for second := range 5 {
			before := b.monitorCalls()
			b.writeInCase(casegen.ResidualFile, residualRows(10*second+1, 10*second+10))
			b.writeInCase("log.simpleFoam", strings.Repeat(fmt.Sprintf("Time = %d\n", second), 30))
			b.pause(time.Second)
			if got := b.monitorCalls() - before; got != 1 {
				t.Errorf("got %d calls in the second %d, want 1", got, second)
			}
		}
		if got := count(b.desk.Calls(), wire.MethodDockableWindowsPatchControls); got < 5 {
			t.Errorf("got %d patches, want one for each second", got)
		}
		b.pause(2 * time.Second) // the engine tells its last iteration
		before := b.monitorCalls()
		b.pause(5 * time.Second)
		if got := b.monitorCalls() - before; got != 0 {
			t.Errorf("got %d calls without a change, want none", got)
		}
	})
}

func TestMonitorShowsTheFirstResiduals(t *testing.T) {
	watching(t, func(b solverBench) {
		b.writeInCase(casegen.ResidualFile, residualRows(1, 4))
		b.writeInCase("log.simpleFoam", "Time = 4\nExecutionTime = 1 s\nTime = ")
		b.pause(2 * time.Second)
		series := b.monitored("residuals").Plot.Series
		if len(series) != 2 || series[0].Label != "Ux" || series[1].Label != "p" {
			t.Fatalf("got the curves %+v, want Ux and p", series)
		}
		if len(series[1].Y) != 4 || series[1].X[3] != 4 || series[1].Y[3] != 0.5 {
			t.Errorf("got the curve %+v, want 4 rows", series[1])
		}
		if text := b.monitored("stage").Text; text != "Pipe: Solving, iteration 4 of at most 2000" {
			t.Errorf("got the text %q", text)
		}
		lines := b.monitored("log").LogLines
		if last := lines[len(lines)-1].Text; last != "ExecutionTime = 1 s" {
			t.Errorf("got the last line %q, want the last complete one", last)
		}
	})
}

// The engine and the monitor look at the files at different times.
func TestIterationAgreesWithTheCurves(t *testing.T) {
	watching(t, func(b solverBench) {
		for second := range 5 {
			b.writeInCase(casegen.ResidualFile, residualRows(100*second+1, 100*second+100))
			b.pause(time.Second)
			want := fmt.Sprintf("iteration %d of", 100*second+100)
			if text := b.monitored("stage").Text; !strings.Contains(text, want) {
				t.Errorf("got the text %q, want %q as in the curves", text, want)
			}
		}
	})
}

func TestPlotStaysBelowItsLimit(t *testing.T) {
	watching(t, func(b solverBench) {
		for part := range 6 {
			b.writeInCase(casegen.ResidualFile, residualRows(1000*part+1, 1000*part+1000))
			b.writeInCase("log.simpleFoam", strings.Repeat("a line\n", 400))
			b.pause(time.Second)
		}
		for _, curve := range b.monitored("residuals").Plot.Series {
			points := len(curve.X)
			if points > 2000 || points < 1000 || curve.X[0] != 1 || curve.X[points-1] != 6000 || curve.X[points-2] != 5999 {
				t.Errorf("got %d points from %g to %g, want 1000 to 2000 with both ends", points, curve.X[0], curve.X[points-1])
			}
		}
		if got := len(b.monitored("log").LogLines); got != 500 {
			t.Errorf("got %d lines of the log, want the newest 500", got)
		}
	})
}

// A host that needs more than a second for a call must not get a queue of them.
func TestSlowHostGetsNoQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, desk, gate := solverComputer(t), deskWithAPart(), make(chan struct{})
		b := solverBench{startBetween(t, desk, gatedHost{desk, wire.MethodDockableWindowsPatchControls, gate}, c), c.runner}
		b.store(encoded(t, pipeEntry()))
		b.command("Flow.Open")
		b.untilStop()
		if _, err := b.host.Commands().Execute("Flow.Solve"); err != nil {
			t.Fatal(err)
		}
		for i := range 20 {
			synctest.Wait()
			b.writeInCase("log.simpleFoam", fmt.Sprintf("Time = %d\n", i))
			time.Sleep(time.Second)
		}
		synctest.Wait()
		if got := count(desk.Calls(), wire.MethodDockableWindowsPatchControls); got != 0 {
			t.Fatalf("got %d patches through a closed gate", got)
		}
		close(gate)
		b.rest()
		if got := count(desk.Calls(), wire.MethodDockableWindowsPatchControls); got > 2 {
			t.Errorf("got %d patches after the wait, want 2 or less", got)
		}
		b.pause(time.Second)
		b.expectLine("Time = 19", 0)
	})
}

func (b solverBench) closeMonitor() {
	b.Helper()
	if _, err := b.host.DockableWindows().SetVisible("flow.monitor", false); err != nil {
		b.Fatal(err)
	}
	b.rest()
}

func (b solverBench) expectMonitorVisible(want bool) {
	b.Helper()
	if window, _ := b.desk.Window("flow.monitor"); window.Visible != want {
		b.Errorf("got the monitor visible: %v, want %v", window.Visible, want)
	}
}

func TestClosedMonitorStaysClosed(t *testing.T) {
	watching(t, func(b solverBench) {
		b.closeMonitor()
		b.writeInCase("log.simpleFoam", "Time = 1\n")
		b.pause(3 * time.Second)
		b.expectMonitorVisible(false)
		b.choose("study/S1/mesh")
		b.expectMonitorVisible(false)
		b.choose("study/S1/solve")
		b.expectMonitorVisible(true)
		b.expectLine("Time = 1", 0)
		b.closeMonitor()
		b.press("Flow.Open")
		b.expectMonitorVisible(true)
	})
}

// Each second has a new observation, and the user needs the message only one time.
func TestRefusedMonitorIsToldOnce(t *testing.T) {
	watching(t, func(b solverBench) {
		b.desk.FailNext(wire.MethodDockableWindowsPatchControls, "no answer")
		for i := range 5 {
			b.writeInCase("log.simpleFoam", fmt.Sprintf("Time = %d\n", i))
			b.pause(time.Second)
		}
		if got := strings.Count(b.log.String(), "no answer"); got != 1 {
			t.Errorf("got the message %d times in the log, want 1", got)
		}
		b.choose("study/S1/results")
		b.expectLine("Time = 4", 0)
	})
}

// The monitor belongs to the run of the selected study.
func TestMonitorFollowsTheSelection(t *testing.T) {
	solving(t, func(b solverBench) {
		b.press("Flow.Solve")
		if text := b.monitored("stage").Text; !strings.HasPrefix(text, "Pipe: Complete") {
			t.Errorf("got the text %q after the run, want its outcome", text)
		}
		b.expectLine("SIMPLE solution converged in "+fmt.Sprint(flowtest.PipeIterations)+" iterations", 0)
		b.choose(otherRow)
		b.expectNoMonitor()
		b.choose(pipeRow)
		b.monitored("log")
		b.expectMonitorVisible(true)
		b.choose(otherRow)
		release := b.hold()
		b.press("Flow.Solve")
		b.pause(time.Second)
		if text := b.monitored("stage").Text; text != "Second: Solving" {
			t.Errorf("got the text %q, want the run of the second study", text)
		}
		release()
	}, pipeEntry(), named(pipeEntry(), "S2", "Second"))
}

func TestStopShowsThatTheRunStops(t *testing.T) {
	watching(t, func(b solverBench) {
		b.press("Flow.Stop") // the script of this solver does not hear the stop
		if text := b.monitored("stage").Text; !strings.Contains(text, "Stopping") {
			t.Errorf("got the text %q, want the stop", text)
		}
		b.expectBadge(pipeRow, "Stopping")
		b.press("Flow.Stop")
		b.expectStatus("stops now")
		b.press("Flow.Solve")
		b.expectStatus("stops now")
	})
}

func surfaceValueRows(first, last int, value float64) string {
	var rows strings.Builder
	for i := first; i <= last; i++ {
		fmt.Fprintf(&rows, "%d\t%.10e\n", i, value)
	}
	return rows.String()
}

func writeOpeningBatch(b solverBench, startTime string, first, last int, pIn, flowOut float64) {
	b.Helper()
	b.writeInCase(casegen.MonitorPath(casegen.PressureMonitor("L0001"), startTime, casegen.SurfaceValueFile), "# Time\tvalue\n"+surfaceValueRows(first, last, pIn))
	b.writeInCase(casegen.MonitorPath(casegen.PressureMonitor("L0002"), startTime, casegen.SurfaceValueFile), "# Time\tvalue\n"+surfaceValueRows(first, last, 0))
	b.writeInCase(casegen.MonitorPath(casegen.FlowMonitor("L0001"), startTime, casegen.SurfaceValueFile), "# Time\tvalue\n"+surfaceValueRows(first, last, -1e-6))
	b.writeInCase(casegen.MonitorPath(casegen.FlowMonitor("L0002"), startTime, casegen.SurfaceValueFile), "# Time\tvalue\n"+surfaceValueRows(first, last, flowOut))
}

func TestCaseEyesFollowsContinuedStartTimeFolder(t *testing.T) {
	watching(t, func(b solverBench) {
		b.writeInCase(casegen.ResidualFile, residualRows(1, 3))
		writeOpeningBatch(b, "0", 1, 3, 1e-3, 0.99e-6)
		b.pause(2 * time.Second)
		b.writeInCase(casegen.ResidualFileAt("30"), residualHeader+residualRows(31, 32))
		writeOpeningBatch(b, "30", 31, 32, 2e-3, 1e-6)
		b.pause(2 * time.Second)

		res := b.monitored("residuals").Plot.Series
		if len(res) != 2 || len(res[0].X) != 5 || res[0].X[4] != 32 {
			t.Fatalf("got residuals %+v, want 5 points ending at iteration 32", res)
		}
		assertContinuedReportedValues(t, b.monitored("reportedValues").Plot.Series)
	})
}

func assertContinuedReportedValues(t *testing.T, vals []wire.PlotSeriesSpec) {
	t.Helper()
	if len(vals) != 2 || vals[0].Label != "Pressure drop (Pa)" || vals[1].Label != "Flow error (%)" {
		t.Fatalf("got reported values %+v, want pressure drop and flow error", vals)
	}
	if len(vals[0].X) != 5 || vals[0].X[4] != 32 || vals[0].Y[4] <= vals[0].Y[0] {
		t.Errorf("got pressure drop X=%v Y=%v, want 5 points rising to iteration 32", vals[0].X, vals[0].Y)
	}
	if len(vals[1].Y) != 5 || vals[1].Y[0] < 0.9 || vals[1].Y[4] > 1e-6 {
		t.Errorf("got flow error Y=%v, want ~1%% then 0%%", vals[1].Y)
	}
}
