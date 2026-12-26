// SPDX-License-Identifier: GPL-3.0-or-later

package panels

import (
	"fmt"
	"math"
	"strings"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

const (
	// monitorHeight has the plot with its legend, and the row above it.
	monitorHeight = 300
	plotHeight    = 190
	// MonitorLines is the number of log lines in the monitor. The oldest ones go away first.
	MonitorLines = 500
	// longestLine is the part of a log line that the window gets, in characters.
	longestLine = 400
)

// MonitorView is what the monitor shows of one run. For a run that came to its end, Stage is
// the word of its outcome.
type MonitorView struct {
	Study, Stage       string
	Iteration, Maximum int
	Residuals          []Series    // one for each residual of the solver
	Values             []Series    // live reported values (pressure drop, flow error, or opening pressures)
	Log                []string    // the newest MonitorLines lines
	WaitingItems       []QueueItem // waiting studies of this document in queue order
	Running, Waiting   bool
}

// Series is one curve. X is the iteration.
type Series struct {
	Name string
	X, Y []float64
}

// Monitor gives the window with the progress, the residuals, and the log of a run.
//
//	_, err := link.Client().DockableWindows().Set(panels.Monitor(view))
func Monitor(v MonitorView) wire.DockableWindowSpec {
	stop := client.PanelButton("stop", "Stop", CommandStop)
	stop.Visible = new(v.Running || v.Waiting)
	bar := wire.PanelControlSpec{Kind: types.PanelProgressBar, ID: "progress", Progress: progressOf(v), Visible: new(v.Running)}
	return wire.DockableWindowSpec{
		ID: MonitorWindow, Title: "Flow run", IconSVG: iconFlow, Visible: true, Dock: types.DockBottom,
		Placement: &wire.DockPlacementSpec{
			Slot: types.DockBottom, PreferredHeight: monitorHeight, Startup: types.StartupWithEnvironment, EnvironmentID: EnvironmentID,
		},
		Controls: []wire.PanelControlSpec{
			columns("grid.stage", []float64{4, 5, 1}, client.PanelLabel("stage", monitorText(v)), bar, stop),
			waitingQueueControl(v.WaitingItems),
			columns("grid.run", []float64{1, 1, 1}, residualPlot(v.Residuals), valuePlot(v.Values), logView(v.Log)),
		},
	}
}

// columns puts controls beside each other. The widths are parts of the window.
func columns(id string, widths []float64, controls ...wire.PanelControlSpec) wire.PanelControlSpec {
	grid := wire.PanelControlSpec{Kind: types.PanelGrid, ID: id, ColumnGap: 8, RowGap: 4, Children: controls}
	for _, width := range widths {
		grid.Columns = append(grid.Columns, types.GridTrack{Kind: types.GridTrackFraction, Value: width})
	}
	return grid
}

// progressOf is below 0 while nobody knows the end. It is never 0, which a patch cannot set.
func progressOf(v MonitorView) float64 {
	if v.Iteration <= 0 || v.Maximum <= 0 {
		return -1
	}
	return min(1, float64(v.Iteration)/float64(v.Maximum))
}

func monitorText(v MonitorView) string {
	if v.Waiting {
		return v.Study + ": waiting for its start"
	}
	text := v.Study + ": " + stageText(v.Stage)
	if v.Iteration > 0 && v.Maximum > 0 {
		// No space between the thousands: the window breaks the line there.
		text += fmt.Sprintf(", iteration %d of at most %d", v.Iteration, v.Maximum)
	}
	return text
}

func residualPlot(residuals []Series) wire.PanelControlSpec {
	plot := &wire.PanelPlotSpec{
		XAxis: wire.PlotAxisSpec{Label: "Iteration"}, YAxis: wire.PlotAxisSpec{Label: "Residual", Scale: types.PlotScaleLog10}, HeightPx: plotHeight,
	}
	for _, r := range residuals {
		plot.Series = append(plot.Series, curve(r))
	}
	return wire.PanelControlSpec{Kind: types.PanelPlot, ID: "residuals", Plot: plot}
}

// curve leaves out what a logarithm and JSON cannot have.
func curve(r Series) wire.PlotSeriesSpec {
	drawn := wire.PlotSeriesSpec{ID: r.Name, Label: r.Name, Kind: types.PlotSeriesLine}
	for i, y := range r.Y {
		if y > 0 && !math.IsInf(y, 1) {
			drawn.X, drawn.Y = append(drawn.X, r.X[i]), append(drawn.Y, y)
		}
	}
	return drawn
}

func valuePlot(values []Series) wire.PanelControlSpec {
	plot := &wire.PanelPlotSpec{
		XAxis: wire.PlotAxisSpec{Label: "Iteration"}, YAxis: wire.PlotAxisSpec{Label: "Value", Scale: types.PlotScaleLinear}, HeightPx: plotHeight,
	}
	for _, v := range values {
		plot.Series = append(plot.Series, linearCurve(v))
	}
	return wire.PanelControlSpec{Kind: types.PanelPlot, ID: "reportedValues", Plot: plot}
}

// linearCurve keeps all finite values, including zero and negative values.
func linearCurve(r Series) wire.PlotSeriesSpec {
	drawn := wire.PlotSeriesSpec{ID: r.Name, Label: r.Name, Kind: types.PlotSeriesLine}
	for i, y := range r.Y {
		if !math.IsNaN(y) && !math.IsInf(y, 0) {
			drawn.X, drawn.Y = append(drawn.X, r.X[i]), append(drawn.Y, y)
		}
	}
	return drawn
}

func logView(lines []string) wire.PanelControlSpec {
	view := wire.PanelControlSpec{Kind: types.PanelLogView, ID: "log", MaxLogLines: MonitorLines}
	inFatal := false
	for _, line := range lines {
		inFatal = inFatal || strings.Contains(line, "FOAM FATAL")
		view.LogLines = append(view.LogLines, wire.LogLineSpec{Text: cutText(line, longestLine), Severity: lineSeverity(line, inFatal)})
		inFatal = inFatal && !strings.Contains(line, "FOAM exiting") && !strings.Contains(line, "FOAM aborting")
	}
	return view
}

func lineSeverity(line string, inFatal bool) types.MessageSeverity {
	switch {
	case inFatal:
		return types.SeverityError
	case strings.Contains(line, "FOAM Warning"):
		return types.SeverityWarning
	}
	return types.SeverityInfo
}

func cutText(text string, limit int) string {
	if letters := []rune(text); len(letters) > limit {
		return string(letters[:limit]) + "..."
	}
	return text
}
