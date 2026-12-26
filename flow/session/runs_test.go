// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/studybook"
)

const (
	pipeRow  = "study/S1"
	otherRow = "study/S2"
)

// solverBench is a bench on a computer with OpenFOAM, whose programs are scripts.
type solverBench struct {
	bench
	runner *flowtest.ScriptedRunner
}

// solverComputer has 2 ranks for the pipe: 4 cores without the 2 for the desktop.
func solverComputer(t *testing.T) *computer {
	c := &computer{files: map[string]string{}, root: t.TempDir(), runner: flowtest.PipeRunner(2)}
	c.install("2606")
	return c
}

// solving opens the workbench with studies. The clock goes on only when all work waits.
func solving(t *testing.T, test func(b solverBench), entries ...studybook.Entry) {
	t.Helper()
	if len(entries) == 0 {
		entries = []studybook.Entry{pipeEntry()}
	}
	synctest.Test(t, func(t *testing.T) {
		c := solverComputer(t)
		b := solverBench{startWith(t, deskWithAPart(), c), c.runner}
		b.store(encoded(t, entries...))
		b.command("Flow.Open")
		test(b)
	})
}

// change replaces the script of one program.
func (b solverBench) change(program string, edit func(*flowtest.Script)) {
	script := b.runner.Scripts[program]
	edit(&script)
	b.runner.Scripts[program] = script
}

// hold keeps the solver in its run until the call of the result.
func (b solverBench) hold() (release func()) {
	gate := make(chan struct{})
	b.change("simpleFoam", func(s *flowtest.Script) { s.AtStart = func(string) { <-gate } })
	return func() {
		b.change("simpleFoam", func(s *flowtest.Script) { s.AtStart = nil })
		close(gate)
		b.rest()
	}
}

// untilStop makes a solver that goes on until the user stops it.
func (b solverBench) untilStop() {
	b.change("simpleFoam", func(s *flowtest.Script) { s.UntilCancel = true })
}

// rest waits until each goroutine waits for the clock or for the test.
func (b solverBench) rest() {
	synctest.Wait()
	b.flow.Settle()
	synctest.Wait()
}

func (b solverBench) press(command string) {
	b.Helper()
	b.command(command)
	b.rest()
}

func (b solverBench) choose(row string) {
	b.desk.SelectNode("flow.tree", row)
	b.rest()
}

// starts is the number of runs that began, because each run makes its mesh one time.
func (b solverBench) starts() int {
	return len(slices.DeleteFunc(b.runner.Commands(), func(c string) bool { return c != "blockMesh" }))
}

func (b solverBench) expectStarts(want int) {
	b.Helper()
	if got := b.starts(); got != want {
		b.Errorf("got %d runs that began, want %d", got, want)
	}
}

// expectOutcome waits first, because the end of a run changes the document, and Flow then checks
// the part again.
func (b solverBench) expectOutcome(want string) {
	b.Helper()
	b.pause(time.Second)
	b.expectBadge(pipeRow, want)
	if title := b.control("outcome").Title; title != want {
		b.Errorf("got the outcome %q, want %q", title, want)
	}
}

// savedRun is the run of the first study in the document.
func (b solverBench) savedRun() studybook.RunSummary {
	b.Helper()
	run := b.book().Entries[0].Run
	if run == nil {
		b.Fatal("the study has no run in the document")
	}
	return *run
}

func (b solverBench) expectNoMonitor() {
	b.Helper()
	if _, shown := b.desk.Window("flow.monitor"); shown {
		b.Error("the monitor is in the desktop, want none")
	}
}

// The estimate of the mesher for this pipe is 4 times the final mesh, and it gave 10 ranks
// (review of pull request 1).
func TestSolveUsesTheRanksOfTheFinalMesh(t *testing.T) {
	solving(t, func(b solverBench) {
		b.computer.cores = 16
		b.change("decomposePar", func(s *flowtest.Script) { s.Log = "Decomposing mesh\n\nEnd\n" })
		b.change("reconstructPar", func(s *flowtest.Script) { s.Log = "Reconstructing fields\n\nEnd\n" })
		b.press("Flow.Solve")
		b.expectOutcome("Complete")
		if !slices.Contains(b.runner.Commands(), "mpirun -np 2 simpleFoam -parallel") {
			t.Errorf("got the commands %q, want 2 ranks on 16 cores for 23124 cells", b.runner.Commands())
		}
		b.expectLine("Decomposing mesh", 0)
		b.expectLine("Reconstructing fields", 0)
	})
}

func TestSolveGivesThePressureDrop(t *testing.T) {
	solving(t, func(b solverBench) {
		b.press("Flow.Solve")
		b.expectOutcome("Complete")
		if got := b.control("values").TableRows[0].Cells; !slices.Equal(got, []string{"Pressure drop", "0.069 Pa", "Complete"}) {
			t.Errorf("got the first row %q, want the pressure drop with its unit", got)
		}
		if severity := b.control("outcome").CalloutSeverity; severity != types.CalloutSuccess {
			t.Errorf("got the severity %v, want a success", severity)
		}
		if run := b.savedRun(); run.Outcome != pipeline.Complete || run.Version.API != 2606 || len(run.Values) == 0 {
			t.Errorf("got the run %+v in the document, want its summary", run)
		}
		if !slices.Contains(b.runner.Commands(), "mpirun -np 2 simpleFoam -parallel") {
			t.Errorf("got the commands %q, want 2 ranks on 4 cores", b.runner.Commands())
		}
		b.expectQuietLog()
	})
}

// A study from the workbench has only its openings. The run needs an ID for each wall, and must
// not make its own result stale with them.
func TestRunNamesTheWalls(t *testing.T) {
	entry := pipeEntry()
	entry.Study.Faces, entry.Study.NextFace = nil, 0
	entry.Study.BindFace("a face from before a change of the part")
	solving(t, func(b solverBench) {
		b.press("Flow.Solve")
		b.expectOutcome("Complete")
		after := b.book().Entries[0].Study
		if len(after.Faces) != 4 || after.Faces[0].Patch != "F0002" || after.NextFace != 5 {
			t.Errorf("got the walls %+v and the counter %d, want an unused ID for each of the 4 faces", after.Faces, after.NextFace)
		}
		b.press("Flow.Finish")
		b.press("Flow.Open")
		b.expectBadge(pipeRow, "Complete")
		b.expectQuietLog()
	}, entry)
}

func TestRunKeepsItsFacets(t *testing.T) {
	solving(t, func(b solverBench) {
		before := freshRun(t, b.desk, pipeEntry()).Run.Fingerprint
		release := b.hold()
		b.press("Flow.Solve")
		b.desk.ReplaceGeometry(1, widerPipe())
		b.pause(time.Second)
		release()
		if run := b.savedRun(); run.Outcome != pipeline.Complete || run.Fingerprint != before {
			t.Errorf("got the run %+v, want the fingerprint %s of its start", run, before)
		}
		b.pause(time.Second)
		b.expectBadge(pipeRow, "Stale")
	})
}

// The digest is that of the start, so an edit during the run also makes the result stale.
func TestRunKeepsItsStudy(t *testing.T) {
	solving(t, func(b solverBench) {
		release := b.hold()
		b.press("Flow.Solve")
		b.key("value:inlet", "0.02")
		b.pause(time.Second)
		release()
		if run := b.savedRun(); run.StudyDigest != pipeEntry().Study.Digest() {
			t.Error("the result has not the digest of the study at the start")
		}
		b.expectBadge(pipeRow, "Stale")
		if got := b.inlet().Value; got != 0.02 {
			t.Errorf("got the inlet %g, want the edit of the user", got)
		}
	})
}

func TestResultGoesToItsOwnDocument(t *testing.T) {
	solving(t, func(b solverBench) {
		release := b.hold()
		b.press("Flow.Solve")
		b.desk.AddPart("Other", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
		b.rest()
		b.expectNoMonitor()
		b.store(encoded(t, named(pipeEntry(), "S1", "Copy")))
		b.pause(time.Second)
		b.expectBadge(pipeRow, "Ready")
		release()
		b.expectBadge(pipeRow, "Ready")
		if b.book().Entries[0].Run != nil {
			t.Error("the other document has the result")
		}
		b.desk.Activate(1)
		b.rest()
		b.expectOutcome("Complete")
		if name := b.book().Entries[0].Study.Name; name != "Pipe" || b.savedRun().Outcome != pipeline.Complete {
			t.Errorf("got the study %q, want the result in the first document", name)
		}
		b.expectQuietLog()
	})
}

func TestDocumentClosedDuringARun(t *testing.T) {
	solving(t, func(b solverBench) {
		release := b.hold()
		b.press("Flow.Solve")
		b.desk.CloseDocument(1)
		b.rest()
		release()
		b.expectStatus("closed")
		if _, found, err := pipeline.LastReport(b.computer.root, "S1"); !found || err != nil {
			t.Errorf("got a report: %v, %v; want it in the case folder", found, err)
		}
		b.desk.AddPart("Pipe", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
		b.store(encoded(t, pipeEntry()))
		b.press("Flow.Open")
		b.expectBadge(pipeRow, "Ready")
		if offer := b.control("found"); !strings.Contains(offer.Text, "Complete") {
			t.Errorf("got the offer %+v, want the outcome", offer)
		}
		b.press("Flow.UseFoundResult")
		b.expectOutcome("Complete")
		if _, again := findControl(b.inspector(), "found"); again {
			t.Error("the offer is still there")
		}
		b.expectQuietLog()
	})
}

// A book from before the unit of the pressure has the same result as the report on this computer.
func TestResultWithoutItsUnitIsNotOfferedAgain(t *testing.T) {
	solving(t, func(b solverBench) {
		b.press("Flow.Solve")
		b.expectOutcome("Complete")
		older := b.book().Entries[0]
		if older.Run.PressureUnit == "" {
			t.Fatal("the run has no unit, want one to remove")
		}
		older.Run.PressureUnit = ""
		b.store(encoded(t, older))
		b.press("Flow.Finish")
		b.press("Flow.Open")
		b.expectOutcome("Complete")
		if offer, offered := findControl(b.inspector(), "found"); offered {
			t.Errorf("got the offer %+v for the result of the document", offer)
		}
		older.Run.Reason = "a different result"
		b.store(encoded(t, older))
		b.press("Flow.Finish")
		b.press("Flow.Open")
		b.pause(time.Second)
		b.control("found")
	})
}

func (b bench) inspector() []wire.PanelControlSpec {
	window, _ := b.desk.Window("flow.inspector")
	return window.Controls
}

// The user can also open the document again before the end of the run.
func TestDocumentOpenedAgainDuringARun(t *testing.T) {
	solving(t, func(b solverBench) {
		release := b.hold()
		b.press("Flow.Solve")
		b.desk.CloseDocument(1)
		b.desk.AddPart("Pipe", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
		b.store(encoded(t, pipeEntry()))
		b.press("Flow.Open")
		release()
		b.pause(time.Second)
		b.control("found")
	})
}

func TestResultOfADifferentStudyIsNotOffered(t *testing.T) {
	solving(t, func(b solverBench) {
		b.press("Flow.Solve")
		changed := pipeEntry()
		changed.Study.Stop.MaxIterations = 77
		b.store(encoded(t, changed))
		b.press("Flow.Finish")
		b.press("Flow.Open")
		if _, offered := findControl(b.inspector(), "found"); offered {
			t.Error("got an offer for a study with different values")
		}
		b.press("Flow.UseFoundResult")
		b.expectStatus("not there")
	})
}

func TestStopKeepsResults(t *testing.T) {
	solving(t, func(b solverBench) {
		b.untilStop()
		b.press("Flow.Solve")
		b.expectButton("Flow.Stop")
		b.press("Flow.Stop")
		b.expectOutcome("Stopped")
		if cells := b.control("values").TableRows[0].Cells; cells[1] != "0.069 Pa" || cells[2] != "Stopped" {
			t.Errorf("got the row %q, want the last value with its outcome", cells)
		}
		if text := b.control("outcome").Text; !strings.Contains(text, "not final") {
			t.Errorf("got the text %q, want what the stop means for the values", text)
		}
		b.expectButton("Flow.Solve")
		b.press("Flow.Stop")
		b.expectStatus("No run")
		b.expectQuietLog()
	})
}

func (b bench) expectButton(command string) {
	b.Helper()
	window, _ := b.desk.Window("flow.inspector")
	if !slices.Contains(window.HeaderCommandIDs, command) {
		b.Errorf("got the buttons %q, want %s", window.HeaderCommandIDs, command)
	}
}

const wrongPatchLog = "--> FOAM FATAL IO ERROR: (openfoam-2606)\nUnknown patchField type flowRate\n\n" +
	"file: 0/U/boundaryField/L0001 at line 40.\n\n    From somewhere\n\nFOAM exiting\n"

func TestFailureNamesTheCondition(t *testing.T) {
	solving(t, func(b solverBench) {
		b.change("decomposePar", func(s *flowtest.Script) { s.Log, s.Exit.Code = wrongPatchLog, 1 })
		b.press("Flow.Solve")
		b.expectOutcome("Failed")
		outcome := b.control("outcome")
		if outcome.CalloutSeverity != types.CalloutError || outcome.Text == "" {
			t.Errorf("got the callout %+v, want an error with its reason", outcome)
		}
		if cause := b.control("cause"); cause.Text != "Select Inlet 1" {
			t.Errorf("got the button %+v, want the inlet", cause)
		}
		b.press("Flow.ShowCause")
		if row, _ := b.row("study/S1/opening/L0001"); !row.Selected {
			t.Error("the button did not select the inlet")
		}
		if strings.Contains(b.stored(), "patchField") {
			t.Error("the document has a text of the log")
		}
		b.expectLine("Unknown patchField type flowRate", types.SeverityError)
		b.expectQuietLog()
	})
}

func (b solverBench) expectLine(text string, severity types.MessageSeverity) {
	b.Helper()
	lines := b.monitored("log").LogLines
	if !slices.ContainsFunc(lines, func(l wire.LogLineSpec) bool { return l.Text == text && l.Severity == severity }) {
		b.Errorf("got the log %+v, want the line %q with the severity %v", lines, text, severity)
	}
}

func (b solverBench) monitored(id string) wire.PanelControlSpec {
	b.Helper()
	window, _ := b.desk.Window("flow.monitor")
	found, ok := findControl(window.Controls, id)
	if !ok {
		b.Fatalf("the monitor has no control %q", id)
	}
	return found
}

func TestCauseNeedsARun(t *testing.T) {
	solving(t, func(b solverBench) {
		b.press("Flow.ShowCause")
		b.expectStatus("names no part")
	})
}

func TestWarningsAreVisible(t *testing.T) {
	solving(t, func(b solverBench) {
		b.change("snappyHexMesh", func(s *flowtest.Script) { s.Log = flowtest.LayerLog(1, 30) })
		b.press("Flow.Solve")
		b.expectOutcome("Complete")
		if warnings := b.control("warnings"); !strings.Contains(warnings.Text, "1 of 3 layers") || warnings.CalloutSeverity != types.CalloutWarning {
			t.Errorf("got the warnings %+v, want the layers", warnings)
		}
	})
}

func TestResultWaitsForTheEndOfTheTyping(t *testing.T) {
	solving(t, func(b solverBench) {
		release := b.hold()
		b.press("Flow.Solve")
		b.key("value:inlet", "0.0")
		sets := count(b.desk.Calls(), wire.MethodDockableWindowsSet)
		release()
		if got := count(b.desk.Calls(), wire.MethodDockableWindowsSet); got != sets {
			t.Error("the inspector changed while the user types")
		}
		b.key("value:inlet", "0.02")
		b.pause(time.Second)
		if b.savedRun().Outcome != pipeline.Complete || b.inlet().Value != 0.02 {
			t.Errorf("got %+v, want the result and the value", b.book().Entries[0])
		}
	})
}

func TestRunGoesOnAfterFinish(t *testing.T) {
	solving(t, func(b solverBench) {
		release := b.hold()
		b.press("Flow.Solve")
		b.press("Flow.Finish")
		b.expectNoMonitor()
		b.pause(3 * time.Second)
		b.expectNoMonitor()
		b.press("Flow.Open")
		b.expectBadge(pipeRow, "Solving")
		b.monitored("stop")
		b.press("Flow.Finish")
		release()
		b.expectSurfaces(false)
		b.press("Flow.Open")
		b.expectOutcome("Complete")
		b.expectQuietLog()
	})
}

func TestStoreThatCannotOpenIsTold(t *testing.T) {
	solving(t, func(b solverBench) {
		b.computer.root = "" // no store
		b.press("Flow.Solve")
		b.expectStatus("cannot run")
		b.expectBadge(pipeRow, "Ready")
		b.expectLine("Flow: no store", types.SeverityInfo)
	})
}
