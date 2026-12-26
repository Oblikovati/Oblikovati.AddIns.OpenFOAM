// SPDX-License-Identifier: GPL-3.0-or-later

//go:build live && linux

package livetest

import (
	"math"
	"slices"
	"testing"
	"time"

	"oblikovati.org/api/types"

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

func TestWallConditions(t *testing.T) {
	d := Open(t)
	entry := d.waterStudy(d.Pipe(10, 16, 100))
	entry.Study.Name = "Rotating bore"
	entry.Study.Conditions[0].Value = study.Quantity{Value: 0.00942478, Unit: "l/min"}
	d.store(entry)
	d.openInView()

	// Start Flow.AddWallCondition, click the inner bore face, and accept the task panel.
	d.execute(panels.CommandAddWallCondition)
	d.look(types.Point{X: -4, Y: 0.1, Z: 0}, types.Point{X: 5, Y: 0.5, Z: 0})
	time.Sleep(viewPause)
	d.Click(720, 450)
	time.Sleep(viewPause)
	d.Mouse(1105, 241, LeftButton) // OK button on the wall condition task panel

	d.WaitFor("the new wall condition in the study", answerLimit, func() bool {
		return slices.ContainsFunc(d.book().Entries[0].Study.Conditions, func(c study.Condition) bool { return c.Kind.IsWall() })
	})
	wall := d.onlyWallCondition()
	t.Logf("created wall condition %q on %s", wall.ID, wall.Patch)

	// Switch the wall condition to Rotating at 1 rad/s using the bore cylinder axis.
	d.setValue("kind:"+wall.ID, "Rotating")
	d.WaitFor("the axis control with the bore cylinder axis", answerLimit, func() bool {
		ctrl, shown := d.control("axis:" + wall.ID)
		return shown && slices.Contains(ctrl.Options, "Axis of "+panels.FaceLabel(wall.Patch))
	})
	d.setValue("value:"+wall.ID, "1")
	d.setValue("axis:"+wall.ID, "Axis of "+panels.FaceLabel(wall.Patch))
	d.WaitFor("the rotating wall condition in the study", answerLimit, func() bool {
		w := d.onlyWallCondition()
		return w.Kind == study.ConditionRotatingWall && w.Value == (study.Quantity{Value: 1, Unit: "rad/s"}) &&
			math.Abs(math.Abs(w.Direction[0])-1) < 1e-6
	})

	d.waitForProgram()
	d.press(panels.CommandSolve)
	d.waitForPressure("Pressure, Rotating bore")
	d.expectCompleteRun()
	d.expectNoContainer()

	// Frame the pipe cleanly with the wall condition selected and take the screenshot.
	d.look(types.Point{X: 3, Y: 4, Z: 19}, types.Point{X: 5, Y: 0, Z: 0})
	time.Sleep(viewPause)
	d.Picture("walls")

	// Verify persistence across Save -> Close -> Open.
	d.SaveCloseOpen()
	d.WaitFor("the reopened rotating wall condition", answerLimit, func() bool {
		entries := d.book().Entries
		return len(entries) == 1 && entries[0].Run != nil && entries[0].Run.Outcome == pipeline.Complete
	})
	reopened := d.onlyWallCondition()
	if reopened.Kind != study.ConditionRotatingWall || reopened.Value != (study.Quantity{Value: 1, Unit: "rad/s"}) {
		t.Errorf("reopened wall condition: got %+v, want rotatingWall 1 rad/s", reopened)
	}
	if math.Abs(math.Abs(reopened.Direction[0])-1) > 1e-6 {
		t.Errorf("reopened wall axis: got origin=%v dir=%v, want pipe bore axis along X", reopened.Origin, reopened.Direction)
	}
}

func (d *Desktop) onlyWallCondition() study.Condition {
	d.t.Helper()
	for _, c := range d.book().Entries[0].Study.Conditions {
		if c.Kind.IsWall() {
			return c
		}
	}
	d.t.Fatalf("no wall condition in %+v", d.book().Entries[0].Study.Conditions)
	return study.Condition{}
}
