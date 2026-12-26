// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

// sampleWithNames configures postProcess and simpleFoam -postProcess to write named views.
func (b solverBench) sampleWithNames(planes, patches []string) {
	b.runner.Scripts["postProcess"] = flowtest.SampleScript(planes, nil, patches)
}

// entryWithSection has walls and one section at the middle of the pipe.
func entryWithSection() studybook.Entry {
	e := pipeEntry()
	id := e.Views.NewID()
	e.Views.Sections = []studybook.Section{{
		ID: id, Name: "Mid", AtM: [3]float64{0.05, 0, 0}, Normal: [3]float64{1, 0, 0},
	}}
	return e
}

func TestNewViewValueKeepsThePicture(t *testing.T) {
	solving(t, func(b solverBench) {
		b.press("Flow.Solve")
		b.expectResult(true)
		updated := b.book().Entries[0]
		updated.Run.ViewValues = []pipeline.ReportedValue{
			{Name: "probe.V0001.speed", Unit: "m/s", Definition: "speed at axis", Value: 0.004, Outcome: pipeline.Complete},
		}
		b.store(encoded(t, updated))
		b.pause(time.Second)
		b.expectResult(true)
		b.expectTitle("Pressure, Pipe")
		b.expectQuietLog()
	})
}

func TestViewValuesDoNotOfferDiskResultAgain(t *testing.T) {
	solving(t, func(b solverBench) {
		b.press("Flow.Solve")
		b.expectOutcome("Complete")
		withValues := b.book().Entries[0]
		withValues.Run.ViewValues = []pipeline.ReportedValue{
			{Name: "force.V0001.along.total", Unit: "N", Definition: "force on bore", Value: 5e-6, Outcome: pipeline.Complete},
		}
		b.store(encoded(t, withValues))
		b.press("Flow.Finish")
		b.press("Flow.Open")
		b.expectOutcome("Complete")
		if offer, offered := findControl(b.inspector(), "found"); offered {
			t.Errorf("got disk result offer %+v when only ViewValues differed", offer)
		}
		b.expectQuietLog()
	})
}

func TestChangeToVelocityStartsNoProgram(t *testing.T) {
	solving(t, func(b solverBench) {
		b.sampleWithNames([]string{"V0001"}, []string{"walls"})
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")
		before := b.samples()
		b.key(panels.ControlQuantity, "Velocity")
		b.expectTitle("Velocity, Pipe")
		if got := b.samples(); got != before {
			t.Errorf("got %d new sample commands when changing to Velocity, want 0", got-before)
		}
		legend := b.legend()
		if legend.Unit != "m/s" || legend.MapperName != types.ColormapViridis {
			t.Errorf("got legend %+v, want Velocity, Pipe in m/s with viridis", legend)
		}
		if math.Abs(legend.Max-flowtest.PipePlaneSpeed) > 1e-9 {
			t.Errorf("got max velocity %g m/s, want %g", legend.Max, flowtest.PipePlaneSpeed)
		}
		b.expectQuietLog()
	}, entryWithSection())
}

func TestShearHidesTheSections(t *testing.T) {
	solving(t, func(b solverBench) {
		b.sampleWithNames([]string{"V0001"}, []string{"walls"})
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")
		before, _ := b.desk.Graphics("flow.result")
		if len(before.Nodes) != 2 {
			t.Fatalf("got %d nodes for Pressure, want 2 (walls and V0001)", len(before.Nodes))
		}
		b.key(panels.ControlQuantity, "Wall shear stress")
		b.rest()
		b.expectTitle("Wall shear stress, Pipe")
		after, _ := b.desk.Graphics("flow.result")
		if len(after.Nodes) != 1 || after.Nodes[0].Id != "walls" {
			t.Errorf("got nodes %+v for Shear, want only walls", after.Nodes)
		}
		legend := b.legend()
		wantShear := flowtest.PipeWallShear * pipeEntry().Study.Fluid.DensityKgM3
		if legend.Unit != "Pa" || legend.MapperName != types.ColormapViridis || math.Abs(legend.Max-wantShear) > 1e-6 {
			t.Errorf("got legend %+v, want Wall shear stress %g Pa with viridis", legend, wantShear)
		}
		if note := b.control("shearOnlyWalls"); !strings.Contains(note.Text, "only on walls") {
			t.Errorf("got shear note %+v", note)
		}
		b.expectQuietLog()
	}, entryWithSection())
}

func TestNewRunReplacesAllViewsTogether(t *testing.T) {
	solving(t, func(b solverBench) {
		b.sampleWithNames([]string{"V0001"}, []string{"walls"})
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")
		firstLegend := b.legend()

		// Second run: non-converged so its legend title differs, and gate its second sample.
		var calls atomic.Int32
		gate := make(chan struct{})
		secondStarted := make(chan struct{})
		b.change("simpleFoam", func(s *flowtest.Script) { s.Log = flowtest.SolverLog(false) })
		b.change("postProcess", func(s *flowtest.Script) {
			s.AtStart = func(string) {
				if calls.Add(1) == 2 {
					close(secondStarted)
					<-gate
				}
			}
		})
		b.press("Flow.Solve")
		<-secondStarted
		// First sample of run 2 finished, second is still running: old picture stays intact (marked Stale, not Not converged).
		if got := strings.Join(strings.Fields(b.legend().Title), " "); got != "Pressure, Pipe, Stale" {
			t.Errorf("got title %q while second sample is still running, want old run title Pressure, Pipe, Stale", got)
		}
		if b.legend().Max != firstLegend.Max {
			t.Errorf("got legend max %g while second sample is still running, want %g", b.legend().Max, firstLegend.Max)
		}
		if g, _ := b.desk.Graphics("flow.result"); len(g.Nodes) != 2 {
			t.Errorf("got %d nodes while second sample is still running, want 2 from old run", len(g.Nodes))
		}
		close(gate)
		b.rest()
		b.expectTitle("Pressure, Pipe, Not converged")
		if g, _ := b.desk.Graphics("flow.result"); len(g.Nodes) != 2 {
			t.Errorf("got %d nodes after both samples arrived, want 2", len(g.Nodes))
		}
		b.expectQuietLog()
	}, entryWithSection())
}

func TestViewOfARemovedOpeningIsMissing(t *testing.T) {
	entry := pipeEntry()
	streamID := entry.Views.NewID()
	entry.Views.Streams = []studybook.Stream{{ID: streamID, Name: "Old inlet", Opening: "L0099", Count: 10}}
	if findings := study.Check(entry.Study); len(findings) != 0 {
		t.Fatalf("got findings %+v for a removed-opening view, want none", findings)
	}
	solving(t, func(b solverBench) {
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")
		g, ok := b.desk.Graphics("flow.result")
		if !ok || len(g.Nodes) != 1 || g.Nodes[0].Id != "walls" {
			t.Fatalf("got graphics %+v (ok=%v), want only walls", g, ok)
		}
		row, found := b.row(panels.ViewRow("S1", streamID))
		if !found || row.BadgeText != "Missing" || row.Status != types.BrowserStatusWarning || row.Tooltip == "" {
			t.Errorf("got stream row %+v (found=%v), want Missing badge with reason", row, found)
		}
		if idx := slices.IndexFunc(b.inspector(), func(c wire.PanelControlSpec) bool { return c.ID == "state" }); idx < 0 || b.inspector()[idx].Title != "Ready" {
			t.Errorf("study state is not Ready with a missing view")
		}
		b.expectQuietLog()
	}, entry)
}

func TestLimitedSectionForwardsBounds(t *testing.T) {
	entry := entryWithSection()
	entry.Views.Sections[0].AtM = [3]float64{0.04, 0, 0}
	entry.Views.Sections[0].SizeM = 0.04
	solving(t, func(b solverBench) {
		b.sampleWithNames([]string{"V0001"}, []string{"walls"})
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")
		files, err := filepath.Glob(filepath.Join(b.computer.root, "S1", "system", "flowSample_*"))
		if err != nil || len(files) == 0 {
			t.Fatalf("got sample files %q, err %v", files, err)
		}
		found := false
		for _, f := range files {
			raw, readErr := os.ReadFile(f)
			if readErr == nil && strings.Contains(string(raw), "bounds (0.02 -0.02 -0.02) (0.06 0.02 0.02);") {
				found = true
			}
		}
		if !found {
			t.Errorf("no sample dictionary contained the bounds for the 40 mm section limit")
		}
		b.expectQuietLog()
	}, entry)
}
