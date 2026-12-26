// SPDX-License-Identifier: GPL-3.0-or-later

//go:build live && linux

package livetest

import (
	"math"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

const (
	// slowFlow is a mean speed of 2 mm/s in the bore of 10 mm, as in the pipe of solvertest.
	slowFlow = "0.00942478"
	// solverDropPa is the pressure drop from the inlet to the outlet in the same pipe without
	// the desktop. TestDefaultMeshIsAccurate in solvertest compares it with OpenFOAM.
	solverDropPa = flowtest.PipeInletPressure * 998.2
	// dropLimit is the limit of solvertest for a value with an analytic solution.
	dropLimit = 0.05
)

// This is the way of a user from an empty part to a number. The mouse gives the two openings and
// starts the run.
func TestFromAPartToAPressureDrop(t *testing.T) {
	d := Open(t)
	d.Pipe(10, 16, 100)
	d.openFlow()
	d.Picture("empty")
	d.execute(panels.CommandNewStudy)
	d.waitForValue("name", "Study 1")
	d.setValue("fluid", "Water")
	d.addInletAndOutlet()
	d.look(types.Point{X: -3, Y: 9, Z: 21}, types.Point{X: 5.5})
	time.Sleep(viewPause)
	d.Picture("openings")
	d.waitForProgram()
	d.press(panels.CommandSolve)
	d.waitForRows(10)
	d.Picture("running")
	d.waitForPressure("Pressure, Study 1")
	d.Picture("result")
	d.expectCompleteRun()
	d.expectDrop(solverDropPa)
	d.expectNoContainer()
	d.selectWalls()
}

// selectWalls is for the picture: the walls of the study get the highlight of the window.
func (d *Desktop) selectWalls() {
	d.t.Helper()
	d.Mouse(121, 322, LeftButton) // the row "Walls"
	time.Sleep(viewPause)
	d.Picture("walls")
}

// addInletAndOutlet clicks the two ends of the pipe. The value of the outlet stays 0 Pa.
func (d *Desktop) addInletAndOutlet() {
	d.t.Helper()
	d.execute(panels.CommandAddInlet)
	d.clickEnd(0, -1)
	d.Picture("inlet")
	d.Mouse(1273, 229, LeftButton) // the field "Volume flow"
	d.Type(slowFlow)
	time.Sleep(viewPause)
	d.Picture("value")
	d.Mouse(1105, 292, LeftButton) // the button "OK"
	d.waitForConditions(1)
	d.execute(panels.CommandAddOutlet)
	d.clickEnd(10, 1)
	d.Picture("outlet")
	d.Mouse(1105, 268, LeftButton) // the panel of an outlet has one row less
	d.waitForConditions(2)
	s := d.book().Entries[0].Study
	inlet, outlet := study.Quantity{Value: 0.00942478, Unit: "l/min"}, study.Quantity{Unit: "Pa"}
	if s.Conditions[0].Value != inlet || s.Conditions[1].Value != outlet || s.Openings[0].FaceKey == s.Openings[1].FaceKey {
		d.t.Errorf("got the openings %+v with the conditions %+v, want %+v at one end and %+v at the other", s.Openings, s.Conditions, inlet, outlet)
	}
}

// expectCompleteRun also compares the program: the document has only the start of its label,
// because the name of an image can be private.
func (d *Desktop) expectCompleteRun() {
	d.t.Helper()
	if outcome, _ := d.control("outcome"); outcome.CalloutSeverity != types.CalloutSuccess || outcome.Title != "Complete" {
		d.t.Errorf("got the outcome %+v, want a success", outcome)
	}
	if run := d.lastRun(); run.Outcome != pipeline.Complete || !strings.HasPrefix(os.Getenv("FLOW_RUNTIME"), run.RuntimeLabel) {
		d.t.Errorf("got the run %+v in the document, want a complete one of FLOW_RUNTIME", run)
	}
}

// expectDrop compares the number in the document, and the first row of the table, which has 3
// digits of it.
func (d *Desktop) expectDrop(wantPa float64) {
	d.t.Helper()
	values := d.lastRun().Values
	i := slices.IndexFunc(values, func(v pipeline.ReportedValue) bool { return v.Name == "pressureDrop" })
	if i < 0 {
		d.t.Fatalf("got the values %+v, expected a pressure drop", values)
	}
	got := values[i].Value
	d.t.Logf("pressure drop %.6g Pa, solvertest has %.6g Pa, difference %+.2f %%", got, wantPa, 100*(got-wantPa)/wantPa)
	if !(math.Abs(got-wantPa) <= dropLimit*wantPa) {
		d.t.Errorf("got the pressure drop %g Pa, want %g Pa within %g %%", got, wantPa, 100*dropLimit)
	}
	row := d.tableRows()[0]
	if shown, unit := d.numberOf(row); row.Key != "pressureDrop" || unit != "Pa" || math.Abs(shown-got) > 0.005*got {
		d.t.Errorf("got the first row %+v, want the pressure drop of %g Pa", row, got)
	}
}

// The second study is not selected, and its row must tell the same as that of the first one.
func TestChangedPartIsStale(t *testing.T) {
	d := Open(t)
	d.solveWithTheButton()
	d.addSolvedCopy("SNEXT")
	time.Sleep(time.Second) // Flow reads the part again after the change of the document
	d.waitForBadges("Complete", "SLIVE", "SNEXT")
	d.expectStates("Complete")
	d.setPipeLength("120 mm")
	d.waitForBadges("Stale", "SLIVE", "SNEXT")
	d.waitForPressure("Pressure, Water at 0.1 l/min, Stale")
	d.expectStates("Stale")
	d.Picture("stale")
	d.Mouse(143, 19, LeftButton) // the button "Undo"
	d.waitForBadges("Complete", "SLIVE", "SNEXT")
	d.waitForPressure("Pressure, Water at 0.1 l/min")
	d.expectStates("Complete")
	d.wantBox([]float64{0, -0.8, -0.8}, []float64{10, 0.8, 0.8})
	d.Picture("fresh")
	d.expectFreshAfterAReversedChange()
}

// expectFreshAfterAReversedChange has no Undo: the kernel makes the part two times again, and its
// facets must be equal to those of the run.
func (d *Desktop) expectFreshAfterAReversedChange() {
	d.t.Helper()
	d.setPipeLength("120 mm")
	d.waitForBadge("Stale")
	d.waitForPressure("Pressure, Water at 0.1 l/min, Stale")
	d.setPipeLength("100 mm")
	d.waitForBadge("Complete")
	d.waitForPressure("Pressure, Water at 0.1 l/min")
	d.expectStates("Complete")
	d.Picture("reversed")
}

func (d *Desktop) tableRows() []wire.TableRow {
	d.t.Helper()
	values, shown := d.control("values")
	if !shown || len(values.TableRows) == 0 {
		d.t.Fatalf("got the table %+v, expected the values of a run", values)
	}
	return values.TableRows
}

// expectStates compares the last column of the table.
func (d *Desktop) expectStates(want string) {
	d.t.Helper()
	for _, row := range d.tableRows() {
		if row.Cells[2] != want {
			d.t.Errorf("got the row %q, want the state %s", row.Cells, want)
		}
	}
}

// The first result is in the view during the second run, so that the deactivation has a legend
// to remove.
func TestDeactivateDuringARun(t *testing.T) {
	d := Open(t)
	d.solveWithTheButton()
	d.setValue("cells", "32") // the solver then needs much more time than the deactivation
	d.press(panels.CommandSolve)
	d.waitForSolverAndLegend()
	d.Picture("running")
	_, err := d.Client().AddIns().Deactivate(addInID)
	d.check("deactivate Flow", err)
	d.expectNothingOfFlow()
	d.Picture("deactivated")
	_, err = d.Client().AddIns().Activate(addInID)
	d.check("activate Flow again", err)
	d.openFlow()
	d.waitForProgram()
	d.press(panels.CommandSolve)
	d.waitForRows(5) // the mesher alone does not prove that the solver works again
	d.Picture("second")
}

func (d *Desktop) waitForSolverAndLegend() {
	d.t.Helper()
	d.WaitFor("the start of the solver", solveLimit, func() bool { return d.badge(panels.StudyRow("SLIVE")) == "Solving" })
	d.waitForRows(5)
	if len(d.containers()) == 0 {
		d.t.Fatal("got no container of the solver, want one that the deactivation ends")
	}
	if _, shown := d.legend(); !shown {
		d.t.Error("got no legend during the second run, want that of the first one")
	}
}

func (d *Desktop) expectNothingOfFlow() {
	d.t.Helper()
	d.expectNoContainer()
	if left := d.surfaces(); len(left) != 0 {
		d.t.Errorf("%q stay after the deactivation, want nothing", left)
	}
	if legend, shown := d.legend(); shown {
		d.t.Errorf("the legend %+v stays after the deactivation, want none", legend)
	}
}

func TestSaveAndOpenKeepsTheValues(t *testing.T) {
	d := Open(t)
	d.solveWithTheButton()
	rows, run := d.tableRows(), d.lastRun()
	before, _ := d.legend()
	d.SaveCloseOpen()
	d.openFlow()
	d.waitForBadge("Complete")
	d.expectCompleteRun()
	if gotRows, gotRun := d.tableRows(), d.lastRun(); !reflect.DeepEqual(gotRows, rows) || !reflect.DeepEqual(gotRun, run) {
		t.Errorf("got the table %+v and the run %+v, want those from before the save, %+v and %+v", gotRows, gotRun, rows, run)
	}
	d.Picture("opened")
	d.execute(panels.CommandShow)
	d.waitForPressure("Pressure, Water at 0.1 l/min")
	if after, _ := d.legend(); !reflect.DeepEqual(after, before) {
		t.Errorf("got the legend %+v, want the one from before the save, %+v", after, before)
	}
	d.Picture("shown")
}
