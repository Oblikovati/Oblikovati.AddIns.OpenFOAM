// SPDX-License-Identifier: GPL-3.0-or-later

//go:build live && linux

package livetest

import (
	"strings"
	"testing"
	"time"

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
)

// waitForReportedValues waits until the monitor shows at least two reported-value curves
// (pressure drop and flow error) with at least points samples each.
func (d *Desktop) waitForReportedValues(points int) {
	d.t.Helper()
	d.WaitFor("the reported values in the monitor", solveLimit, func() bool {
		for _, w := range d.windows() {
			plot, shown := findControl(w.Controls, "reportedValues")
			if w.ID == panels.MonitorWindow && shown && plot.Plot != nil && len(plot.Plot.Series) >= 2 {
				return len(plot.Plot.Series[0].X) >= points && len(plot.Plot.Series[1].X) >= points
			}
		}
		return false
	})
}

// waitForLiveSurface waits until the viewport legend shows a live "Running" surface during solve.
func (d *Desktop) waitForLiveSurface() {
	d.t.Helper()
	d.WaitFor("the live surface in the viewport", solveLimit, func() bool {
		legend, shown := d.legend()
		return shown && strings.Contains(legend.Title, "Running")
	})
	time.Sleep(viewPause)
}

func TestLiveMonitorCurvesAndSurface(t *testing.T) {
	d := Open(t)
	entry := d.waterStudy(d.Pipe(10, 16, 100))
	entry.Study.Stop.MaxIterations, entry.Study.Stop.ResidualTarget = 10000, 1e-14
	d.store(entry)
	d.openInView()
	d.press(panels.CommandSolve)
	d.waitForReportedValues(20)
	d.waitForLiveSurface()
	d.Picture("live-surface")

	legend, shown := d.legend()
	if !shown || !strings.Contains(legend.Title, "Running") || legend.Unit != "Pa" || legend.Max <= 0 {
		t.Errorf("got live legend %+v (shown=%v), want Running pressure in Pa with positive max", legend, shown)
	}
	d.press(panels.CommandStop)
	d.WaitFor("the stopped run", stopLimit, func() bool { return d.badge(panels.StudyRow("SLIVE")) == "Stopped" })
	d.waitForPressure("Pressure, Water at 0.1 l/min, Stopped")
	if run := d.lastRun(); run.Outcome != pipeline.Stopped || len(run.Values) == 0 {
		t.Errorf("got run %+v, want Stopped with reported values", run)
	}
	d.expectNoContainer()
}
