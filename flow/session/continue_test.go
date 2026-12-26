// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/panels"
)

func TestContinueButtonShownOnlyWhenMeshMatches(t *testing.T) {
	solving(t, func(b solverBench) {
		// Run to Stopped by using untilStop.
		b.untilStop()
		b.press("Flow.Solve")
		b.press("Flow.Stop")
		b.expectOutcome("Stopped")

		// Stopped run with unchanged mesh must show the Continue button.
		btn, shown := findControl(b.inspector(), "continue")
		if !shown || btn.CommandID != panels.CommandContinue {
			t.Fatalf("expected Continue button after Stopped run, got %+v (shown=%v)", btn, shown)
		}

		// Changing velocity relaxation and iterations keeps MeshKey unchanged -> Continue stays shown.
		b.key("velocityRelaxation", "0.7")
		b.pause(time.Second)
		b.key("iterations", "2500")
		b.pause(time.Second)
		if _, shown := findControl(b.inspector(), "continue"); !shown {
			t.Error("Continue button disappeared after editing relaxation/iterations")
		}
		if got := b.book().Entries[0].Study.Stop.VelocityRelaxation; got != 0.7 {
			t.Errorf("got VelocityRelaxation=%v, want 0.7", got)
		}

		// Changing mesh setting (cells) changes MeshKey -> Continue button must disappear.
		b.key("cells", "16")
		b.pause(time.Second)
		if _, shown := findControl(b.inspector(), "continue"); shown {
			t.Error("Continue button stayed visible after changing mesh cells")
		}

		// Restoring cells back to 12 restores MeshKey -> Continue button returns.
		b.key("cells", "12")
		b.pause(time.Second)
		if _, shown := findControl(b.inspector(), "continue"); !shown {
			t.Error("Continue button did not return when mesh cells restored")
		}

		// Execute Flow.Continue and verify it runs without re-meshing and ends Complete.
		beforeStarts := b.starts()
		beforeCmds := len(b.runner.Commands())
		b.change("simpleFoam", func(s *flowtest.Script) {
			s.UntilCancel = false
			s.Log = "Starting time loop\n\nTime = 88\n\nTime = 120\n\nSIMPLE solution converged in 120 iterations\n\nEnd\n\n"
			s.Files = map[string]string{
				casegen.ResidualFileAt("87"): residualHeader + residualRows(88, 120),
				casegen.MonitorPath("openingPressure_L0001", "87", "surfaceFieldValue.dat"):  flowtest.MonitorFile(120, flowtest.PipeInletPressure),
				casegen.MonitorPath("openingFlow_L0001", "87", "surfaceFieldValue.dat"):      flowtest.MonitorFile(120, -flowtest.PipeFlow),
				casegen.MonitorPath("openingGrossFlow_L0001", "87", "surfaceFieldValue.dat"): flowtest.MonitorFile(120, flowtest.PipeFlow),
				casegen.MonitorPath("openingPressure_L0002", "87", "surfaceFieldValue.dat"):  flowtest.MonitorFile(120, 0),
				casegen.MonitorPath("openingFlow_L0002", "87", "surfaceFieldValue.dat"):      flowtest.MonitorFile(120, flowtest.PipeFlow),
				casegen.MonitorPath("openingGrossFlow_L0002", "87", "surfaceFieldValue.dat"): flowtest.MonitorFile(120, flowtest.PipeFlow),
				"processor0/120/U": "vel", "processor0/120/p": "pres",
			}
		})
		b.change("reconstructPar", func(s *flowtest.Script) {
			s.Files = map[string]string{"120/U": "vel", "120/p": "pres"}
		})

		b.press(panels.CommandContinue)
		b.expectOutcome("Complete")

		if b.starts() != beforeStarts {
			t.Errorf("Continue re-ran blockMesh: starts before=%d after=%d", beforeStarts, b.starts())
		}
		gotCmds := b.runner.Commands()[beforeCmds:]
		if !slices.Contains(gotCmds, "decomposePar -force -latestTime") {
			t.Errorf("got continue commands %q, want decomposePar -force -latestTime", gotCmds)
		}
		// After Complete, Continue button is hidden.
		if _, shown := findControl(b.inspector(), "continue"); shown {
			t.Error("Continue button should not appear on a Complete run")
		}
		if text := b.monitored("stage").Text; !strings.HasPrefix(text, "Pipe: Complete") {
			t.Errorf("got monitor stage %q, want Pipe: Complete", text)
		}
		// Calling Flow.Continue on a Complete run says it cannot continue.
		b.press(panels.CommandContinue)
		b.expectStatus("cannot continue")
	})
}

func TestContinueMonitorFollowsNewStartTimeFolder(t *testing.T) {
	solving(t, func(b solverBench) {
		b.change("simpleFoam", func(s *flowtest.Script) {
			s.Files[casegen.ResidualFile] = residualHeader + residualRows(1, 87)
		})
		b.untilStop()
		b.press("Flow.Solve")
		b.press("Flow.Stop")
		b.expectOutcome("Stopped")

		b.change("simpleFoam", func(s *flowtest.Script) {
			s.UntilCancel = false
			s.Log = "Starting time loop\n\nTime = 88\n\nTime = 95\n\nSIMPLE solution converged in 95 iterations\n\nEnd\n\n"
			s.Files = map[string]string{
				casegen.MonitorPath("openingPressure_L0001", "87", "surfaceFieldValue.dat"):  flowtest.MonitorFile(95, flowtest.PipeInletPressure),
				casegen.MonitorPath("openingFlow_L0001", "87", "surfaceFieldValue.dat"):      flowtest.MonitorFile(95, -flowtest.PipeFlow),
				casegen.MonitorPath("openingGrossFlow_L0001", "87", "surfaceFieldValue.dat"): flowtest.MonitorFile(95, flowtest.PipeFlow),
				casegen.MonitorPath("openingPressure_L0002", "87", "surfaceFieldValue.dat"):  flowtest.MonitorFile(95, 0),
				casegen.MonitorPath("openingFlow_L0002", "87", "surfaceFieldValue.dat"):      flowtest.MonitorFile(95, flowtest.PipeFlow),
				casegen.MonitorPath("openingGrossFlow_L0002", "87", "surfaceFieldValue.dat"): flowtest.MonitorFile(95, flowtest.PipeFlow),
				"processor0/95/U": "vel", "processor0/95/p": "pres",
			}
		})
		b.change("reconstructPar", func(s *flowtest.Script) {
			s.Files = map[string]string{"95/U": "vel", "95/p": "pres"}
		})
		release := b.hold()
		b.press(panels.CommandContinue)
		b.pause(1500 * time.Millisecond)
		b.writeInCase(casegen.ResidualFileAt("87"), residualHeader+residualRows(88, 92))
		b.pause(2 * time.Second)
		series := b.monitored("residuals").Plot.Series
		if len(series) != 2 || series[1].X[0] != 1 || series[1].X[len(series[1].X)-1] != 92 {
			t.Errorf("got residual series %+v, want Ux and p continuously from X=1 to X=92", series)
		}
		release()
		b.expectOutcome("Complete")
	})
}
