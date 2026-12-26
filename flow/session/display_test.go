// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

// legend is the only one of the active document.
func (b bench) legend() wire.ViewportLegendSpec {
	b.Helper()
	legends := b.desk.Legends()
	if len(legends) != 1 {
		b.Fatalf("got %d legends, want 1", len(legends))
	}
	return legends[0]
}

func (b bench) expectTitle(want string) {
	b.Helper()
	b.pause(time.Second) // Flow checks the part again after a run
	if got := strings.Join(strings.Fields(b.legend().Title), " "); got != want {
		b.Errorf("got the title %q of the legend, want %q", got, want)
	}
}

func (b bench) expectControl(id string, want bool) {
	b.Helper()
	if _, shown := findControl(b.inspector(), id); shown != want {
		b.Errorf("got the control %q in the inspector: %v, want %v", id, shown, want)
	}
}

// samples is the number of the programs that made a pressure.
func (b solverBench) samples() int {
	return len(slices.DeleteFunc(b.runner.Commands(), func(c string) bool { return !strings.Contains(c, "postProcess") }))
}

// solvedPressure is a study whose pressure is in the view after its run.
func solvedPressure(t *testing.T, test func(b solverBench)) {
	t.Helper()
	solving(t, func(b solverBench) {
		b.press("Flow.Solve")
		b.expectResult(true)
		test(b)
	}, pipeEntry(), named(pipeEntry(), "S2", "Second"))
}

func TestRunOpensThePressure(t *testing.T) {
	solving(t, func(b solverBench) {
		b.expectControl("showPressure", false)
		b.press("Flow.Solve")
		b.expectResult(true)
		b.expectTitle("Pressure, Pipe")
		legend := b.legend()
		if density := pipeEntry().Study.Fluid.DensityKgM3; legend.Unit != "Pa" || legend.Min != 0 || math.Abs(legend.Max-flowtest.PipeInletPressure*density) > 1e-9 {
			t.Errorf("got the legend from %g to %g %s, want the pressure at the inlet in Pa", legend.Min, legend.Max, legend.Unit)
		}
		b.expectControl("hidePressure", true)
		b.expectControl("showPressure", false)
		b.expectQuietLog()
	})
}

// The numbers of the display and of the table come from one rule and have one reference.
func TestPressureAgreesWithTheTable(t *testing.T) {
	entry := pipeEntry()
	entry.Study.Conditions[1].Value = study.Quantity{Value: 2, Unit: "kPa"}
	solving(t, func(b solverBench) {
		b.press("Flow.Solve")
		legend, inlet := b.legend(), 0.0
		for _, v := range b.savedRun().Values {
			if v.Name == "meanPressure.L0001" {
				inlet = v.Value
			}
		}
		if legend.Unit != "kPa" || legend.Min != 0 || math.Abs(1000*(2+legend.Max)-inlet) > 1e-9 || inlet <= 2000 {
			t.Errorf("got the legend from %g to %g %s above 2 kPa, want 0 to the %g Pa of the table", legend.Min, legend.Max, legend.Unit, inlet)
		}
		b.expectTitle("Pressure minus 2 kPa, Pipe")
	}, entry)
}

// The two stand beside each other, also after a change of the unit (review of pull request 1).
func TestTableHasTheUnitOfTheLegend(t *testing.T) {
	entry := pipeEntry()
	entry.Study.Conditions[1].Value = study.Quantity{Value: 2, Unit: "bar"}
	solving(t, func(b solverBench) {
		b.press("Flow.Solve")
		b.expectUnits("bar", "2 bar")
		if run := b.savedRun(); run.PressureUnit != "bar" || run.Values[0].Unit != "Pa" {
			t.Errorf("got the run %+v, want values in Pa that the user sees in bar", run)
		}
		b.key("unit:outlet", "psi")
		b.pause(time.Second)
		b.expectUnits("bar", "2 bar")
	}, entry)
}

// expectUnits compares the legend with the pressure at the outlet in the table.
func (b solverBench) expectUnits(unit, outlet string) {
	b.Helper()
	i := slices.IndexFunc(b.control("values").TableRows, func(r wire.TableRow) bool { return r.Key == "meanPressure.L0002" })
	if i < 0 {
		b.Fatal("the table has no pressure at the outlet")
	}
	if cells := b.control("values").TableRows[i].Cells; b.legend().Unit != unit || cells[1] != outlet {
		b.Errorf("got the legend in %s and the row %q, want %s and %s", b.legend().Unit, cells, unit, outlet)
	}
}

func TestLegendHasTheOutcomeOfTheRun(t *testing.T) {
	solving(t, func(b solverBench) {
		b.change("simpleFoam", func(s *flowtest.Script) { s.Log = flowtest.SolverLog(false) })
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe, Not converged")
		b.change("simpleFoam", func(s *flowtest.Script) { s.Log, s.UntilCancel = flowtest.SolverLog(true), true })
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe, Not converged") // the old picture stays until the new one is there
		b.press("Flow.Stop")
		b.expectTitle("Pressure, Pipe, Stopped")
	})
}

func TestHideRemovesTheLegend(t *testing.T) {
	solvedPressure(t, func(b solverBench) {
		b.press("Flow.HideResult")
		b.expectResult(false)
		b.expectControl("showPressure", true)
		b.pause(time.Second)
		b.expectResult(false)
		b.press("Flow.ShowPressure")
		b.expectResult(true)
		b.expectQuietLog()
	})
}

// The colors belong to the run, and only the words about them change.
func TestStalePressureKeepsItsColors(t *testing.T) {
	solvedPressure(t, func(b solverBench) {
		before, _ := b.desk.Graphics("flow.result")
		samples := b.samples()
		b.desk.ReplaceGeometry(1, widerPipe())
		b.pause(time.Second)
		b.expectTitle("Pressure, Pipe, Stale")
		if after, _ := b.desk.Graphics("flow.result"); len(after.Nodes) != 1 || !slices.Equal(after.Nodes[0].Primitives[0].Scalars, before.Nodes[0].Primitives[0].Scalars) {
			t.Error("the colors changed with the part")
		}
		if b.samples() != samples {
			t.Error("a program started for the new title")
		}
		b.press("Flow.HideResult")
		b.press("Flow.ShowPressure")
		b.expectTitle("Pressure, Pipe, Stale")
		b.expectQuietLog()
	})
}

func TestOnlyTheLegendIsSentAgain(t *testing.T) {
	solvedPressure(t, func(b solverBench) {
		sent := count(b.desk.Calls(), wire.MethodClientGraphicsSet)
		b.key("name", "Bore")
		b.pause(time.Second)
		b.expectTitle("Pressure, Bore")
		if got := count(b.desk.Calls(), wire.MethodClientGraphicsSet); got != sent {
			t.Errorf("got %d new groups for a new name, want none", got-sent)
		}
	})
}

// The density and the reference of a changed study would give wrong pressures.
func TestPressureOfAChangedStudyIsRefused(t *testing.T) {
	solvedPressure(t, func(b solverBench) {
		b.key("value:inlet", "0.02")
		b.pause(time.Second)
		b.expectTitle("Pressure, Pipe, Stale")
		b.press("Flow.HideResult")
		samples := b.samples()
		b.press("Flow.ShowPressure")
		b.expectResult(false)
		b.expectStatus("The study changed after its last run. Solve it again")
		if b.samples() != samples {
			t.Error("a program started for a changed study")
		}
		b.expectQuietLog()
	})
}

func TestPressureNeedsAResult(t *testing.T) {
	solving(t, func(b solverBench) {
		b.press("Flow.ShowPressure")
		b.expectStatus("has no result")
		b.change("checkMesh", func(s *flowtest.Script) { s.Log = "" })
		b.press("Flow.Solve")
		b.expectOutcome("Failed")
		b.expectResult(false)
		b.expectControl("showPressure", false)
		b.press("Flow.ShowPressure")
		b.expectStatus("Failed")
		b.expectResult(false)
	})
}

// The fields are gone, for example after the user removed the case folder.
func TestPressureNeedsTheFilesOfTheRun(t *testing.T) {
	solvedPressure(t, func(b solverBench) {
		b.press("Flow.HideResult")
		store, err := pipeline.OpenStore(b.computer.root)
		if err == nil {
			err = store.RemoveCase("S1")
		}
		if err != nil {
			t.Fatal(err)
		}
		b.press("Flow.ShowPressure")
		b.expectStatus("not on this computer")
		b.expectResult(false)
		b.expectControl("showPressure", true)
	})
}

// A copy of a file has a study with the same ID, so the two documents share a case folder. The
// result of the other part must not get the name of this study.
func TestPressureOfTheCopyIsNotShown(t *testing.T) {
	solvedPressure(t, func(b solverBench) {
		b.desk.AddPart("Wide", widerPipe())
		b.rest()
		b.store(encoded(t, pipeEntry()))
		b.pause(time.Second)
		b.press("Flow.Solve")
		b.expectResult(true)
		b.desk.Activate(1)
		b.rest()
		b.press("Flow.ShowPressure")
		b.expectStatus("not on this computer")
		b.expectResult(false)
	})
}

func TestFailedRunTakesTheOldPressureAway(t *testing.T) {
	solvedPressure(t, func(b solverBench) {
		b.change("checkMesh", func(s *flowtest.Script) { s.Log = "" })
		b.press("Flow.Solve")
		b.expectOutcome("Failed")
		b.expectResult(false)
	})
}

func TestStopWithoutFieldsShowsNothing(t *testing.T) {
	solving(t, func(b solverBench) {
		b.change("snappyHexMesh", func(s *flowtest.Script) { s.UntilCancel = true })
		b.press("Flow.Solve")
		b.press("Flow.Stop")
		b.expectOutcome("Stopped")
		b.expectResult(false)
		b.expectQuietLog()
	})
}

// The picture is only for the study that the user looks at.
func TestDifferentStudyTakesThePressureAway(t *testing.T) {
	solvedPressure(t, func(b solverBench) {
		b.choose(otherRow)
		b.expectResult(false)
		b.choose(pipeRow)
		b.expectResult(false)
		b.press("Flow.ShowPressure")
		b.expectTitle("Pressure, Pipe")
		release := b.hold()
		b.choose(otherRow)
		b.press("Flow.Solve")
		b.choose(pipeRow)
		release()
		b.expectResult(false) // the result of the other study opens nothing here
		b.expectQuietLog()
	})
}

// The host changes only the document in front, so the picture of the document behind goes when
// it comes back.
func TestDifferentDocumentTakesThePressureAway(t *testing.T) {
	for name, finish := range map[string]bool{"in the workbench": false, "after the end of the workbench": true} {
		t.Run(name, func(t *testing.T) {
			solvedPressure(t, func(b solverBench) {
				b.desk.AddPart("Other", widerPipe())
				b.rest()
				b.expectResult(false)
				if finish {
					b.press("Flow.Finish")
				}
				b.desk.Activate(1)
				b.rest()
				b.expectResult(false)
				b.expectQuietLog()
			})
		})
	}
}

func TestEachEndRemovesThePressure(t *testing.T) {
	for name, end := range map[string]func(b solverBench){
		"finish":   func(b solverBench) { b.press("Flow.Finish") },
		"shutdown": func(b solverBench) { b.flow.Shutdown() },
		"exit":     func(b solverBench) { b.leaveEnvironment(); b.rest() },
		"delete": func(b solverBench) {
			b.menu(pipeRow, "delete")
			id, _ := b.question()
			b.desk.AnswerPrompt(id, "Delete")
			b.rest()
		},
	} {
		t.Run(name, func(t *testing.T) {
			solvedPressure(t, func(b solverBench) {
				end(b)
				b.expectResult(false)
				b.expectQuietLog()
			})
		})
	}
}

func TestFinishAndOpenShowNoOldPressure(t *testing.T) {
	solvedPressure(t, func(b solverBench) {
		b.press("Flow.Finish")
		b.press("Flow.Open")
		b.expectResult(false)
		b.expectOutcome("Complete")
		b.press("Flow.ShowPressure")
		b.expectTitle("Pressure, Pipe")
	})
}

// JSON has no such number, and the host would refuse the complete call.
func TestPressureThatIsNoNumberIsTold(t *testing.T) {
	solving(t, func(b solverBench) {
		b.change("postProcess", func(s *flowtest.Script) {
			*s = flowtest.Script{Log: "End\n\n", BeforeEnd: func(folder string) { b.writeWalls(folder, "nan") }}
		})
		b.press("Flow.Solve")
		b.expectResult(false)
		b.expectStatus("Flow: the pressure cannot be shown: ")
		b.expectOutcome("Complete")
		b.expectControl("showPressure", true)
	})
}

// writeWalls writes the result of each request with a text before its first pressure.
func (b solverBench) writeWalls(folder, first string) {
	flowtest.SampleScript(nil, nil, []string{"walls"}).BeforeEnd(folder)
	b.replaceIn(folder, casegen.SampledPatchPath(casegen.File{Path: "system/flowSample_*"}, "87", "walls"), "'ascii'>6.9", "'ascii'>"+first+" ")
}
