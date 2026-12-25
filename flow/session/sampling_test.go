// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/flowtest"
)

// replaceIn changes a text in the files of a case that a pattern names.
func (b solverBench) replaceIn(folder, pattern, old, text string) {
	b.Helper()
	files, err := filepath.Glob(filepath.Join(folder, filepath.FromSlash(pattern)))
	if err != nil || len(files) == 0 {
		b.Fatalf("got the files %q and the error %v for %s, want one or more", files, err, pattern)
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil || !strings.Contains(string(raw), old) {
			b.Fatalf("%s: got the error %v, want a file with %q", file, err, old)
		}
		if err := os.WriteFile(file, []byte(strings.Replace(string(raw), old, text, 1)), 0o600); err != nil {
			b.Fatal(err)
		}
	}
}

// holdSample keeps the program for the pressure in its work until its stop.
func (b solverBench) holdSample() {
	b.change("postProcess", func(s *flowtest.Script) { s.UntilCancel = true })
}

func (b solverBench) freeSample() {
	b.change("postProcess", func(s *flowtest.Script) { s.UntilCancel = false })
}

// sampling is a study whose pressure is on its way.
func sampling(t *testing.T, test func(b solverBench)) {
	t.Helper()
	solving(t, func(b solverBench) {
		b.holdSample()
		b.press("Flow.Solve")
		b.expectOutcome("Complete")
		b.expectResult(false)
		b.expectControl("pressureComes", true)
		b.expectControl("hidePressure", true)
		if b.running() == "" {
			t.Fatal("no program makes the pressure")
		}
		test(b)
	}, pipeEntry(), named(pipeEntry(), "S2", "Second"))
}

// running is a program that started and did not end, or "".
func (b solverBench) running() string {
	open := ""
	for _, event := range b.runner.Events() {
		if line, started := strings.CutPrefix(event, "start "); started {
			open = line
			continue
		}
		open = ""
	}
	return open
}

func TestEndOfASampleLeavesNoProgram(t *testing.T) {
	for name, end := range map[string]struct {
		act, back func(b solverBench)
	}{
		"hide":   {act: func(b solverBench) { b.press("Flow.HideResult") }},
		"finish": {func(b solverBench) { b.press("Flow.Finish") }, func(b solverBench) { b.press("Flow.Open") }},
		"exit":   {func(b solverBench) { b.leaveEnvironment(); b.rest() }, func(b solverBench) { b.press("Flow.Open") }},
		"study":  {func(b solverBench) { b.choose(otherRow) }, func(b solverBench) { b.choose(pipeRow) }},
		"document": {
			func(b solverBench) { b.desk.AddPart("Other", widerPipe()); b.rest() },
			func(b solverBench) { b.desk.Activate(1); b.rest() },
		},
	} {
		t.Run(name, func(t *testing.T) {
			sampling(t, func(b solverBench) {
				b.freeSample()
				end.act(b)
				b.expectResult(false)
				if line := b.running(); line != "" {
					t.Errorf("%q still runs", line)
				}
				if end.back != nil {
					end.back(b)
				}
				b.expectResult(false)
				b.press("Flow.ShowPressure")
				b.expectTitle("Pressure, Pipe")
				b.expectQuietLog()
			})
		})
	}
}

func TestShutdownEndsTheSample(t *testing.T) {
	sampling(t, func(b solverBench) {
		b.flow.Shutdown()
		if line := b.running(); line != "" {
			t.Errorf("%q still runs", line)
		}
		b.expectSurfaces(false)
		b.expectResult(false)
		b.expectQuietLog()
	})
}

func TestCloseEndsTheSample(t *testing.T) {
	sampling(t, func(b solverBench) {
		b.desk.CloseDocument(1)
		b.rest()
		if line := b.running(); line != "" {
			t.Errorf("%q still runs", line)
		}
		b.expectQuietLog()
	})
}

func TestDeleteEndsTheSample(t *testing.T) {
	sampling(t, func(b solverBench) {
		b.menu(pipeRow, "delete")
		id, _ := b.question()
		b.desk.AnswerPrompt(id, "Delete")
		b.rest()
		if _, err := os.Stat(filepath.Join(b.computer.root, "S1")); !os.IsNotExist(err) || b.running() != "" {
			t.Errorf("got the program %q and %v for the case folder, want none", b.running(), err)
		}
		b.expectQuietLog()
	})
}

// A run needs the case folder that the sample uses.
func TestSolveEndsTheSample(t *testing.T) {
	sampling(t, func(b solverBench) {
		b.freeSample()
		b.press("Flow.Solve")
		b.expectStarts(2)
		b.expectTitle("Pressure, Pipe")
		b.expectQuietLog()
	})
}

// The lock of the case can be busy for hours, so nothing waits for it behind a run.
func TestPressureDuringARunIsRefused(t *testing.T) {
	solving(t, func(b solverBench) {
		b.press("Flow.Solve")
		b.press("Flow.HideResult")
		release, samples := b.hold(), b.samples()
		b.press("Flow.Solve")
		b.press("Flow.ShowPressure")
		b.expectStatus("after the end of the run")
		if b.samples() != samples {
			t.Error("a sample waits for the run")
		}
		release()
		b.expectResult(true)
		b.expectQuietLog()
	})
}

func TestSecondShowKeepsTheSample(t *testing.T) {
	sampling(t, func(b solverBench) {
		samples := b.samples()
		b.press("Flow.ShowPressure")
		if got := b.samples(); got != samples {
			t.Errorf("got %d new samples, want the first one to go on", got-samples)
		}
	})
}

func TestResultThatBecomesStaleDuringTheSample(t *testing.T) {
	for name, change := range map[string]func(b solverBench){
		"part":  func(b solverBench) { b.desk.ReplaceGeometry(1, widerPipe()) },
		"study": func(b solverBench) { b.key("value:inlet", "0.02") },
	} {
		t.Run(name, func(t *testing.T) {
			solving(t, func(b solverBench) {
				gate := make(chan struct{})
				b.change("postProcess", func(s *flowtest.Script) { s.AtStart = func(string) { <-gate } })
				b.press("Flow.Solve")
				change(b)
				b.pause(time.Second)
				close(gate)
				b.rest()
				b.expectTitle("Pressure, Pipe, Stale")
				b.expectQuietLog()
			})
		})
	}
}

// The numbers are those of the study at the start of the run, also when the user changed it.
func TestRunOfAStudyThatChangedShowsAStaleResult(t *testing.T) {
	solving(t, func(b solverBench) {
		release := b.hold()
		b.press("Flow.Solve")
		b.key("value:inlet", "0.02")
		b.pause(time.Second)
		release()
		b.expectTitle("Pressure, Pipe, Stale")
		b.expectQuietLog()
	})
}

func TestFailedSampleIsTold(t *testing.T) {
	solving(t, func(b solverBench) {
		b.change("postProcess", func(s *flowtest.Script) { s.Log, s.Exit.Code = wrongPatchLog, 1 })
		b.press("Flow.Solve")
		b.expectOutcome("Complete")
		b.expectStatus("Flow: the pressure cannot be shown: ")
		b.expectResult(false)
		b.expectControl("showPressure", true)
		b.change("postProcess", func(s *flowtest.Script) { s.Log, s.Exit.Code = "End\n\n", 0 })
		b.press("Flow.ShowPressure")
		b.expectResult(true)
	})
}

// The user can change the document while the colors and the legend are on their way. The two
// must go from the wrong document together.
func TestPressureDoesNotStayInTheWrongDocument(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, desk, gate := solverComputer(t), deskWithAPart(), make(chan struct{})
		b := solverBench{startBetween(t, desk, gatedHost{desk, wire.MethodClientGraphicsSetLegend, gate}, c), c.runner}
		b.store(encoded(t, pipeEntry()))
		b.press("Flow.Open")
		if _, err := b.host.Commands().Execute("Flow.Solve"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		other := desk.AddPart("Other", widerPipe())
		close(gate)
		b.rest()
		b.expectResult(false)
		desk.Activate(1)
		b.rest()
		b.expectResult(false)
		desk.Activate(other)
		b.rest()
		b.expectResult(false)
		b.expectQuietLog()
	})
}
