// SPDX-License-Identifier: GPL-3.0-or-later

//go:build live && linux

package livetest

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
	"oblikovati.org/flow/flow/vtp"
)

func TestFromAPressureDropToAForce(t *testing.T) {
	d := Open(t)
	d.solveSlowPipe()
	d.addMiddleVelocitySection()
	d.addSectionStreamlinesAndProbe()
	fg := d.addBoreForceGroup()
	d.expectForceRowsAndDefinition(fg.ID)

	beforeViews, beforeRows := d.book().Entries[0].Views, d.tableRows()
	beforeRun := d.lastRun()
	beforeLegend, _ := d.legend()
	beforeNodes := d.resultNodeCount()

	d.SaveCloseOpen()
	d.openFlow()
	d.waitForBadge("Complete")
	d.expectReopenedViews(beforeViews, beforeRows, beforeRun)
	d.expectReopenedPicture(beforeLegend, beforeNodes)
	d.expectNoContainer()
}

func (d *Desktop) solveSlowPipe() {
	d.t.Helper()
	entry := d.waterStudy(d.Pipe(10, 16, 100))
	entry.Study.Name = "Water at 2 mm/s"
	entry.Study.Conditions[0].Value = study.Quantity{Value: 0.00942478, Unit: "l/min"}
	d.store(entry)
	d.solveInView("Pressure, Water at 2 mm/s")
}

func (d *Desktop) addMiddleVelocitySection() {
	d.t.Helper()
	d.execute(panels.CommandAddSection)
	d.WaitFor("the new section in the book", answerLimit, func() bool {
		return len(d.book().Entries[0].Views.Sections) == 1
	})
	d.setValue(panels.ControlQuantity, "Velocity")
	d.waitForPressure("Velocity, Water at 2 mm/s")
}

func (d *Desktop) addSectionStreamlinesAndProbe() {
	d.t.Helper()
	d.look(types.Point{X: 7.5, Y: 0.2, Z: 2.5}, types.Point{X: 5, Y: 0, Z: 0})
	time.Sleep(viewPause)
	d.execute(panels.CommandAddStreamPoint)
	time.Sleep(viewPause)
	d.Click(720, 350)
	time.Sleep(viewPause)
	d.Click(720, 530)
	time.Sleep(viewPause)
	d.Mouse(1105, 248, LeftButton) // OK on the 2-point stream task panel
	d.WaitFor("the streamline set in the book", solveLimit, func() bool {
		return len(d.book().Entries[0].Views.Streams) == 1
	})
	d.addAxisProbe()
}

func (d *Desktop) addAxisProbe() {
	d.t.Helper()
	d.execute(panels.CommandAddProbe)
	time.Sleep(viewPause)
	d.Click(720, 450)
	time.Sleep(viewPause)
	d.Mouse(1110, 315, LeftButton) // Keep on the probe task panel
	d.WaitFor("the kept probe and its velocity", solveLimit, func() bool {
		probes := d.book().Entries[0].Views.Probes
		if len(probes) != 1 {
			return false
		}
		_, ok := d.findViewValue("probe." + probes[0].ID + ".speed")
		return ok
	})
}

func (d *Desktop) addBoreForceGroup() studybook.ForceGroup {
	d.t.Helper()
	d.execute(panels.CommandAddForce)
	// Look through the open inlet at x = 0 toward the inner bore wall at (5, 0.5, 0) cm.
	d.look(types.Point{X: -4, Y: 0.1, Z: 0}, types.Point{X: 5, Y: 0.5, Z: 0})
	time.Sleep(viewPause)
	d.Click(720, 450)
	time.Sleep(viewPause)
	d.Picture("force-panel")
	d.Mouse(1105, 268, LeftButton) // OK on the 1-face force task panel
	d.WaitFor("the force group and its 6 values", solveLimit, func() bool {
		forces := d.book().Entries[0].Views.Forces
		if len(forces) != 1 {
			return false
		}
		_, ok := d.findViewValue("force." + forces[0].ID + ".moment.viscous")
		return ok
	})
	return d.book().Entries[0].Views.Forces[0]
}

func (d *Desktop) expectForceRowsAndDefinition(forceID string) {
	d.t.Helper()
	suffixes := []string{
		"force.total", "force.pressure", "force.viscous",
		"moment.total", "moment.pressure", "moment.viscous",
	}
	d.WaitFor("all 6 force rows to be Complete", answerLimit, func() bool {
		return d.hasCompleteForceRows(forceID, suffixes)
	})
	totalVal, _ := d.findViewValue("force." + forceID + ".force.total")
	viscousVal, _ := d.findViewValue("force." + forceID + ".force.viscous")
	d.t.Logf("bore axial force: total=%.6g N, viscous=%.6g N", totalVal.Value, viscousVal.Value)
	if !(totalVal.Value > 0) || math.Abs(viscousVal.Value/totalVal.Value) < 0.99 {
		d.t.Errorf("got total=%g N viscous=%g N, want positive force with >99%% viscous part", totalVal.Value, viscousVal.Value)
	}
	d.expectRowDefinition("force." + forceID + ".force.total")
}

func (d *Desktop) hasCompleteForceRows(forceID string, suffixes []string) bool {
	rows := d.tableRows()
	for _, s := range suffixes {
		key := "force." + forceID + "." + s
		i := slices.IndexFunc(rows, func(r wire.TableRow) bool { return r.Key == key })
		if i < 0 || rows[i].Cells[2] != "Complete" {
			return false
		}
	}
	return true
}

func (d *Desktop) expectRowDefinition(key string) {
	d.t.Helper()
	d.setValue(panels.ControlValues, key)
	d.WaitFor("the definition of "+key, answerLimit, func() bool {
		c, shown := d.control("valueDefinition")
		return shown && strings.Contains(c.Text, "reference pressure")
	})
	def, _ := d.control("valueDefinition")
	d.t.Logf("definition for %s: %q", key, def.Text)
}

func (d *Desktop) expectReopenedViews(wantViews studybook.Views, wantRows []wire.TableRow, wantRun studybook.RunSummary) {
	d.t.Helper()
	gotViews := d.book().Entries[0].Views
	if !reflect.DeepEqual(gotViews, wantViews) {
		d.t.Errorf("got views %+v after reopen, want %+v", gotViews, wantViews)
	}
	if gotRun := d.lastRun(); !reflect.DeepEqual(gotRun, wantRun) {
		d.t.Errorf("got run %+v after reopen, want %+v", gotRun, wantRun)
	}
	gotRows := d.tableRows()
	if !reflect.DeepEqual(gotRows, wantRows) {
		d.t.Errorf("got rows %+v after reopen, want %+v", gotRows, wantRows)
	}
	d.expectStates("Complete")
}

func (d *Desktop) expectReopenedPicture(wantLegend wire.ViewportLegendSpec, wantNodes int) {
	d.t.Helper()
	d.execute(panels.CommandShow)
	d.waitForPressure("Velocity, Water at 2 mm/s")
	if got, _ := d.legend(); !reflect.DeepEqual(got, wantLegend) {
		d.t.Errorf("got legend %+v after Show results, want %+v", got, wantLegend)
	}
	if gotNodes := d.resultNodeCount(); gotNodes != wantNodes {
		d.t.Errorf("got %d result graphics nodes after Show results, want %d", gotNodes, wantNodes)
	}
	d.look(types.Point{X: -2, Y: 6, Z: 20}, types.Point{X: 5, Y: 0, Z: 0})
	time.Sleep(viewPause)
	d.Picture("results-reopened")
}

func (d *Desktop) resultNodeCount() int {
	d.t.Helper()
	listed, err := d.Client().Graphics().List()
	d.check("list client graphics", err)
	for _, g := range listed.Groups {
		if g.ClientId == picture.ResultClient && g.Visible {
			return g.NodeCount
		}
	}
	return 0
}

func TestManyViewsStayQuick(t *testing.T) {
	d := Open(t)
	d.store(d.manyViewsStudy())
	d.expectShortPause("nothing", func() { time.Sleep(viewPause) })
	d.expectShortPause("opening", d.openInView)
	d.expectShortPause("run", func() {
		d.press(panels.CommandSolve)
		d.WaitFor("the end of the run", solveLimit, func() bool { return d.badge(panels.StudyRow("SLIVE")) == "Complete" })
	})
	d.expectShortPause("drawing", func() { d.waitForPressure("Pressure, Water at 0.1 l/min, reduced") })
	d.look(types.Point{X: -3, Y: 6, Z: 20}, types.Point{X: 5, Y: 0, Z: 0})
	time.Sleep(viewPause)
	d.Picture("many-views")
	d.expectReducedMultiLayerBudget()
	d.expectNoContainer()
}

func (d *Desktop) manyViewsStudy() studybook.Entry {
	d.t.Helper()
	entry := d.waterStudy(d.Pipe(10, 16, 100))
	entry.Study.Mesh.CellsAcrossOpening, entry.Study.Mesh.MaxCells = 48, 10_000_000
	entry.Views = studybook.Views{
		Quantity: studybook.Pressure,
		Next:     4,
		Sections: []studybook.Section{
			{ID: "V0001", Name: "Section 1", AtM: [3]float64{0.025, 0, 0}, Normal: [3]float64{1, 0, 0}},
			{ID: "V0002", Name: "Section 2", AtM: [3]float64{0.050, 0, 0}, Normal: [3]float64{1, 0, 0}},
			{ID: "V0003", Name: "Section 3", AtM: [3]float64{0.075, 0, 0}, Normal: [3]float64{1, 0, 0}},
		},
		Streams: []studybook.Stream{
			{ID: "V0004", Name: "From Inlet 1", Opening: "L0001", Count: 100},
		},
	}
	return entry
}

func (d *Desktop) expectReducedMultiLayerBudget() {
	d.t.Helper()
	if nodes := d.resultNodeCount(); nodes != 5 {
		d.t.Errorf("got %d visible nodes in %s, want 5 (walls + 3 sections + streamlines)", nodes, picture.ResultClient)
	}
	layers, rawTotal := d.readManyViewLayers()
	shown := picture.Shown{Title: "Pressure", Unit: "Pa", Outcome: pipeline.Complete, Study: "Water at 0.1 l/min"}
	graphics, legend, err := picture.Result(layers, shown, picture.Budget)
	d.check("build combined result picture", err)
	drawn := countDrawnItems(graphics.Nodes)
	d.t.Logf("many views: %d raw items -> %d drawn items across %d nodes (budget %d), legend=%q",
		rawTotal, drawn, len(graphics.Nodes), picture.Budget, legend.Title)
	if rawTotal <= picture.Budget || drawn > picture.Budget || !strings.Contains(legend.Title, "reduced") {
		d.t.Errorf("got raw=%d drawn=%d legend=%q, want raw>%d, drawn<=%d, and reduced legend",
			rawTotal, drawn, legend.Title, picture.Budget, picture.Budget)
	}
	for _, n := range graphics.Nodes {
		if items := countDrawnItems([]wire.GraphicsNode{n}); items == 0 {
			d.t.Errorf("node %q got 0 drawn items, want > 0", n.Id)
		}
	}
}

func (d *Desktop) readManyViewLayers() ([]picture.Layer, int) {
	d.t.Helper()
	base := d.path("data", "oblikovati-flow", "cases", "SLIVE", "postProcessing")
	patterns := []struct{ id, glob string }{
		{"walls", filepath.Join(base, "*", "*", "patch_walls.vtp")},
		{"V0001", filepath.Join(base, "*", "*", "plane_V0001.vtp")},
		{"V0002", filepath.Join(base, "*", "*", "plane_V0002.vtp")},
		{"V0003", filepath.Join(base, "*", "*", "plane_V0003.vtp")},
		{"V0004", filepath.Join(base, "sets", "*_V0004", "*", "track0.vtp")},
	}
	layers, raw := make([]picture.Layer, 0, len(patterns)), 0
	for _, p := range patterns {
		shape := d.readOneVTP(p.glob)
		raw += len(shape.Triangles) + vtpLineSegments(shape.Lines)
		layers = append(layers, picture.Layer{ID: p.id, Shape: shape, Values: make([]float64, len(shape.Points))})
	}
	return layers, raw
}

func (d *Desktop) readOneVTP(pattern string) vtp.PolyData {
	d.t.Helper()
	files, err := filepath.Glob(pattern)
	if err != nil || len(files) != 1 {
		d.t.Fatalf("glob %q gave %q (%v), expected 1 VTP file", pattern, files, err)
	}
	f, err := os.Open(files[0])
	d.check("open "+files[0], err)
	defer func() { _ = f.Close() }()
	shape, err := vtp.Read(f)
	d.check("read "+files[0], err)
	return shape
}

func vtpLineSegments(lines [][]int) int {
	total := 0
	for _, l := range lines {
		total += max(len(l)-1, 0)
	}
	return total
}

func countDrawnItems(nodes []wire.GraphicsNode) int {
	total := 0
	for _, n := range nodes {
		for _, p := range n.Primitives {
			switch p.Kind {
			case "triangles":
				total += len(p.Indices) / 3
			case "lines":
				total += len(p.Indices) / 2
			}
		}
	}
	return total
}
