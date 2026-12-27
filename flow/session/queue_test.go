// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/hosttest"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
)

func TestSolveWithAMissingInletSelectsIt(t *testing.T) {
	solving(t, func(b solverBench) {
		b.menu("study/S1/opening/L0001", "remove")
		b.choose("study/S1/mesh")
		b.press("Flow.Solve")
		if row, _ := b.row("study/S1/openings"); !row.Selected {
			t.Error("the row of the openings is not selected")
		}
		b.expectStatus("inlet")
		b.expectStarts(0)
		b.expectNoMonitor()
	})
}

func TestTwoRunsWaitInOrder(t *testing.T) {
	second, third := named(pipeEntry(), "S2", "Second"), named(pipeEntry(), "S3", "Third")
	solving(t, func(b solverBench) {
		b.untilStop()
		b.press("Flow.Solve")
		for _, row := range []string{otherRow, "study/S3"} {
			b.choose(row)
			b.press("Flow.Solve")
			b.expectBadge(row, "Waiting")
		}
		b.pause(time.Second)
		b.expectBadge(pipeRow, "Solving")
		b.expectStarts(1)
		b.choose(pipeRow)
		b.press("Flow.Stop")
		b.pause(time.Second)
		b.expectBadge(pipeRow, "Stopped")
		b.expectBadge(otherRow, "Solving")
		b.expectBadge("study/S3", "Waiting")
		b.expectStarts(2)
		b.choose(otherRow)
		b.press("Flow.Stop")
		b.pause(time.Second)
		b.expectBadge("study/S3", "Solving")
		b.expectQuietLog()
	}, pipeEntry(), second, third)
}

func TestSecondSolveOfAStudyHasNoEffect(t *testing.T) {
	solving(t, func(b solverBench) {
		b.untilStop()
		b.press("Flow.Solve")
		b.press("Flow.Solve")
		b.expectStatus("runs now")
		b.choose(otherRow)
		b.press("Flow.Solve")
		b.press("Flow.Solve")
		b.expectStatus("waits")
		b.choose(pipeRow)
		b.press("Flow.Stop")
		b.expectStarts(2)
		b.pause(time.Second)
		b.expectBadge(otherRow, "Solving")
	}, pipeEntry(), named(pipeEntry(), "S2", "Second"))
}

func TestShutdownEndsTheRun(t *testing.T) {
	solving(t, func(b solverBench) {
		b.untilStop()
		b.press("Flow.Solve")
		b.choose(otherRow)
		b.press("Flow.Solve")
		b.flow.Shutdown()
		events := b.runner.Events()
		if last := events[len(events)-1]; !strings.HasPrefix(last, "end ") || b.starts() != 1 {
			t.Errorf("got the events %q, want the end of the last program and no second run", events)
		}
		b.expectSurfaces(false)
		b.expectNoMonitor()
		b.expectQuietLog()

		b.change("simpleFoam", func(s *flowtest.Script) { s.UntilCancel = false })
		again := solverBench{startWith(b.T, b.desk, b.computer), b.runner}
		again.press("Flow.Open")
		again.press("Flow.Solve")
		again.expectOutcome("Complete")
	}, pipeEntry(), named(pipeEntry(), "S2", "Second"))
}

// longestKill is the time that TestKillEndsInAMinute of foamrun permits for the end of a program
// after its limits. The runner of these tests starts no process, so it cannot measure this part.
const longestKill = time.Minute

// The host waits in the deactivation, so each part of the end has a limit. In this run no program
// obeys, the solver has 2 ranks, and the host does not answer when Flow removes its surfaces. The
// limits before each kill, the grace of the last result, and the patience for the host are those of
// the product: 105 s, 195 s, and 20 s. The test fails when one of them changes.
func TestShutdownEndsAlsoWithoutAnAnswerOfTheSolver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, desk, gate := solverComputer(t), deskWithAPart(), make(chan struct{})
		b := solverBench{startBetween(t, desk, gatedHost{desk, wire.MethodDockableWindowsDelete, gate}, c), c.runner}
		b.store(encoded(t, pipeEntry()))
		b.command("Flow.Open")
		for _, program := range []string{"simpleFoam", "reconstructPar"} {
			b.change(program, func(s *flowtest.Script) { s.UntilCancel, s.KillTime = true, longestKill })
		}
		b.press("Flow.Solve")
		begin := time.Now()
		b.flow.Shutdown()
		if waited := time.Since(begin); waited != 5*time.Minute+20*time.Second {
			t.Errorf("got a shutdown of %v, want 5m20s as in its comment and in AGENTS.md", waited)
		}
		if events := b.runner.Events(); !strings.Contains(events[len(events)-1], "end reconstructPar") {
			t.Errorf("got the events %q, want the end of the last program", events)
		}
		close(gate) // the end of the test needs the end of each goroutine
	})
}

func TestNoRuntimeKeepsSetupAvailable(t *testing.T) {
	inTime(t, func(b bench) {
		b.command("Flow.Solve")
		b.expectStatus("No OpenFOAM")
		b.key("value:inlet", "0.5")
		b.pause(time.Second)
		if got := b.inlet().Value; got != 0.5 {
			t.Errorf("got the inlet %g, want the edit", got)
		}
		b.expectQuietLog()
	})
}

// The user can stop a run before the worker read the part.
func TestQuickSolveStopSolve(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, desk, gate := solverComputer(t), deskWithAPart(), make(chan struct{})
		b := solverBench{startBetween(t, desk, gatedHost{desk, wire.MethodBodyFaceGeometry, gate}, c), c.runner}
		b.store(encoded(t, movingEntry()))
		b.command("Flow.Open")
		for _, command := range []string{"Flow.Solve", "Flow.Stop", "Flow.Solve"} {
			if _, err := b.host.Commands().Execute(command); err != nil {
				t.Fatal(err)
			}
			synctest.Wait()
		}
		b.expectBadge(pipeRow, "Waiting")
		close(gate)
		b.rest()
		b.expectStarts(1)
		b.expectOutcome("Complete")
		b.expectQuietLog()
	})
}

func TestStopRemovesARunThatWaits(t *testing.T) {
	solving(t, func(b solverBench) {
		release := b.hold()
		b.press("Flow.Solve")
		b.choose(otherRow)
		b.press("Flow.Solve")
		b.press("Flow.Stop")
		b.expectBadge(otherRow, "Ready")
		release()
		b.expectStarts(1)
		b.pause(time.Second)
		b.expectBadge(pipeRow, "Complete")
	}, pipeEntry(), named(pipeEntry(), "S2", "Second"))
}

// The host reads only the part in front, so the facets would be those of the wrong part.
func TestPartBehindDuringTheReadingDoesNotRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, desk, gate := solverComputer(t), deskWithAPart(), make(chan struct{})
		b := solverBench{startBetween(t, desk, gatedHost{desk, wire.MethodBodyFaceGeometry, gate}, c), c.runner}
		b.store(encoded(t, movingEntry()))
		b.command("Flow.Open")
		if _, err := b.host.Commands().Execute("Flow.Solve"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		desk.AddPart("Wide", widerPipe())
		synctest.Wait()
		close(gate)
		b.rest()
		b.expectStarts(0)
		b.expectStatus("not in front")
		desk.Activate(1)
		b.rest()
		b.expectBadge(pipeRow, "Ready")
	})
}

// The host keeps the surfaces of an add-in that ended, so Flow must remove each one.
func TestEachEndRemovesAllSurfaces(t *testing.T) {
	for name, end := range map[string]func(b solverBench){
		"finish":   func(b solverBench) { b.press("Flow.Finish") },
		"shutdown": func(b solverBench) { b.flow.Shutdown() },
	} {
		t.Run(name, func(t *testing.T) {
			solving(t, func(b solverBench) {
				b.untilStop()
				b.press("Flow.Solve")
				b.press("Flow.AddInlet")
				if shown := b.surfacesOfARun(); !slices.Equal(shown, []string{"flow.monitor", "flow.opening", "flow.marks"}) {
					b.Fatalf("got only %q before the end", shown)
				}
				end(b)
				b.expectSurfaces(false)
				if left := b.surfacesOfARun(); len(left) != 0 {
					b.Errorf("%q stay, want none", left)
				}
				b.expectQuietLog()
			})
		})
	}
}

func (b solverBench) surfacesOfARun() []string {
	var shown []string
	if _, found := b.desk.Window("flow.monitor"); found {
		shown = append(shown, "flow.monitor")
	}
	if _, found := b.desk.TaskPanel("flow.opening"); found {
		shown = append(shown, "flow.opening")
	}
	if _, found := b.desk.Graphics("flow.marks"); found {
		shown = append(shown, "flow.marks")
	}
	return shown
}

func TestShutdownDuringTheReadingStartsNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, desk, gate := solverComputer(t), deskWithAPart(), make(chan struct{})
		b := solverBench{startBetween(t, desk, gatedHost{desk, wire.MethodBodyFaceGeometry, gate}, c), c.runner}
		b.store(encoded(t, movingEntry()))
		b.command("Flow.Open")
		if _, err := b.host.Commands().Execute("Flow.Solve"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		b.flow.Shutdown()
		b.expectSurfaces(false)
		b.expectNoMonitor()
		close(gate)
		synctest.Wait()
		b.expectStarts(0)
		b.expectQuietLog()
	})
}

func TestFailedReadingOfTheFacetsIsTold(t *testing.T) {
	solving(t, func(b solverBench) {
		b.desk.FailNext(wire.MethodBodyFaceGeometry, "no answer")
		b.press("Flow.Solve")
		b.expectStatus("the run cannot start")
		b.expectBadge(pipeRow, "Ready")
		b.press("Flow.Solve")
		b.expectOutcome("Complete")
	}, movingEntry())
}

// The part can change a moment before the Solve, and the session did not read it yet.
func TestSolveLooksAtThePartAgain(t *testing.T) {
	solving(t, func(b solverBench) {
		b.desk.ReplaceGeometry(1, withKeys(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16), "bore", "outer", "new", "end-1"))
		b.press("Flow.Solve")
		b.expectStarts(0)
		if row, _ := b.row("study/S1/opening/L0001"); !row.Selected {
			t.Error("the opening whose face is gone is not selected")
		}
	})
}

func TestDeleteEndsTheRunOfTheStudy(t *testing.T) {
	solving(t, func(b solverBench) {
		b.untilStop()
		b.press("Flow.Solve")
		b.menu(pipeRow, "delete")
		id, asked := b.question()
		if !strings.Contains(asked.Message, "run stops") {
			t.Errorf("got the question %q, want the run in it", asked.Message)
		}
		b.desk.AnswerPrompt(id, "Delete")
		b.rest()
		b.expectNoMonitor()
		if _, err := os.Stat(filepath.Join(b.computer.root, "S1")); !os.IsNotExist(err) {
			t.Errorf("got %v for the case folder, want it removed", err)
		}
		if got := len(b.book().Entries); got != 0 {
			t.Errorf("got %d studies, want none", got)
		}
		b.expectQuietLog()
	})
}

func deskWith(snaps ...string) *hosttest.Desk {
	desk := hosttest.NewDesk()
	for _, name := range snaps {
		desk.AddPart(name, flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
	}
	return desk
}

func TestRunOfOneDocumentWaitsForThatOfAnother(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := solverComputer(t)
		b := solverBench{startWith(t, deskWith("One", "Two"), c), c.runner}
		b.store(encoded(t, named(pipeEntry(), "S2", "Second")))
		b.press("Flow.Open")
		release := b.hold()
		b.press("Flow.Solve")
		b.desk.Activate(1)
		b.rest()
		b.store(encoded(t, pipeEntry()))
		b.pause(time.Second)
		b.press("Flow.Solve")
		b.expectBadge(pipeRow, "Waiting")
		if text := b.monitored("stage").Text; !strings.Contains(text, "waiting") || strings.Contains(text, "Second") {
			t.Errorf("got the text %q, want nothing of the other document", text)
		}
		release()
		b.expectOutcome("Complete")
		b.expectStarts(2)
		b.desk.Activate(2)
		b.pause(time.Second)
		b.expectBadge(panels.StudyRow("S2"), "Complete")
		b.expectQuietLog()
	})
}

// closedRun has a run whose document is closed, and a second document whose study waits.
func closedRun(t *testing.T, test func(b solverBench)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		c := solverComputer(t)
		b := solverBench{startWith(t, deskWith("One", "Two"), c), c.runner}
		b.store(encoded(t, named(pipeEntry(), "S2", "Secret")))
		b.press("Flow.Open")
		b.untilStop()
		b.press("Flow.Solve")
		b.desk.Activate(1)
		b.rest()
		b.store(encoded(t, pipeEntry()))
		b.pause(time.Second)
		b.press("Flow.Solve")
		b.expectBadge(pipeRow, "Waiting")
		if _, shown := findControl(b.inspector(), "stopOther"); shown {
			t.Error("got the button for a run whose document is open")
		}
		b.press("Flow.StopOther")
		b.expectStatus("No run of a closed document")
		b.expectStarts(1)
		b.desk.CloseDocument(2)
		b.rest()
		test(b)
		b.expectQuietLog()
	})
}

// Nobody can open a document again that was never saved, and the run can go on for hours.
func TestRunOfAClosedDocumentCanStop(t *testing.T) {
	closedRun(t, func(b solverBench) {
		if state := b.control("state"); !strings.Contains(state.Text, "closed document") || strings.Contains(state.Text, "Secret") {
			t.Errorf("got the text %q, want the closed document without the name of its study", state.Text)
		}
		if button := b.control("stopOther"); button.CommandID != "Flow.StopOther" {
			t.Errorf("got the button %+v, want the command that stops the other run", button)
		}
		b.press("Flow.StopOther")
		b.pause(time.Second)
		b.expectBadge(pipeRow, "Solving")
		b.expectStarts(2)
		if report, found, err := pipeline.LastReport(b.computer.root, "S2"); !found || err != nil || report.Outcome != pipeline.Stopped {
			t.Errorf("got the report %v (found: %v, %v), want the stopped run in its case folder", report.Outcome, found, err)
		}
		if _, shown := findControl(b.inspector(), "stopOther"); shown {
			t.Error("the button is still there")
		}
	})
}

func TestStopOtherWithoutARun(t *testing.T) {
	solving(t, func(b solverBench) {
		b.press("Flow.StopOther")
		b.expectStatus("No run of a closed document")
		b.expectStarts(0)
	})
}

func threeQueued(t *testing.T, test func(b solverBench)) {
	t.Helper()
	second, third := named(pipeEntry(), "S2", "Second"), named(pipeEntry(), "S3", "Third")
	solving(t, func(b solverBench) {
		b.untilStop()
		b.press("Flow.Solve")
		for _, row := range []string{otherRow, "study/S3"} {
			b.choose(row)
			b.press("Flow.Solve")
			b.expectBadge(row, "Waiting")
		}
		b.pause(time.Second)
		test(b)
		b.expectQuietLog()
	}, pipeEntry(), second, third)
}

func TestQueueOrderChangesNextRun(t *testing.T) {
	threeQueued(t, func(b solverBench) {
		if got := b.monitored("waitingQueue").Text; got != "Waiting: 1. Second, 2. Third" {
			t.Fatalf("got waitingQueue %q, want 'Waiting: 1. Second, 2. Third'", got)
		}
		b.choose("study/S3")
		b.press("Flow.QueueUp")
		if got := b.monitored("waitingQueue").Text; got != "Waiting: 1. Third, 2. Second" {
			t.Fatalf("after QueueUp got %q, want 'Waiting: 1. Third, 2. Second'", got)
		}
		b.press("Flow.QueueDown")
		if got := b.monitored("waitingQueue").Text; got != "Waiting: 1. Second, 2. Third" {
			t.Fatalf("after QueueDown got %q, want 'Waiting: 1. Second, 2. Third'", got)
		}
		b.press("Flow.QueueUp")
		b.choose(pipeRow)
		b.press("Flow.Stop")
		b.pause(time.Second)
		b.expectBadge("study/S3", "Solving")
		b.expectBadge(otherRow, "Waiting")
		if got := b.monitored("waitingQueue").Text; got != "Waiting: 1. Second" {
			t.Errorf("got waitingQueue %q, want 'Waiting: 1. Second'", got)
		}
	})
}

func TestMoveUpAtTopIsNoOp(t *testing.T) {
	threeQueued(t, func(b solverBench) {
		b.choose(otherRow)
		b.press("Flow.QueueUp")
		if got := b.monitored("waitingQueue").Text; got != "Waiting: 1. Second, 2. Third" {
			t.Fatalf("got %q after QueueUp at top, want unchanged", got)
		}
		b.choose("study/S3")
		b.press("Flow.QueueDown")
		if got := b.monitored("waitingQueue").Text; got != "Waiting: 1. Second, 2. Third" {
			t.Fatalf("got %q after QueueDown at bottom, want unchanged", got)
		}
		b.choose(pipeRow)
		b.press("Flow.Stop")
		b.pause(time.Second)
		b.expectBadge(otherRow, "Solving")
	})
}

func TestCancelQueuedStudyRemovesIt(t *testing.T) {
	threeQueued(t, func(b solverBench) {
		b.choose(otherRow)
		b.press("Flow.CancelQueued")
		b.expectBadge(otherRow, "Ready")
		b.press("Flow.CancelQueued")
		b.expectStatus("does not wait")
		b.choose(pipeRow)
		if got := b.monitored("waitingQueue").Text; got != "Waiting: 1. Third" {
			t.Errorf("got waitingQueue %q, want 'Waiting: 1. Third'", got)
		}
		b.press("Flow.Stop")
		b.pause(time.Second)
		b.expectBadge("study/S3", "Solving")
		b.expectBadge(otherRow, "Ready")
		b.expectStarts(2)
	})
}

func TestRunningStudyCannotMoveInQueue(t *testing.T) {
	threeQueued(t, func(b solverBench) {
		b.choose(pipeRow)
		for _, cmd := range []string{"Flow.QueueUp", "Flow.QueueDown", "Flow.CancelQueued"} {
			b.press(cmd)
			b.expectStatus("runs now")
		}
		b.expectBadge(pipeRow, "Solving")
		if got := b.monitored("waitingQueue").Text; got != "Waiting: 1. Second, 2. Third" {
			t.Errorf("got waitingQueue %q, want unchanged order", got)
		}
	})
}
