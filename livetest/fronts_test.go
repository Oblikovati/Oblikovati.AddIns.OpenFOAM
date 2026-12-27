// SPDX-License-Identifier: GPL-3.0-or-later

//go:build live && linux

package livetest

import (
	"math"
	"strings"
	"testing"
	"time"

	"oblikovati.org/api/types"

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
)

const (
	chamberM   = 0.040 // the chamber goes from the origin to here, and then the port begins
	textInPart = "does not calculate the flow there"
)

// steppedPart has a chamber of 20 mm and a port of 10 mm behind it.
func (d *Desktop) steppedPart() {
	d.t.Helper()
	d.Pipe(10, 30, 100)
	d.widen(20, 1000*chamberM)
}

// clickAlong moves the camera and clicks the middle of the window. The places are in
// centimetres.
func (d *Desktop) clickAlong(eye, target types.Point) {
	d.t.Helper()
	d.look(eye, target)
	time.Sleep(viewPause)
	d.Click(720, 450)
	time.Sleep(viewPause)
}

// A click on the wall of the port gives its outer end, because the other end is in the part. A
// click on the step gives the inner end with a warning, and the run is permitted.
func TestPortIntoAChamberIsTold(t *testing.T) {
	d := Open(t)
	d.steppedPart()
	d.openFlow()
	d.execute(panels.CommandNewStudy)
	d.waitForValue("name", "Study 1")
	d.setValue("fluid", "Water")
	d.addPortInlet()
	d.addStepOutlet()
	d.waitForProgram()
	d.waitForWarningsInTheTree()
	d.look(types.Point{X: -3, Y: 9, Z: 21}, types.Point{X: 5.5})
	time.Sleep(viewPause)
	d.Picture("tree")
	d.press(panels.CommandSolve)
	d.waitForPressure("Pressure, Study 1")
	d.expectWarningOfTheResult()
	d.Picture("result")
	d.expectNoContainer()
}

func (d *Desktop) addPortInlet() {
	d.t.Helper()
	d.execute(panels.CommandAddInlet)
	d.clickAlong(types.Point{X: 12, Y: 0.2}, types.Point{X: 7, Y: -0.5})
	d.Picture("inlet")
	d.Mouse(1273, 229, LeftButton) // the field "Volume flow"
	d.Type(slowFlow)
	time.Sleep(viewPause)
	d.Picture("value")
	d.Mouse(1105, 305, LeftButton) // the button "OK", below the row of the two ends
	d.waitForConditions(1)
	d.expectOpeningAt(0, 0.100)
}

func (d *Desktop) addStepOutlet() {
	d.t.Helper()
	d.execute(panels.CommandAddOutlet)
	d.clickAlong(types.Point{X: -6, Y: 0.75}, types.Point{X: 4, Y: 0.75})
	d.Picture("panel")
	d.Mouse(1105, 371, LeftButton) // the button "OK", below the warning and condition dropdown
	d.waitForConditions(2)
	d.expectOpeningAt(1, chamberM)
}

func (d *Desktop) expectOpeningAt(number int, x float64) {
	d.t.Helper()
	if w := d.book().Entries[0].Study.Openings[number].Witness; w == nil || math.Abs(w.CenterM[0]-x) > 1e-6 {
		d.t.Fatalf("got the witness %+v of opening %d, expected its center at x = %g m", w, number, x)
	}
}

func (d *Desktop) waitForWarningsInTheTree() {
	d.t.Helper()
	id := d.book().Entries[0].Study.ID
	d.WaitFor("the warning at the outlet", answerLimit, func() bool { return d.badge(panels.OpeningRow(id, "L0002")) == "1 warning" })
	if got := d.badge(panels.OpeningRow(id, "L0001")); got != "Ready" {
		d.t.Errorf("got the badge %q at the inlet, want Ready", got)
	}
	if notice, _ := d.control("notice.L0002"); !strings.Contains(notice.Text, textInPart) {
		d.t.Errorf("got the text %q at the outlet in the inspector, want the warning", notice.Text)
	}
}

func (d *Desktop) expectWarningOfTheResult() {
	d.t.Helper()
	if run := d.lastRun(); run.Outcome != pipeline.Complete || len(run.Warnings) == 0 || !strings.Contains(run.Warnings[0], textInPart) {
		d.t.Errorf("got the run %+v, want a complete one with the warning", run)
	}
	if shown, _ := d.control("warnings"); !strings.Contains(shown.Text, "The space in front of Outlet 1") {
		d.t.Errorf("got the warnings %q in the inspector, want that of the outlet", shown.Text)
	}
}
