// SPDX-License-Identifier: GPL-3.0-or-later

//go:build live && linux

package livetest

import (
	"math"
	"strconv"
	"testing"
	"time"

	"oblikovati.org/api/types"

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

func TestDomainPreviewAndInsidePoint(t *testing.T) {
	d := Open(t)
	entry := d.waterStudy(d.Pipe(10, 16, 100))
	entry.Study.Name = "Domain preview"
	entry.Study.Conditions[0].Value = study.Quantity{Value: 0.00942478, Unit: "l/min"}
	d.store(entry)
	d.openInView()

	// Preview domain and verify flow.preview graphics and inside point controls appear.
	d.execute(panels.CommandPreviewDomain)
	d.WaitFor("the flow.preview graphics", answerLimit, func() bool {
		return d.hasGraphics(picture.PreviewClient)
	})
	d.WaitFor("the inside point controls", answerLimit, func() bool {
		x, shown := d.control(panels.ControlInsideX)
		return shown && x.Value != ""
	})
	xCtrl, _ := d.control(panels.ControlInsideX)
	startXMM, err := strconv.ParseFloat(xCtrl.Value, 64)
	if err != nil {
		t.Fatalf("parse automatic Inside X %q: %v", xCtrl.Value, err)
	}
	t.Logf("automatic inside point X = %.2f mm", startXMM)

	// Frame the pipe cleanly with both opening labels visible and capture domain-preview.png.
	d.look(types.Point{X: 5, Y: 4, Z: 22}, types.Point{X: 5, Y: 0, Z: 0})
	time.Sleep(viewPause)
	d.Picture("domain-preview")

	// Aim perpendicular to the pipe axis directly at the inside-point handle so a horizontal
	// drag moves the free 3D handle along +X down the bore centerline.
	xCm := startXMM / 10
	d.look(types.Point{X: xCm, Y: 0, Z: 14}, types.Point{X: xCm, Y: 0, Z: 0})
	time.Sleep(viewPause)
	d.drag(720, 450, 900, 450)
	d.WaitFor("the dragged inside point in the study", answerLimit, func() bool {
		pt := d.book().Entries[0].Study.InsidePointM
		return pt != nil && pt[0]*1000 > startXMM+5
	})
	moved := *d.book().Entries[0].Study.InsidePointM
	t.Logf("dragged inside point to (%.2f, %.2f, %.2f) mm", moved[0]*1000, moved[1]*1000, moved[2]*1000)
	d.look(types.Point{X: 5, Y: 4, Z: 22}, types.Point{X: 5, Y: 0, Z: 0})
	time.Sleep(viewPause)
	d.Picture("domain-preview-moved")

	// Verify persistence across Save -> Close -> Open.
	d.SaveCloseOpen()
	d.WaitFor("the reopened custom inside point", answerLimit, func() bool {
		entries := d.book().Entries
		return len(entries) == 1 && entries[0].Study.InsidePointM != nil
	})
	reopened := *d.book().Entries[0].Study.InsidePointM
	for i := range 3 {
		if math.Abs(reopened[i]-moved[i]) > 1e-6 {
			t.Errorf("reopened InsidePointM[%d]=%g, want %g", i, reopened[i], moved[i])
		}
	}

	// Solve using the moved custom inside point and verify Complete outcome.
	d.waitForProgram()
	d.press(panels.CommandSolve)
	d.waitForPressure("Pressure, Domain preview")
	d.expectCompleteRun()
	if run := d.lastRun(); run.Outcome != pipeline.Complete {
		t.Errorf("got run outcome %s, want Complete", run.Outcome)
	}
	d.expectNoContainer()
}
