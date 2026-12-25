// SPDX-License-Identifier: GPL-3.0-or-later

//go:build live && linux

package livetest

import (
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/picture"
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
	d.pipeWithWater()
	d.waitForProgram()
	d.look(types.Point{X: -3, Y: 9, Z: 21}, types.Point{X: 5.5})
	d.press(panels.CommandSolve)
	d.waitForPressure("Pressure, Water at 0.1 l/min")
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
	d.setPipeLength("120 mm")
	d.waitForPressure("Pressure, Water at 0.1 l/min, Stale")
	d.Picture("stale")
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

// expectPressureOfTheTable compares the largest pressure on the wall, which is at the inlet, with
// the mean over the inlet in the inspector.
func (d *Desktop) expectPressureOfTheTable() {
	d.t.Helper()
	legend, _ := d.legend()
	values, _ := d.control("values")
	for _, row := range values.TableRows {
		if row.Key != "meanPressure.L0001" {
			continue
		}
		text, unit, _ := strings.Cut(row.Cells[1], " ")
		mean, err := strconv.ParseFloat(text, 64)
		d.check("read the pressure at the inlet", err)
		d.t.Logf("legend %+v, table %s", legend, row.Cells[1])
		if unit != legend.Unit || math.Abs(legend.Max-mean) > 0.15*mean {
			d.t.Errorf("got at most %g %s in the view, want almost the %s of the table", legend.Max, legend.Unit, row.Cells[1])
		}
		return
	}
	d.t.Errorf("got the rows %+v, expected the pressure at the inlet", values.TableRows)
}
