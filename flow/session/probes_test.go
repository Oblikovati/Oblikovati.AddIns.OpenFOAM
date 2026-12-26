// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/studybook"
)

func keepProbe(t *testing.T, b solverBench, nodeID string, atCm domain.Point) studybook.Probe {
	t.Helper()
	before := len(b.book().Entries[0].Views.Probes)
	b.press(panels.CommandAddProbe)
	pick, active := b.desk.Picking()
	if !active || pick.PickID != panels.ProbeTaskPanel {
		t.Fatalf("got pick %+v (active=%v), want %q", pick, active, panels.ProbeTaskPanel)
	}
	panel, open := b.desk.TaskPanel(panels.ProbeTaskPanel)
	if !open || !panel.OKDisabled || panel.OKLabel != "Keep" {
		t.Fatalf("got probe panel %+v (open=%v), want open with OKDisabled=true and OKLabel=Keep", panel, open)
	}
	b.desk.ClickGraphic("flow.result", nodeID, atCm)
	b.rest()
	if panel, _ = b.desk.TaskPanel(panels.ProbeTaskPanel); panel.OKDisabled {
		t.Fatalf("OK stayed disabled after clicking %q", nodeID)
	}
	b.desk.EndTaskPanel(panels.ProbeTaskPanel, true)
	b.rest()
	probes := b.book().Entries[0].Views.Probes
	if len(probes) != before+1 {
		t.Fatalf("got %d probes, want %d", len(probes), before+1)
	}
	return probes[before]
}

func findReported(values []pipeline.ReportedValue, name string) (pipeline.ReportedValue, bool) {
	i := slices.IndexFunc(values, func(v pipeline.ReportedValue) bool { return v.Name == name })
	if i < 0 {
		return pipeline.ReportedValue{}, false
	}
	return values[i], true
}

func expectReported(t *testing.T, values []pipeline.ReportedValue, name, unit string) pipeline.ReportedValue {
	t.Helper()
	got, ok := findReported(values, name)
	if !ok || got.Unit != unit {
		t.Fatalf("got %q=%+v (ok=%v), want unit %q", name, got, ok, unit)
	}
	return got
}

func expectBoundedProbeDict(t *testing.T, root, probeID string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(root, "S1", "system", "flowSample_*"))
	if err != nil || len(files) == 0 {
		t.Fatalf("got sample files %q, err %v", files, err)
	}
	for _, f := range files {
		raw, _ := os.ReadFile(f)
		if text := string(raw); strings.Contains(text, probeID) && strings.Contains(text, "bounds (") {
			return
		}
	}
	t.Errorf("no sample dictionary contained a bounded plane for probe %s", probeID)
}

func TestProbeStaysWhenItsSectionMoves(t *testing.T) {
	solving(t, func(b solverBench) {
		b.runner.Scripts["postProcess"] = flowtest.SampleScript([]string{"V0001", "V0002"}, nil, []string{"walls"})
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")
		b.press(panels.CommandAddSection)
		secID := b.book().Entries[0].Views.Sections[0].ID

		probe := keepProbe(t, b, secID, domain.Point{5, 0, 0})
		expectNear(t, probe.AtM, [3]float64{0.05, 0, 0}, 1e-9)
		expectNear(t, probe.Normal, [3]float64{1, 0, 0}, 1e-9)

		speed := expectReported(t, b.book().Entries[0].Run.ViewValues, "probe."+probe.ID+".speed", "m/s")
		if probe.OnWall || math.Abs(speed.Value-flowtest.PipePlaneSpeed) > 1e-9 {
			t.Fatalf("got probe=%+v speed=%+v, want fluid speed %g", probe, speed, flowtest.PipePlaneSpeed)
		}
		if !strings.Contains(speed.Definition, "(50, 0, 0) mm") || !strings.Contains(speed.Definition, "0 mm away") {
			t.Errorf("got definition %q, want nearest point wording in mm", speed.Definition)
		}

		// Move and remove the section, then run a second solve.
		b.choose(panels.ViewRow("S1", secID))
		b.desk.DragHandle("flow.section", "position", domain.Point{8, 0, 0})
		b.rest()
		b.press(panels.CommandRemoveView)
		b.press("Flow.Solve")
		b.rest()

		expectBoundedProbeDict(t, b.computer.root, probe.ID)
		after := b.book().Entries[0].Run.ViewValues
		expectReported(t, after, "probe."+probe.ID+".pressure", "Pa")
		got := expectReported(t, after, "probe."+probe.ID+".speed", "m/s")
		if math.Abs(got.Value-flowtest.PipePlaneSpeed) > 1e-9 {
			t.Errorf("got speed %g after second solve, want %g", got.Value, flowtest.PipePlaneSpeed)
		}
		b.expectQuietLog()
	})
}

func TestProbeOutsideTheFluidHasNoValue(t *testing.T) {
	entry := pipeEntry()
	probeID := entry.Views.NewID()
	entry.Views.Probes = []studybook.Probe{{
		ID:     probeID,
		Name:   "Outside",
		AtM:    [3]float64{0.05, 0.02, 0}, // 20 mm off axis: farther than 2 surface cells from PlaneFile
		Normal: [3]float64{1, 0, 0},
	}}
	solving(t, func(b solverBench) {
		b.runner.Scripts["postProcess"] = flowtest.SampleScript([]string{probeID}, nil, []string{"walls"})
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")

		run := b.book().Entries[0].Run
		if len(run.ViewValues) != 0 {
			t.Errorf("got ViewValues %+v for probe outside the fluid, want none", run.ViewValues)
		}
		row, found := b.row(panels.ViewRow("S1", probeID))
		if !found || row.BadgeText != "Missing" || row.Status != types.BrowserStatusWarning || !strings.Contains(row.Tooltip, "not in the fluid") {
			t.Errorf("got probe row %+v (found=%v), want Missing warning with 'not in the fluid'", row, found)
		}
		b.choose(panels.ViewRow("S1", probeID))
		if msg := b.control("probeMissing." + probeID); !strings.Contains(msg.Text, "not in the fluid") {
			t.Errorf("got probe panel missing control %+v, want 'not in the fluid'", msg)
		}
		b.expectQuietLog()
	}, entry)
}

func TestKeptProbeIsStaleAfterAChange(t *testing.T) {
	solving(t, func(b solverBench) {
		b.runner.Scripts["postProcess"] = flowtest.SampleScript([]string{"V0001"}, nil, []string{"walls"})
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")
		b.press(panels.CommandAddSection)
		secID := b.book().Entries[0].Views.Sections[0].ID

		probe := keepProbe(t, b, secID, domain.Point{5, 0, 0})

		// Change inlet flow so the study digest changes and the run becomes stale.
		b.key("value:inlet", "0.02")
		b.pause(time.Second)

		table := b.control("values")
		key := "probe." + probe.ID + ".speed"
		i := slices.IndexFunc(table.TableRows, func(r wire.TableRow) bool { return r.Key == key })
		if i < 0 {
			t.Fatalf("probe row %q not found in table %+v", key, table.TableRows)
		}
		if row := table.TableRows[i]; row.Cells[0] != "Probe 1, U" || row.Cells[2] != "Stale" {
			t.Errorf("got table row %+v, want [Probe 1, U | ... | Stale]", row)
		}
		b.expectQuietLog()
	})
}

func TestProbeOnShearIsOnlyOnAWall(t *testing.T) {
	solving(t, func(b solverBench) {
		b.runner.Scripts["postProcess"] = flowtest.SampleScript([]string{"V0001", "V0002"}, nil, []string{"walls"})
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")

		// 1) Wall probe kept while viewing Pressure still samples wallShearStress.
		wallProbe := keepProbe(t, b, "walls", domain.Point{5, 0.5, 0})
		if !wallProbe.OnWall || wallProbe.Normal != ([3]float64{}) {
			t.Fatalf("got wall probe %+v, want OnWall=true and zero Normal", wallProbe)
		}
		vals := b.book().Entries[0].Run.ViewValues
		wantShear := flowtest.PipeWallShear * pipeEntry().Study.Fluid.DensityKgM3
		if shear := expectReported(t, vals, "probe."+wallProbe.ID+".shear", "Pa"); math.Abs(shear.Value-wantShear) > 1e-6 {
			t.Fatalf("got wall shear %g Pa, want %g Pa", shear.Value, wantShear)
		}
		expectReported(t, vals, "probe."+wallProbe.ID+".pressure", "Pa")
		expectReported(t, vals, "probe."+wallProbe.ID+".speed", "m/s")

		// 2) Section probe in the fluid gets pressure and speed, NEVER shear.
		b.press(panels.CommandAddSection)
		fluidProbe := keepProbe(t, b, b.book().Entries[0].Views.Sections[0].ID, domain.Point{5, 0, 0})
		vals = b.book().Entries[0].Run.ViewValues
		if _, hasShear := findReported(vals, "probe."+fluidProbe.ID+".shear"); hasShear {
			t.Errorf("fluid probe %s got a shear value: %+v", fluidProbe.ID, vals)
		}
		expectReported(t, vals, "probe."+fluidProbe.ID+".pressure", "Pa")
		expectReported(t, vals, "probe."+fluidProbe.ID+".speed", "m/s")

		// Verify Results table shows readable labels for wall shear.
		table := b.control("values")
		shearKey := "probe." + wallProbe.ID + ".shear"
		if idx := slices.IndexFunc(table.TableRows, func(r wire.TableRow) bool { return r.Key == shearKey }); idx < 0 || table.TableRows[idx].Cells[0] != "Probe 1, shear" {
			t.Errorf("got table rows %+v, want row %q with label 'Probe 1, shear'", table.TableRows, shearKey)
		}
		b.expectQuietLog()
	})
}

func TestClickOnThePartIsRefused(t *testing.T) {
	solving(t, func(b solverBench) {
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")

		// Draw a selectable graphic from another client so we can also test non-result graphic refusal.
		_, err := b.host.Graphics().Set(wire.SetClientGraphicsArgs{
			ClientId: "other.client",
			Nodes: []wire.GraphicsNode{{
				Id: "part", Selectable: true,
				Primitives: []wire.GraphicsPrimitive{{Kind: "points", Coordinates: []float64{5, 0, 0}}},
			}},
		})
		if err != nil {
			t.Fatal(err)
		}

		b.press(panels.CommandAddProbe)
		pick, active := b.desk.Picking()
		if !active || !slices.Equal(pick.Accepts, []string{"clientGraphics"}) {
			t.Fatalf("got pick %+v (active=%v), want accepts [clientGraphics]", pick, active)
		}

		// 1) A CAD face click event delivered to the probe pick is refused.
		faceEvent, _ := json.Marshal(wire.ViewportPickedEvent{
			Type: wire.EventViewportPicked, PickID: panels.ProbeTaskPanel,
			BodyKey: "pipe", FaceKey: "bore", Point: [3]float64{5, 0.5, 0},
		})
		b.flow.Notify(faceEvent)
		b.rest()
		b.expectStatus("result")
		if panel, open := b.desk.TaskPanel(panels.ProbeTaskPanel); !open || !panel.OKDisabled {
			t.Fatalf("got probe panel %+v (open=%v), want OK still disabled after CAD face click", panel, open)
		}

		// 2) Clicking a non-result graphic is refused too.
		b.desk.ClickGraphic("other.client", "part", domain.Point{5, 0, 0})
		b.rest()
		b.expectStatus("result")
		if panel, open := b.desk.TaskPanel(panels.ProbeTaskPanel); !open || !panel.OKDisabled {
			t.Fatalf("got probe panel %+v (open=%v), want OK still disabled after non-result graphic click", panel, open)
		}
		if len(b.book().Entries[0].Views.Probes) != 0 {
			t.Error("refused clicks added a probe")
		}

		// 3) Starting another pick tool ends the probe tool cleanly.
		b.press(panels.CommandAddInlet)
		if _, open := b.desk.TaskPanel(panels.ProbeTaskPanel); open {
			t.Error("probe panel stayed open after starting AddInlet")
		}
		b.desk.EndTaskPanel(panels.OpeningTaskPanel, false)
		b.rest()
		b.expectQuietLog()
	})
}

func TestRenameAndRemoveProbe(t *testing.T) {
	solving(t, func(b solverBench) {
		b.runner.Scripts["postProcess"] = flowtest.SampleScript([]string{"V0001"}, nil, []string{"walls"})
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")
		b.press(panels.CommandAddSection)
		secID := b.book().Entries[0].Views.Sections[0].ID

		probe := keepProbe(t, b, secID, domain.Point{5, 0, 0})

		// Rename probe and verify Results table label updates without re-sampling.
		before := b.samples()
		b.key(panels.ProbeNameControl(probe.ID), "Axis")
		b.pause(time.Second)
		if b.samples() != before {
			t.Errorf("renaming probe ran %d sample commands, want 0", b.samples()-before)
		}
		table := b.control("values")
		key := "probe." + probe.ID + ".speed"
		idx := slices.IndexFunc(table.TableRows, func(r wire.TableRow) bool { return r.Key == key })
		if idx < 0 || table.TableRows[idx].Cells[0] != "Axis, U" {
			t.Errorf("got table rows %+v, want renamed label 'Axis, U'", table.TableRows)
		}

		// Remove probe and verify its ViewValues entries are removed too.
		b.press(panels.CommandRemoveView)
		if len(b.book().Entries[0].Views.Probes) != 0 {
			t.Fatal("probe was not removed")
		}
		if vals := b.book().Entries[0].Run.ViewValues; len(vals) != 0 {
			t.Errorf("got ViewValues %+v after removing probe, want empty", vals)
		}
		b.expectQuietLog()
	})
}

func TestProbeOnStreamlineUsesDefaultNormal(t *testing.T) {
	entry := pipeEntry()
	streamID := entry.Views.NewID()
	entry.Views.Streams = []studybook.Stream{{
		ID: streamID, Name: "Jet", PointsM: [][3]float64{{0.05, 0, 0}}, Count: 1,
	}}
	solving(t, func(b solverBench) {
		b.runner.Scripts["postProcess"] = flowtest.SampleScript([]string{"V0002"}, []string{streamID}, []string{"walls"})
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")

		probe := keepProbe(t, b, streamID, domain.Point{0, 0, 0})
		if probe.OnWall {
			t.Error("got OnWall=true for streamline probe, want false")
		}
		if probe.Normal == ([3]float64{}) {
			t.Errorf("got zero Normal for streamline probe, want non-zero default normal for re-sampling")
		}
		b.expectQuietLog()
	}, entry)
}

func TestProbeNotInFluidWhenSampleFails(t *testing.T) {
	entry := pipeEntry()
	probeID := entry.Views.NewID()
	entry.Views.Probes = []studybook.Probe{{
		ID: probeID, Name: "Dry", AtM: [3]float64{0.5, 0, 0}, Normal: [3]float64{1, 0, 0},
	}}
	solving(t, func(b solverBench) {
		// Script writes only walls, no plane for probeID (simulating bounds outside mesh).
		b.change("postProcess", func(s *flowtest.Script) {
			s.BeforeEnd = func(caseFolder string) {
				requests, _ := filepath.Glob(filepath.Join(caseFolder, "system", "flowSample_*"))
				for _, path := range requests {
					file := casegen.File{Path: "system/" + filepath.Base(path)}
					target := filepath.Join(caseFolder, filepath.FromSlash(casegen.SampledPatchPath(file, "87", "walls")))
					_ = os.MkdirAll(filepath.Dir(target), 0o700)
					_ = os.WriteFile(target, []byte(flowtest.WallFile()), 0o600)
				}
			}
		})
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")
		if vals := b.book().Entries[0].Run.ViewValues; len(vals) != 0 {
			t.Errorf("got ViewValues %+v when probe plane found no fluid, want none", vals)
		}
		if row, found := b.row(panels.ViewRow("S1", probeID)); !found || row.BadgeText != "Missing" || !strings.Contains(row.Tooltip, "not in the fluid") {
			t.Errorf("got probe row %+v (found=%v), want Missing with 'not in the fluid'", row, found)
		}
		b.expectQuietLog()
	}, entry)
}
