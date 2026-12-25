// SPDX-License-Identifier: GPL-3.0-or-later

//go:build live && linux

package livetest

import (
	"reflect"
	"testing"
	"time"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
)

// viewPause is for the pictures and the panel of a new opening, which the contract cannot read.
const viewPause = 2 * time.Second

func (d *Desktop) look(eye, target types.Point) {
	d.t.Helper()
	_, err := d.Client().View().SetCamera(wire.SetCameraArgs{Eye: eye, Target: target, Up: types.Vector{Y: 1}, FOV: 0.7})
	d.check("move the camera", err)
}

// clickEnd clicks the ring of the end face at this x, in centimetres, from the outside. The
// host does not read the place in the model of a click, so the ring goes to the center of the
// window.
func (d *Desktop) clickEnd(x, outward float64) {
	d.t.Helper()
	d.look(types.Point{X: x + 9*outward, Y: 3, Z: 5}, types.Point{X: x, Y: 0.65})
	time.Sleep(viewPause)
	d.Click(720, 450)
	time.Sleep(viewPause)
}

func TestPickBothEnds(t *testing.T) {
	d := Open(t)
	d.Pipe(10, 16, 100)
	d.execute("Flow.NewStudy")
	d.waitForValue("name", "Study 1")
	d.setValue("fluid", "Water")
	d.execute("Flow.AddInlet")
	d.clickEnd(0, -1)
	d.Picture("inlet")
	d.Mouse(1273, 229, LeftButton) // the field "Volume flow"
	d.Type("0.1")
	time.Sleep(viewPause)
	d.Picture("value")
	d.Mouse(1105, 292, LeftButton) // the button "OK"
	d.waitForConditions(1)
	d.execute("Flow.AddOutlet")
	d.clickEnd(10, 1)
	d.Picture("outlet")
	d.Mouse(1105, 268, LeftButton) // the panel of an outlet has one row less
	d.waitForConditions(2)
	s := d.book().Entries[0].Study
	if s.Conditions[0].Value != (study.Quantity{Value: 0.1, Unit: "l/min"}) || s.Openings[0].FaceKey == s.Openings[1].FaceKey {
		t.Errorf("got the openings %+v with the conditions %+v, want 0.1 l/min at one end and an outlet at the other", s.Openings, s.Conditions)
	}
	d.WaitFor("a study with nothing missing", answerLimit, func() bool {
		state, _ := d.control("state")
		return d.badge(panels.StudyRow(s.ID)) == "Ready" && state.Text == "The study has all that a run needs."
	})
	d.look(types.Point{X: -3, Y: 9, Z: 21}, types.Point{X: 5.5})
	time.Sleep(viewPause)
	d.Picture("openings")
	d.Mouse(121, 322, LeftButton) // the row "Walls"
	time.Sleep(viewPause)
	d.Picture("walls")
}

// The button of the inspector starts the tool. Escape ends it, and the end of the workbench
// removes the marks.
func TestEscapeEndsTheTool(t *testing.T) {
	d := Open(t)
	d.pipeWithWater()
	before := d.book()
	d.Mouse(1187, 858, LeftButton) // the button "Add inlet"
	d.clickEnd(0, -1)
	d.Picture("taken")
	d.xdotool("key", "Escape")
	time.Sleep(viewPause)
	d.Picture("escape")
	if !reflect.DeepEqual(d.book(), before) {
		t.Errorf("got the studies %+v after Escape, want %+v", d.book(), before)
	}
	d.execute("Flow.Finish")
	d.WaitFor("the closed workbench", answerLimit, d.isClosed)
	time.Sleep(viewPause)
	d.Picture("finished")
}

func (d *Desktop) waitForConditions(count int) {
	d.t.Helper()
	d.WaitFor("the new opening in the study", answerLimit, func() bool { return len(d.book().Entries[0].Study.Conditions) == count })
}
