// SPDX-License-Identifier: GPL-3.0-or-later

//go:build live && linux

package livetest

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

// legend is that of Flow in the active document, and false without one.
func (d *Desktop) legend() (wire.ViewportLegendSpec, bool) {
	d.t.Helper()
	listed, err := d.Client().Graphics().Legends()
	d.check("list the legends", err)
	for _, legend := range listed.Legends {
		if legend.ID == picture.ResultLegend {
			return legend, true
		}
	}
	return wire.ViewportLegendSpec{}, false
}

func (d *Desktop) waitForPressure(words string) {
	d.t.Helper()
	d.WaitFor("the pressure with the title "+words, solveLimit, func() bool {
		legend, shown := d.legend()
		return shown && strings.Join(strings.Fields(legend.Title), " ") == words
	})
	time.Sleep(viewPause)
}

func (d *Desktop) waitForNoPressure() {
	d.t.Helper()
	d.WaitFor("a view without the pressure", answerLimit, func() bool { _, shown := d.legend(); return !shown })
	time.Sleep(viewPause)
}

func (d *Desktop) solveWithTheButton() {
	d.t.Helper()
	d.store(d.waterStudy(d.Pipe(10, 16, 100)))
	d.solveInView("Pressure, Water at 0.1 l/min")
}

// pressBelowTheOutcome clicks the button that shows or hides the pressure.
func (d *Desktop) pressBelowTheOutcome() {
	d.t.Helper()
	d.Mouse(1200, 324, LeftButton)
}

func TestPressureOnTheWalls(t *testing.T) {
	d := Open(t)
	d.solveWithTheButton()
	d.Picture("solved")
	d.expectPressureOfTheTable()
	d.expectNoContainer()
	d.pressBelowTheOutcome()
	d.waitForNoPressure()
	d.Picture("hidden")
	d.pressBelowTheOutcome()
	d.waitForPressure("Pressure, Water at 0.1 l/min")
	d.Picture("shown")
	d.Mouse(1193, 189, LeftButton) // the button "Finish Flow"
	d.WaitFor("the closed workbench", answerLimit, d.isClosed)
	d.waitForNoPressure()
	d.Picture("finished")
	d.expectNoContainer()
}

// Finish ends the program of the sample, and the next start must work.
func TestFinishDuringASample(t *testing.T) {
	d := Open(t)
	d.solveWithTheButton()
	d.pressBelowTheOutcome()
	d.waitForNoPressure()
	d.pressBelowTheOutcome()
	d.waitForContainer()
	d.execute(panels.CommandFinish)
	d.WaitFor("the end of the container", stopLimit, func() bool { return len(d.containers()) == 0 })
	d.waitForNoPressure()
	d.openFlow()
	d.waitForBadge("Complete")
	if _, shown := d.legend(); shown {
		t.Error("got the pressure after a new start, want it only after the command")
	}
	d.execute(panels.CommandShow)
	d.waitForPressure("Pressure, Water at 0.1 l/min")
	d.Picture("again")
	d.expectNoContainer()
}

func TestPressureStaysOutOfOtherDocuments(t *testing.T) {
	d := Open(t)
	d.solveWithTheButton()
	first := d.activeDocument()
	d.Pipe(20, 26, 80)
	d.waitForNoPressure()
	d.Picture("other")
	_, err := d.Client().Documents().Activate(first)
	d.check("activate the first document", err)
	d.waitForNoPressure()
	d.Picture("back")
	d.expectNoContainer()
}

// The throat of 6 mm goes into a bore of 10 mm. The flow gets slower there, so the pressure behind
// the step is below that of the outlet, and the colors have two directions.
func TestColorsOnBothSidesOfTheReference(t *testing.T) {
	d := Open(t)
	d.Pipe(6, 16, 100)
	d.widen(10, 60)
	d.store(d.studyBetween(d.onlyBody(), 0.1, 0))
	d.solveInView("Pressure, Water at 0.1 l/min")
	d.Picture("bothSides")
	legend, _ := d.legend()
	if legend.MinValue == nil || legend.PeakValue == nil {
		t.Fatalf("got the legend %+v, want the smallest and the largest value", legend)
	}
	t.Logf("%s from %g to %g Pa, values from %g to %g Pa", legend.MapperName, legend.Min, legend.Max, *legend.MinValue, *legend.PeakValue)
	if legend.MapperName != types.ColormapCoolWarm || legend.Min != -legend.Max || *legend.MinValue >= 0 || *legend.PeakValue <= 0 {
		t.Errorf("got the legend %+v, want two directions around 0 Pa", legend)
	}
}

// The pressure changes by 1 Pa, and the outlet has the pressure of the air.
func TestPressureWithALargeReference(t *testing.T) {
	d := Open(t)
	entry := d.waterStudy(d.Pipe(10, 16, 100))
	entry.Study.Conditions[1].Value.Value = 101325
	d.store(entry)
	d.solveInView("Pressure minus 101325 Pa, Water at 0.1 l/min")
	d.Picture("largeReference")
	legend, _ := d.legend()
	t.Logf("legend from %g to %g %s", legend.Min, legend.Max, legend.Unit)
	if legend.Min < 0 || legend.Max > 2 {
		t.Errorf("got the legend from %g to %g Pa, want the differences of approximately 1 Pa", legend.Min, legend.Max)
	}
	var pressures []string
	for _, row := range d.tableRows() {
		if strings.HasPrefix(row.Key, "meanPressure.") {
			pressures = append(pressures, row.Cells[1])
		}
	}
	if want := []string{"101326 Pa", "101325 Pa"}; !slices.Equal(pressures, want) {
		t.Errorf("got the pressures %q in the table, want %q", pressures, want)
	}
}

// A person who works in bar reads the same unit in the table and in the legend, and the two ends of
// the pipe do not have one number.
func TestPressuresInBar(t *testing.T) {
	d := Open(t)
	entry := d.waterStudy(d.Pipe(10, 16, 100))
	entry.Study.Conditions[1].Value = study.Quantity{Value: 1.01325, Unit: "bar"}
	d.store(entry)
	d.solveInView("Pressure minus 1.01325 bar, Water at 0.1 l/min")
	d.Picture("bar")
	shown := map[string]string{}
	for _, row := range d.tableRows() {
		shown[row.Key] = row.Cells[1]
	}
	if shown["meanPressure.L0001"] != "1.01326 bar" || shown["meanPressure.L0002"] != "1.01325 bar" || !strings.HasSuffix(shown["pressureDrop"], "e-6 bar") {
		t.Errorf("got the values %q, want 1.01326 bar, 1.01325 bar, and a drop of approximately 1e-5 bar", shown)
	}
	if legend, _ := d.legend(); legend.Unit != "bar" {
		t.Errorf("got the unit %q in the legend, want bar", legend.Unit)
	}
	d.expectRanksOfTheMesh()
}

// expectRanksOfTheMesh compares the ranks of the solver with the cells that the mesher made.
func (d *Desktop) expectRanksOfTheMesh() {
	d.t.Helper()
	report, found, err := pipeline.LastReport(d.path("data", "oblikovati-flow", "cases"), "SLIVE")
	d.check("read the report of the case", err)
	if want := pipeline.DefaultRanks(pipeline.PhysicalCores(), report.Mesh.Cells); !found || report.Ranks != want {
		d.t.Errorf("got %d ranks for %d cells, found: %v, want %d", report.Ranks, report.Mesh.Cells, found, want)
	}
	d.t.Logf("%d ranks for %d cells", report.Ranks, report.Mesh.Cells)
}

// The solver finds the flow of a pressure inlet, so only its result can show that the flow is not
// laminar. The user knows the opening by the name in the tree, and no ID of it.
func TestFlowAboveTheLimitNamesTheOpening(t *testing.T) {
	d := Open(t)
	entry := d.waterStudy(d.Pipe(10, 16, 100))
	entry.Study.Name = "Water at 100 Pa"
	entry.Study.Conditions[0].Kind, entry.Study.Conditions[0].Value = study.ConditionTotalPressureInlet, study.Quantity{Value: 100, Unit: "Pa"}
	d.store(entry)
	d.openInView()
	d.press(panels.CommandSolve)
	d.WaitFor("the end of the run", solveLimit, func() bool { _, shown := d.control("cause"); return shown })
	time.Sleep(viewPause)
	d.Picture("turbulent")
	outcome, _ := d.control("outcome")
	t.Logf("%s: %s", outcome.Title, outcome.Text)
	if !strings.Contains(outcome.Text, "Inlet 1") || strings.Contains(outcome.Text, "condition") || strings.Contains(outcome.Text, "L0001") {
		t.Errorf("got the text %q, want the name of the opening and no ID", outcome.Text)
	}
	if cause, _ := d.control("cause"); cause.Text != "Select Inlet 1" {
		t.Errorf("got the button %q, want the one that selects the inlet", cause.Text)
	}
	d.Mouse(1197, 337, LeftButton) // the button "Select Inlet 1" below the reason
	d.WaitFor("the selected inlet", answerLimit, func() bool { return d.selectedRow() == panels.OpeningRow("SLIVE", "L0001") })
	time.Sleep(viewPause)
	d.Picture("cause")
	d.expectNoContainer()
}

// solveInView solves the study of the document in front, and waits for the pressure with this
// title.
func (d *Desktop) solveInView(title string) {
	d.t.Helper()
	d.openInView()
	d.press(panels.CommandSolve)
	d.waitForPressure(title)
}

// openInView opens the workbench on a study that is ready, with the complete pipe in the view.
func (d *Desktop) openInView() {
	d.t.Helper()
	d.openFlow()
	d.waitForProgram()
	d.look(types.Point{X: -3, Y: 9, Z: 21}, types.Point{X: 5.5})
}

// expectPressureOfTheTable compares the largest pressure on the wall, which is at the inlet, with
// the mean over the inlet in the inspector.
func (d *Desktop) expectPressureOfTheTable() {
	d.t.Helper()
	legend, _ := d.legend()
	rows := d.tableRows()
	i := slices.IndexFunc(rows, func(row wire.TableRow) bool { return row.Key == "meanPressure.L0001" })
	if i < 0 {
		d.t.Fatalf("got the rows %+v, expected the pressure at the inlet", rows)
	}
	mean, unit := d.numberOf(rows[i])
	d.t.Logf("legend %+v, table %s", legend, rows[i].Cells[1])
	if unit != legend.Unit || math.Abs(legend.Max-mean) > 0.15*mean {
		d.t.Errorf("got at most %g %s in the view, want almost the %s of the table", legend.Max, legend.Unit, rows[i].Cells[1])
	}
}

// numberOf reads the value of a row, for example "0.989 Pa".
func (d *Desktop) numberOf(row wire.TableRow) (number float64, unit string) {
	d.t.Helper()
	text, unit, _ := strings.Cut(row.Cells[1], " ")
	number, err := strconv.ParseFloat(text, 64)
	d.check("read the value of "+row.Cells[0], err)
	return number, unit
}
