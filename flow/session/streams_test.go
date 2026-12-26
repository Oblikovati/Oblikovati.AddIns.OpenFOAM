// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/studybook"
)

func pickStreamPoints(t *testing.T, b solverBench, secID string, clicks ...domain.Point) studybook.Stream {
	t.Helper()
	before := len(b.book().Entries[0].Views.Streams)
	b.press(panels.CommandAddStreamPoint)
	pick, active := b.desk.Picking()
	if !active || pick.PickID != panels.StreamTaskPanel {
		t.Fatalf("got pick %+v (active=%v), want %q", pick, active, panels.StreamTaskPanel)
	}
	if panel, open := b.desk.TaskPanel(panels.StreamTaskPanel); !open || !panel.OKDisabled {
		t.Fatalf("got stream panel %+v (open=%v), want open with OKDisabled=true", panel, open)
	}
	for _, pt := range clicks {
		b.desk.ClickGraphic("flow.result", secID, pt)
	}
	b.rest()
	if panel, _ := b.desk.TaskPanel(panels.StreamTaskPanel); panel.OKDisabled {
		t.Fatal("OK stayed disabled after clicking a section")
	}
	b.desk.EndTaskPanel(panels.StreamTaskPanel, true)
	b.rest()
	streams := b.book().Entries[0].Views.Streams
	if len(streams) != before+1 {
		t.Fatalf("got %d streams, want %d", len(streams), before+1)
	}
	return streams[before]
}

func TestClickOnASectionMakesAStart(t *testing.T) {
	solving(t, func(b solverBench) {
		b.runner.Scripts["postProcess"] = flowtest.SampleScript([]string{"V0001"}, []string{"V0002", "V0003"}, []string{"walls"})
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")
		b.press(panels.CommandAddSection)
		secID := b.book().Entries[0].Views.Sections[0].ID

		// 1) One click on a section + OK -> single point with Count = 1.
		first := pickStreamPoints(t, b, secID, domain.Point{5, 0.1, 0})
		if first.Count != 1 || len(first.PointsM) != 1 {
			t.Fatalf("got first stream %+v, want 1 point with Count=1", first)
		}
		expectNear(t, first.PointsM[0], [3]float64{0.05, 0.001, 0}, 1e-9)

		// 2) Two clicks on a section + OK -> line with Count = 20.
		second := pickStreamPoints(t, b, secID, domain.Point{5, -0.4, 0}, domain.Point{5, 0.4, 0})
		if second.Count != 20 || len(second.PointsM) != 2 {
			t.Fatalf("got second stream %+v, want line with Count=20", second)
		}
		expectNear(t, second.PointsM[0], [3]float64{0.05, -0.004, 0}, 1e-9)
		expectNear(t, second.PointsM[1], [3]float64{0.05, 0.004, 0}, 1e-9)
		if g, ok := b.desk.Graphics("flow.result"); !ok || len(g.Nodes) != 3 {
			t.Errorf("got result nodes %+v (ok=%v), want section + 2 streamline sets", g.Nodes, ok)
		}
		b.expectQuietLog()
	})
}

func TestClickOnTheWallIsRefused(t *testing.T) {
	solving(t, func(b solverBench) {
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")

		b.press(panels.CommandAddStreamPoint)
		b.desk.ClickGraphic("flow.result", "walls", domain.Point{5, 0.5, 0})
		b.rest()

		b.expectStatus("section")
		if panel, open := b.desk.TaskPanel(panels.StreamTaskPanel); !open || !panel.OKDisabled {
			t.Fatalf("got stream panel %+v (open=%v), want OK still disabled after clicking wall", panel, open)
		}
		if len(b.book().Entries[0].Views.Streams) != 0 {
			t.Error("clicking wall added a stream")
		}
		// Starting another pick tool ends the active stream pick cleanly.
		b.press(panels.CommandAddInlet)
		if _, open := b.desk.TaskPanel(panels.StreamTaskPanel); open {
			t.Error("stream panel stayed open after starting AddInlet")
		}
		if pick, active := b.desk.Picking(); !active || pick.PickID != panels.OpeningTaskPanel {
			t.Errorf("got pick %+v (active=%v), want %q", pick, active, panels.OpeningTaskPanel)
		}
		b.desk.EndTaskPanel(panels.OpeningTaskPanel, false)
		b.rest()
		b.expectQuietLog()
	})
}

func TestSetWithoutATrackIsAMessage(t *testing.T) {
	solving(t, func(b solverBench) {
		// Write section and walls, but NO track file for the new streamline set.
		b.runner.Scripts["postProcess"] = flowtest.SampleScript([]string{"V0001"}, nil, []string{"walls"})
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")
		b.press(panels.CommandAddSection)
		secID := b.book().Entries[0].Views.Sections[0].ID

		b.press(panels.CommandAddStreamPoint)
		b.desk.ClickGraphic("flow.result", secID, domain.Point{5, 0, 50})
		b.rest()
		b.desk.EndTaskPanel(panels.StreamTaskPanel, true)
		b.rest()

		b.expectStatus("fluid")
		if got := b.book().Entries[0].Views.Streams; len(got) != 0 {
			t.Errorf("got streams %+v after 0-track sample, want none kept in the book", got)
		}
		if g, ok := b.desk.Graphics("flow.result"); !ok || len(g.Nodes) != 1 || g.Nodes[0].Id != secID {
			t.Errorf("got result nodes %+v (ok=%v), want old section picture intact", g.Nodes, ok)
		}
		b.expectQuietLog()
	})
}

func TestAddStreamlinesFromOpeningAndPanelWarnings(t *testing.T) {
	solving(t, func(b solverBench) {
		b.change("postProcess", func(s *flowtest.Script) {
			s.BeforeEnd = func(caseFolder string) {
				requests, _ := filepath.Glob(filepath.Join(caseFolder, "system", "flowSample_*"))
				for _, path := range requests {
					file := casegen.File{Path: "system/" + filepath.Base(path)}
					write := func(rel, content string) {
						target := filepath.Join(caseFolder, filepath.FromSlash(rel))
						_ = os.MkdirAll(filepath.Dir(target), 0o700)
						_ = os.WriteFile(target, []byte(content), 0o600)
					}
					write(casegen.SampledPatchPath(file, "87", "walls"), flowtest.WallFile())
					// 6780 points triggers the cut-line warning.
					write(casegen.StreamlineFile(file, "87", "V0001"), flowtest.LongTrackFile(6780))
				}
			}
		})
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")

		// Without an opening selected, AddStreamlines gives a message.
		b.press(panels.CommandAddStreamlines)
		b.expectStatus("opening")

		// Select inlet opening and add streamlines (40 points).
		inlet := b.book().Entries[0].Study.Openings[0].Patch
		b.choose(panels.OpeningRow("S1", inlet))
		b.press(panels.CommandAddStreamlines)

		streams := b.book().Entries[0].Views.Streams
		if len(streams) != 1 || streams[0].Opening != inlet || streams[0].Count != 40 {
			t.Fatalf("got streams %+v, want 1 stream on %s with Count=40", streams, inlet)
		}
		streamID := streams[0].ID
		if warn := b.control("streamWarnings." + streamID); !strings.Contains(warn.Text, "can be cut") {
			t.Errorf("got warning control %+v, want cut-line warning", warn)
		}

		// Edit count in panel.
		b.key(panels.StreamCountControl(streamID), "25")
		b.pause(time.Second)
		if got := b.book().Entries[0].Views.Streams[0].Count; got != 25 {
			t.Errorf("got Count=%d after edit, want 25", got)
		}
		if got := b.book().Entries[0].Views.Streams[0]; got.Name == "" {
			t.Errorf("stream has empty name: %+v", got)
		}
		b.expectQuietLog()
	})
}

func TestStreamStaysAfterSaveAndOpen(t *testing.T) {
	entry := pipeEntry()
	id := entry.Views.NewID()
	entry.Views.Streams = []studybook.Stream{{
		ID: id, Name: "Axis", PointsM: [][3]float64{{0.05, 0, 0}}, Count: 1,
	}}
	solving(t, func(b solverBench) {
		b.runner.Scripts["postProcess"] = flowtest.SampleScript(nil, []string{id}, []string{"walls"})
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")
		if g, ok := b.desk.Graphics("flow.result"); !ok || len(g.Nodes) != 2 {
			t.Fatalf("got graphics %+v (ok=%v), want walls and point stream", g, ok)
		}
		b.expectQuietLog()
	}, entry)
}
