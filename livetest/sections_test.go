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

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
)

const (
	// pipePeakSpeedMS is the Poiseuille centerline speed for 2 mm/s mean velocity in a 10 mm pipe.
	pipePeakSpeedMS = 0.004
	speedLimit      = 0.05
)

func (d *Desktop) drag(fromX, fromY, toX, toY int) {
	d.t.Helper()
	d.focus()
	midX, midY := (fromX+toX)/2, (fromY+toY)/2
	d.xdotool("mousemove", "--window", d.window, strconv.Itoa(fromX), strconv.Itoa(fromY))
	d.xdotool("mousedown", strconv.Itoa(int(LeftButton)))
	d.xdotool("mousemove", "--window", d.window, strconv.Itoa(midX), strconv.Itoa(midY))
	d.xdotool("mousemove", "--window", d.window, strconv.Itoa(toX), strconv.Itoa(toY))
	d.xdotool("mouseup", strconv.Itoa(int(LeftButton)))
}

func (d *Desktop) expectVelocityPeak(phase string) {
	d.t.Helper()
	legend, shown := d.legend()
	if !shown || !strings.HasPrefix(legend.Title, "Velocity") || legend.Unit != "m/s" {
		d.t.Fatalf("%s: got legend %+v (shown=%v), want Velocity in m/s", phase, legend, shown)
	}
	diff := math.Abs(legend.Max-pipePeakSpeedMS) / pipePeakSpeedMS
	d.t.Logf("%s: legend %q max=%.6g %s (want %.6g m/s, diff=%.2f%%)", phase, legend.Title, legend.Max, legend.Unit, pipePeakSpeedMS, 100*diff)
	if diff > speedLimit {
		d.t.Errorf("%s: got largest velocity %g m/s, want %g m/s within 5%%", phase, legend.Max, pipePeakSpeedMS)
	}
}

func TestDragASection(t *testing.T) {
	d := Open(t)
	entry := d.waterStudy(d.Pipe(10, 16, 100))
	entry.Study.Name = "Water at 2 mm/s"
	entry.Study.Conditions[0].Value = study.Quantity{Value: 0.00942478, Unit: "l/min"}
	d.store(entry)
	d.solveInView("Pressure, Water at 2 mm/s")

	d.execute(panels.CommandAddSection)
	d.WaitFor("the new section in the book", answerLimit, func() bool {
		return len(d.book().Entries[0].Views.Sections) == 1
	})
	d.setValue(panels.ControlQuantity, "Velocity")
	d.waitForPressure("Velocity, Water at 2 mm/s")

	// Aim the camera directly at the handle at (5, 0, 0) cm so it projects to the viewport center (720, 450).
	d.look(types.Point{X: 3, Y: 5, Z: 16}, types.Point{X: 5, Y: 0, Z: 0})
	time.Sleep(viewPause)
	d.expectVelocityPeak("initial section")
	d.Picture("section")

	beforeX := d.book().Entries[0].Views.Sections[0].AtM[0]
	d.expectShortPause("drag section", func() {
		d.drag(720, 450, 820, 450)
		d.WaitFor("the moved section in the book", solveLimit, func() bool {
			secs := d.book().Entries[0].Views.Sections
			return len(secs) == 1 && math.Abs(secs[0].AtM[0]-beforeX) > 0.005
		})
	})
	time.Sleep(viewPause)
	afterX := d.book().Entries[0].Views.Sections[0].AtM[0]
	t.Logf("section moved along X from %.1f mm to %.1f mm", beforeX*1000, afterX*1000)
	d.expectVelocityPeak("moved section")
	d.Picture("section-moved")
	d.expectNoContainer()
}

func TestStreamlines(t *testing.T) {
	d := Open(t)
	entry := d.waterStudy(d.Pipe(10, 16, 100))
	entry.Study.Name = "Water at 2 mm/s"
	entry.Study.Conditions[0].Value = study.Quantity{Value: 0.00942478, Unit: "l/min"}
	d.store(entry)
	d.solveInView("Pressure, Water at 2 mm/s")

	// Add a section at the middle and switch to Velocity so the section is visible.
	d.execute(panels.CommandAddSection)
	d.WaitFor("the new section in the book", answerLimit, func() bool {
		return len(d.book().Entries[0].Views.Sections) == 1
	})
	d.setValue(panels.ControlQuantity, "Velocity")
	d.waitForPressure("Velocity, Water at 2 mm/s")

	// Zoom onto the circular section at (5, 0, 0) cm so it fills the viewport center (720, 450).
	d.look(types.Point{X: 7.5, Y: 0.2, Z: 2.5}, types.Point{X: 5, Y: 0, Z: 0})
	time.Sleep(viewPause)

	// Start interactive streamline picking, click two points across the section for a line, and press OK.
	d.execute(panels.CommandAddStreamPoint)
	time.Sleep(viewPause)
	d.Click(720, 350)
	time.Sleep(viewPause)
	d.Click(720, 530)
	time.Sleep(viewPause)
	d.Mouse(1105, 248, LeftButton) // OK button on the 2-point stream task panel

	d.WaitFor("the new streamline set in the book", solveLimit, func() bool {
		return len(d.book().Entries[0].Views.Streams) == 1
	})
	stream := d.book().Entries[0].Views.Streams[0]
	t.Logf("stream created: name=%q points=%v count=%d", stream.Name, stream.PointsM, stream.Count)
	if len(stream.PointsM) != 2 || stream.Count != 20 {
		t.Errorf("got stream %+v, want 2-point line with Count=20", stream)
	}

	// Frame the pipe at a 3/4 angle so both the section and the streamlines are clearly visible.
	d.look(types.Point{X: 1, Y: 4, Z: 15}, types.Point{X: 5, Y: 0, Z: 0})
	time.Sleep(viewPause)
	d.expectVelocityPeak("streamlines")
	d.Picture("streamlines")
	d.expectNoContainer()
}
