// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"maps"
	"strings"
	"testing"
	"time"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

const newerBook = `{"format":2,"studies":[]}`

// One host call that fails at the end of a long run must not cost the user the result.
func TestResultSurvivesAFailedReading(t *testing.T) {
	solving(t, func(b solverBench) {
		release := b.hold()
		b.press("Flow.Solve")
		b.desk.FailNext(wire.MethodDocumentsListInterests, "no answer")
		release()
		b.expectStatus("the result cannot be shown: ")
		b.choose(pipeRow)
		b.expectOutcome("Complete")
		if run := b.savedRun(); run.Outcome != pipeline.Complete {
			t.Errorf("got the run %+v in the document, want the result", run)
		}
	})
}

// Only the solver knows the flow through an inlet with a pressure. The ID of its condition has
// the ID of the opening in it (review of pull request 1).
func TestTurbulentPressureInletIsNamed(t *testing.T) {
	entry := pipeEntry()
	entry.Study.Conditions[0] = study.Condition{ID: "C-L0001", Kind: study.ConditionTotalPressureInlet, Patch: "L0001", Value: study.Quantity{Value: 20, Unit: "Pa"}}
	solving(t, func(b solverBench) {
		flow := 2500.0 / 20 * flowtest.PipeFlow
		b.change("simpleFoam", func(s *flowtest.Script) {
			maps.Copy(s.Files, flowtest.OpeningFiles("L0001", 0.01, -flow))
			maps.Copy(s.Files, flowtest.OpeningFiles("L0002", 0, flow))
		})
		b.press("Flow.Solve")
		b.expectOutcome("Failed")
		if text := b.control("outcome").Text; !strings.HasPrefix(text, "Inlet 1 gives Reynolds number 2") {
			t.Errorf("got the reason %q, want the name of the opening", text)
		}
		lines := b.monitored("log").LogLines
		if last := lines[len(lines)-1].Text; !strings.HasPrefix(last, "Flow: Inlet 1 gives Reynolds number 2") {
			t.Errorf("got the last line %q in the monitor, want the name of the opening", last)
		}
	}, entry)
}

// Before the start, only the engine sees that this wall would push fluid through itself.
func TestRefusedRunNamesTheThingsOfTheUser(t *testing.T) {
	entry := pipeEntry()
	entry.Study.Conditions = append(entry.Study.Conditions, study.Condition{
		ID: "C-F0001", Kind: study.ConditionMovingWall, Patch: "F0001", Value: study.Quantity{Value: 1, Unit: "m/s"}, Direction: [3]float64{0, 1, 0},
	})
	solving(t, func(b solverBench) {
		b.press("Flow.Solve")
		b.expectStatus("expected none: the condition of face 1 moves face 1 in the direction")
	}, entry)
}

// The run is good also when the desktop refuses to show it.
func TestFailedShowIsNoFailedRun(t *testing.T) {
	solving(t, func(b solverBench) {
		release := b.hold()
		b.press("Flow.Solve")
		for range 20 { // also for the stages after the solver
			b.desk.FailNext(wire.MethodBrowserSetPane, "no answer")
		}
		release()
		b.expectStatus("the studies cannot be shown: ")
		if text := b.log.String(); strings.Contains(text, "the study cannot run") {
			t.Errorf("got the log %s, want no fault of the run", text)
		}
		if run := b.savedRun(); run.Outcome != pipeline.Complete {
			t.Errorf("got the run %+v in the document, want the result", run)
		}
	})
}

func TestResultSurvivesAFailedSave(t *testing.T) {
	solving(t, func(b solverBench) {
		release := b.hold()
		b.press("Flow.Solve")
		b.desk.FailNext(wire.MethodDocumentsAddInterest, "the document is busy")
		release()
		b.expectStatus("the result cannot be shown: ")
		b.expectOutcome("Complete")
		b.choose(pipeRow)
		if run := b.savedRun(); run.Outcome != pipeline.Complete {
			t.Errorf("got the run %+v in the document, want the result", run)
		}
	})
}

// A different program can write a newer book during the run, and an undo removes it again.
func TestResultWaitsForALockedBook(t *testing.T) {
	solving(t, func(b solverBench) {
		release := b.hold()
		b.press("Flow.Solve")
		b.store(newerBook)
		b.pause(time.Second)
		release()
		b.expectStatus("Flow keeps the result on this computer")
		if b.stored() != newerBook {
			t.Errorf("got the text %s, want the newer book without a change", b.stored())
		}
		b.store(encoded(t, pipeEntry()))
		b.pause(time.Second)
		b.expectOutcome("Complete")
		if run := b.savedRun(); run.Outcome != pipeline.Complete {
			t.Errorf("got the run %+v in the document, want the result", run)
		}
	})
}

// A run shows its progress each second, and each time Flow tries to write the result that waits.
func TestResultThatWaitsIsToldOneTime(t *testing.T) {
	solving(t, func(b solverBench) {
		b.untilStop()
		b.press("Flow.Solve")
		b.choose(otherRow)
		b.press("Flow.Solve")
		b.choose(pipeRow)
		for range 100 {
			b.desk.FailNext(wire.MethodDocumentsAddInterest, "the document is busy")
		}
		b.press("Flow.Stop")
		b.pause(5 * time.Second)
		if got := strings.Count(b.log.String(), "the result cannot be shown"); got != 1 {
			t.Errorf("got %d messages without a command of the user, want 1", got)
		}
		b.press("Flow.ShowCause")
		b.press("Flow.Stop") // the messages of these commands stay
		b.expectStatus("No run")
		b.press("Flow.Open")
		b.expectStatus("the result cannot be shown: ")
	}, pipeEntry(), named(pipeEntry(), "S2", "Second"))
}

func TestCloseTellsOfAResultThatWaits(t *testing.T) {
	solving(t, func(b solverBench) {
		release := b.hold()
		b.press("Flow.Solve")
		b.desk.AddPart("Other", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
		b.rest()
		release()
		b.desk.CloseDocument(1)
		b.rest()
		b.expectStatus("its document is closed. Flow keeps the result on this computer.")
		b.expectQuietLog()
	})
}

// The facets of a run replace the reading, but the result on this computer is for the same part.
func TestStopOfAWaitingRunKeepsTheOffer(t *testing.T) {
	second := named(pipeEntry(), "S2", "Second")
	solving(t, func(b solverBench) {
		b.press("Flow.Solve")
		b.store(encoded(t, pipeEntry(), second)) // the document has no result any more
		b.pause(time.Second)
		b.control("found")
		b.untilStop()
		b.choose(otherRow)
		b.press("Flow.Solve")
		b.choose(pipeRow)
		b.press("Flow.Solve")
		b.expectBadge(pipeRow, "Waiting")
		b.press("Flow.Stop")
		b.expectBadge(pipeRow, "Ready")
		b.control("found")
		b.expectQuietLog()
	}, pipeEntry(), second)
}
