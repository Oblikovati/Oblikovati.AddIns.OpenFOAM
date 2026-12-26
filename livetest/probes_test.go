// SPDX-License-Identifier: GPL-3.0-or-later

//go:build live && linux

package livetest

import (
	"math"
	"slices"
	"testing"
	"time"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

func (d *Desktop) findViewValue(name string) (pipeline.ReportedValue, bool) {
	d.t.Helper()
	run := d.book().Entries[0].Run
	if run == nil {
		return pipeline.ReportedValue{}, false
	}
	i := slices.IndexFunc(run.ViewValues, func(v pipeline.ReportedValue) bool { return v.Name == name })
	if i < 0 {
		return pipeline.ReportedValue{}, false
	}
	return run.ViewValues[i], true
}

func (d *Desktop) expectProbeRow(key, wantState string) wire.TableRow {
	d.t.Helper()
	rows := d.tableRows()
	i := slices.IndexFunc(rows, func(r wire.TableRow) bool { return r.Key == key })
	if i < 0 {
		d.t.Fatalf("got table rows %+v, want probe row %q", rows, key)
	}
	if rows[i].Cells[2] != wantState {
		d.t.Errorf("probe row %q: got state %q, want %q", key, rows[i].Cells[2], wantState)
	}
	return rows[i]
}

func TestReadAValue(t *testing.T) {
	d := Open(t)
	entry := d.waterStudy(d.Pipe(10, 16, 100))
	entry.Study.Name = "Water at 2 mm/s"
	entry.Study.Conditions[0].Value = study.Quantity{Value: 0.00942478, Unit: "l/min"}
	d.store(entry)
	d.solveInView("Pressure, Water at 2 mm/s")

	// Add a section at the middle of the pipe and switch to Velocity.
	d.execute(panels.CommandAddSection)
	d.WaitFor("the new section in the book", answerLimit, func() bool {
		return len(d.book().Entries[0].Views.Sections) == 1
	})
	d.setValue(panels.ControlQuantity, "Velocity")
	d.waitForPressure("Velocity, Water at 2 mm/s")

	// Aim the camera directly at the pipe axis on the middle section at (5, 0, 0) cm.
	d.look(types.Point{X: 7.5, Y: 0.2, Z: 2.5}, types.Point{X: 5, Y: 0, Z: 0})
	time.Sleep(viewPause)

	// Start Read a value, click the axis at the viewport center, and click Keep.
	d.execute(panels.CommandAddProbe)
	time.Sleep(viewPause)
	d.Click(720, 450)
	time.Sleep(viewPause)
	d.Mouse(1110, 315, LeftButton) // Keep button on the probe task panel

	d.WaitFor("the kept probe and its velocity", solveLimit, func() bool {
		probes := d.book().Entries[0].Views.Probes
		if len(probes) != 1 {
			return false
		}
		key := "probe." + probes[0].ID + ".speed"
		if _, ok := d.findViewValue(key); !ok {
			return false
		}
		rows := d.tableRows()
		i := slices.IndexFunc(rows, func(r wire.TableRow) bool { return r.Key == key })
		return i >= 0 && rows[i].Cells[2] == "Complete"
	})

	probe := d.book().Entries[0].Views.Probes[0]
	speedKey := "probe." + probe.ID + ".speed"
	firstSpeed, _ := d.findViewValue(speedKey)
	diff1 := math.Abs(firstSpeed.Value-pipePeakSpeedMS) / pipePeakSpeedMS
	t.Logf("run 1 probe %q at (%.2f, %.2f, %.2f) mm: speed=%.6g m/s (want %.6g m/s, diff=%.2f%%), def=%q",
		probe.Name, probe.AtM[0]*1000, probe.AtM[1]*1000, probe.AtM[2]*1000, firstSpeed.Value, pipePeakSpeedMS, 100*diff1, firstSpeed.Definition)
	if diff1 > speedLimit {
		t.Errorf("run 1: got probe velocity %g m/s, want %g m/s within 5%%", firstSpeed.Value, pipePeakSpeedMS)
	}
	// Frame the pipe cleanly, wait for the save freshness check to settle, and save the probe screenshot.
	d.look(types.Point{X: 1, Y: 4, Z: 15}, types.Point{X: 5, Y: 0, Z: 0})
	time.Sleep(viewPause)
	d.WaitFor("the kept probe row to be Complete", answerLimit, func() bool {
		rows := d.tableRows()
		i := slices.IndexFunc(rows, func(r wire.TableRow) bool { return r.Key == speedKey })
		return i >= 0 && rows[i].Cells[2] == "Complete"
	})
	row1 := d.expectProbeRow(speedKey, "Complete")
	t.Logf("run 1 table row: %q", row1.Cells)
	d.Picture("probe")

	// Halve the inlet flow (mean 1 mm/s -> centerline 2 mm/s) and run a second solve.
	d.setValue("value:in", "0.00471239")
	d.WaitFor("the stale probe row", answerLimit, func() bool {
		rows := d.tableRows()
		i := slices.IndexFunc(rows, func(r wire.TableRow) bool { return r.Key == speedKey })
		return i >= 0 && rows[i].Cells[2] == "Stale"
	})
	d.press(panels.CommandSolve)

	halfPeak := pipePeakSpeedMS / 2
	d.WaitFor("the updated probe value after the second run", solveLimit, func() bool {
		v, ok := d.findViewValue(speedKey)
		if !ok || math.Abs(v.Value-halfPeak)/halfPeak > speedLimit {
			return false
		}
		rows := d.tableRows()
		i := slices.IndexFunc(rows, func(r wire.TableRow) bool { return r.Key == speedKey })
		return i >= 0 && rows[i].Cells[2] == "Complete"
	})
	secondSpeed, _ := d.findViewValue(speedKey)
	diff2 := math.Abs(secondSpeed.Value-halfPeak) / halfPeak
	t.Logf("run 2 probe %q: speed=%.6g m/s (want %.6g m/s, diff=%.2f%%), def=%q",
		probe.Name, secondSpeed.Value, halfPeak, 100*diff2, secondSpeed.Definition)
	row2 := d.expectProbeRow(speedKey, "Complete")
	t.Logf("run 2 table row: %q", row2.Cells)
	d.expectNoContainer()
}
