// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"math"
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

func solvedWithSection(t *testing.T, test func(b solverBench, viewID string)) {
	t.Helper()
	solving(t, func(b solverBench) {
		b.sampleWithNames([]string{"V0001"}, []string{"walls"})
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")
		b.press(panels.CommandAddSection)
		sec := b.book().Entries[0].Views.Sections[0]
		test(b, sec.ID)
	})
}

func expectNear(t *testing.T, got, want [3]float64, tol float64) {
	t.Helper()
	for i := range 3 {
		if math.Abs(got[i]-want[i]) > tol {
			t.Errorf("got %v, want %v within %g", got, want, tol)
			return
		}
	}
}

func TestNewSectionIsInTheMiddle(t *testing.T) {
	solving(t, func(b solverBench) {
		b.sampleWithNames([]string{"V0001"}, []string{"walls"})
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")
		b.press(panels.CommandAddSection)

		views := b.book().Entries[0].Views
		if !views.NoWalls || len(views.Sections) != 1 {
			t.Fatalf("got NoWalls=%v with %d sections, want true and 1", views.NoWalls, len(views.Sections))
		}
		sec := views.Sections[0]
		expectNear(t, sec.AtM, [3]float64{0.05, 0, 0}, 1e-6)
		expectNear(t, sec.Normal, [3]float64{1, 0, 0}, 1e-6)
		if row, found := b.row(panels.ViewRow("S1", sec.ID)); !found || !row.Selected {
			t.Errorf("got section row %+v (found=%v), want selected", row, found)
		}
		if h := b.desk.Handles("flow.section"); len(h) != 1 || h[0].ID != "position" || math.Abs(h[0].Position.X-5) > 1e-4 {
			t.Errorf("got handles %+v, want position at (5,0,0) cm", h)
		}
		if g, ok := b.desk.Graphics("flow.result"); !ok || len(g.Nodes) != 1 || g.Nodes[0].Id != sec.ID {
			t.Errorf("got result nodes %+v (ok=%v), want only %q", g.Nodes, ok, sec.ID)
		}
		b.expectQuietLog()
	})
}

func TestOnlyTheEndOfADragStartsASample(t *testing.T) {
	solvedWithSection(t, func(b solverBench, viewID string) {
		before := b.samples()
		b.desk.DragHandle("flow.section", "position",
			domain.Point{6, 0, 0},
			domain.Point{7, 0, 0},
			domain.Point{8, 0, 0},
		)
		b.rest()
		if got := b.samples() - before; got != 1 {
			t.Errorf("got %d samples for a 3-step drag, want 1", got)
		}
		sec := b.book().Entries[0].Views.Sections[0]
		if math.Abs(sec.AtM[0]-0.08) > 1e-6 {
			t.Errorf("got AtM=%v after drag, want [0.08 0 0]", sec.AtM)
		}
		if got := b.control(panels.SectionPositionControl(viewID)).Value; got != "80" {
			t.Errorf("got position control %q, want \"80\"", got)
		}
		if h := b.desk.Handles("flow.section"); len(h) != 1 || math.Abs(h[0].Position.X-8) > 1e-4 {
			t.Errorf("got handles %+v, want position at X=8 cm", h)
		}
		b.expectQuietLog()
	})
}

func TestSecondDragEndsTheFirstSample(t *testing.T) {
	solvedWithSection(t, func(b solverBench, _ string) {
		b.holdSample()
		b.desk.DragHandle("flow.section", "position", domain.Point{6, 0, 0})
		b.rest()
		if b.running() == "" {
			t.Fatal("expected first drag sample to be running")
		}
		b.freeSample()
		b.desk.DragHandle("flow.section", "position", domain.Point{8, 0, 0})
		b.rest()
		if line := b.running(); line != "" {
			t.Errorf("%q still runs after second drag", line)
		}
		sec := b.book().Entries[0].Views.Sections[0]
		if math.Abs(sec.AtM[0]-0.08) > 1e-6 {
			t.Errorf("got AtM=%v, want [0.08 0 0]", sec.AtM)
		}
		if h := b.desk.Handles("flow.section"); len(h) != 1 || math.Abs(h[0].Position.X-8) > 1e-4 {
			t.Errorf("got handles %+v, want X=8 cm", h)
		}
		b.expectQuietLog()
	})
}

func TestDragOutOfTheFluidGoesBack(t *testing.T) {
	solvedWithSection(t, func(b solverBench, viewID string) {
		beforeGraphics, _ := b.desk.Graphics("flow.result")
		// Simulate OpenFOAM writing no VTP file when the plane origin is outside [0, 0.1].
		b.change("postProcess", func(s *flowtest.Script) {
			s.BeforeEnd = func(caseFolder string) {
				requests, _ := filepath.Glob(filepath.Join(caseFolder, "system", "flowSample_*"))
				for _, path := range requests {
					raw, _ := os.ReadFile(path)
					if strings.Contains(string(raw), "point (0.2 ") {
						continue // outside fluid: OpenFOAM writes no file
					}
					file := casegen.File{Path: "system/" + filepath.Base(path)}
					target := filepath.Join(caseFolder, filepath.FromSlash(casegen.SectionFile(file, "87", viewID)))
					_ = os.MkdirAll(filepath.Dir(target), 0o700)
					_ = os.WriteFile(target, []byte(flowtest.PlaneFile()), 0o600)
				}
			}
		})

		// 1) Outside fluid (20 cm = 200 mm)
		b.desk.DragHandle("flow.section", "position", domain.Point{20, 0, 0})
		b.rest()
		sec := b.book().Entries[0].Views.Sections[0]
		if math.Abs(sec.AtM[0]-0.05) > 1e-6 {
			t.Errorf("got AtM=%v after out-of-fluid drag, want earlier [0.05 0 0]", sec.AtM)
		}
		if h := b.desk.Handles("flow.section"); len(h) != 1 || math.Abs(h[0].Position.X-5) > 1e-4 {
			t.Errorf("got handles %+v after out-of-fluid drag, want reset to X=5 cm", h)
		}
		if after, ok := b.desk.Graphics("flow.result"); !ok || len(after.Nodes) != len(beforeGraphics.Nodes) {
			t.Errorf("old picture did not stay after out-of-fluid drag: %+v", after)
		}
		b.expectStatus("fluid")

		// 2) Refused by casegen (at inlet opening x = 0)
		b.desk.DragHandle("flow.section", "position", domain.Point{0, 0, 0})
		b.rest()
		sec = b.book().Entries[0].Views.Sections[0]
		if math.Abs(sec.AtM[0]-0.05) > 1e-6 {
			t.Errorf("got AtM=%v after opening drag, want earlier [0.05 0 0]", sec.AtM)
		}
		if h := b.desk.Handles("flow.section"); len(h) != 1 || math.Abs(h[0].Position.X-5) > 1e-4 {
			t.Errorf("got handles %+v after opening drag, want reset to X=5 cm", h)
		}
		b.expectQuietLog()
	})
}

func TestHandleGoesWithTheSelection(t *testing.T) {
	solvedWithSection(t, func(b solverBench, viewID string) {
		if len(b.desk.Handles("flow.section")) != 1 {
			t.Fatal("want handle when section row is selected")
		}
		b.choose(pipeRow)
		if len(b.desk.Handles("flow.section")) != 0 {
			t.Error("handle stayed when selection left section row")
		}
		b.choose(panels.ViewRow("S1", viewID))
		if len(b.desk.Handles("flow.section")) != 1 {
			t.Error("handle did not return when section row was selected again")
		}
		b.desk.AddPart("Other", widerPipe())
		b.rest()
		if len(b.desk.Handles("flow.section")) != 0 {
			t.Error("handle present on another document")
		}
		b.desk.Activate(1)
		b.rest()
		if len(b.desk.Handles("flow.section")) != 0 {
			t.Error("handle stayed after returning from another document with results hidden")
		}
		b.expectQuietLog()
	})
}

func TestHandleGoesAtFinish(t *testing.T) {
	solvedWithSection(t, func(b solverBench, _ string) {
		// Shear hides sections and handle.
		b.key(panels.ControlQuantity, "Wall shear stress")
		b.rest()
		if len(b.desk.Handles("flow.section")) != 0 {
			t.Error("handle stayed on Wall shear stress")
		}
		b.key(panels.ControlQuantity, "Velocity")
		b.rest()
		if len(b.desk.Handles("flow.section")) != 1 {
			t.Error("handle did not return on Velocity")
		}
		// Hide results hides handle.
		b.press(panels.CommandHide)
		if len(b.desk.Handles("flow.section")) != 0 {
			t.Error("handle stayed after Hide results")
		}
		b.press(panels.CommandShow)
		if len(b.desk.Handles("flow.section")) != 1 {
			t.Error("handle did not return after Show results")
		}
		// Finish Flow removes handle.
		b.press(panels.CommandFinish)
		if len(b.desk.Handles("flow.section")) != 0 {
			t.Error("handle stayed after Finish Flow")
		}
		b.expectQuietLog()
	})
}

func TestPositionInThePanelMovesTheHandle(t *testing.T) {
	solvedWithSection(t, func(b solverBench, viewID string) {
		posID := panels.SectionPositionControl(viewID)
		limitID := panels.SectionLimitControl(viewID)
		// Partial/invalid number does not save or move the handle, and study stays Ready.
		b.key(posID, "60,")
		b.pause(time.Second)
		if ctrl := b.control(posID); ctrl.ValidationText == "" {
			t.Errorf("got empty ValidationText for %q", ctrl.Value)
		}
		if math.Abs(b.book().Entries[0].Views.Sections[0].AtM[0]-0.05) > 1e-6 {
			t.Error("invalid position changed the saved section")
		}
		if h := b.desk.Handles("flow.section"); len(h) != 1 || math.Abs(h[0].Position.X-5) > 1e-4 {
			t.Errorf("handle moved on invalid position: %+v", h)
		}
		if state := b.control("state"); state.Title != "Ready" {
			t.Errorf("got study state %q with view draft error, want Ready", state.Title)
		}

		// Valid position moves handle and saves section.
		b.key(posID, "70")
		b.pause(time.Second)
		if math.Abs(b.book().Entries[0].Views.Sections[0].AtM[0]-0.07) > 1e-6 {
			t.Errorf("got AtM=%v, want [0.07 0 0]", b.book().Entries[0].Views.Sections[0].AtM)
		}
		if h := b.desk.Handles("flow.section"); len(h) != 1 || math.Abs(h[0].Position.X-7) > 1e-4 {
			t.Errorf("got handles %+v, want X=7 cm", h)
		}

		// Limit sets SizeM, empty clears it.
		b.key(limitID, "40")
		b.pause(time.Second)
		if got := b.book().Entries[0].Views.Sections[0].SizeM; math.Abs(got-0.04) > 1e-6 {
			t.Errorf("got SizeM=%v, want 0.04", got)
		}
		b.key(limitID, "")
		b.pause(time.Second)
		if got := b.book().Entries[0].Views.Sections[0].SizeM; got != 0 {
			t.Errorf("got SizeM=%v after clearing limit, want 0", got)
		}
		b.expectQuietLog()
	})
}

func TestDirectionOfAnOpening(t *testing.T) {
	solvedWithSection(t, func(b solverBench, viewID string) {
		dirID := panels.SectionDirectionControl(viewID)
		ctrl := b.control(dirID)
		if !strings.Contains(strings.Join(ctrl.Options, ","), "Inlet 1") {
			t.Fatalf("got direction options %q, want Inlet 1 included", ctrl.Options)
		}
		// Inlet 1 is at x=0 with outward normal (-1, 0, 0).
		b.key(dirID, "Inlet 1")
		b.rest()
		sec := b.book().Entries[0].Views.Sections[0]
		if math.Abs(sec.Normal[0]+1) > 1e-4 || math.Abs(sec.Normal[1]) > 1e-4 || math.Abs(sec.Normal[2]) > 1e-4 {
			t.Errorf("got Normal=%v for Inlet 1, want [-1 0 0]", sec.Normal)
		}
		if h := b.desk.Handles("flow.section"); len(h) != 1 || h[0].Direction == nil || math.Abs(h[0].Direction.X+1) > 1e-4 {
			t.Errorf("got handle %+v, want direction (-1, 0, 0)", h)
		}
		// Switch to Y axis.
		b.key(dirID, "Y")
		b.rest()
		sec = b.book().Entries[0].Views.Sections[0]
		if sec.Normal != [3]float64{0, 1, 0} {
			t.Errorf("got Normal=%v for Y, want [0 1 0]", sec.Normal)
		}
		b.expectQuietLog()
	})
}

func TestSectionStaysAfterSaveAndOpen(t *testing.T) {
	solvedWithSection(t, func(b solverBench, viewID string) {
		b.key(panels.SectionNameControl(viewID), "Mid")
		b.pause(time.Second)
		b.key(panels.SectionPositionControl(viewID), "60")
		b.pause(time.Second)
		b.key(panels.SectionLimitControl(viewID), "40")
		b.pause(time.Second)

		raw := b.stored()
		b.press(panels.CommandFinish)
		b.store(raw)
		b.press("Flow.Open")
		b.pause(time.Second)

		views := b.book().Entries[0].Views
		if !views.NoWalls || len(views.Sections) != 1 {
			t.Fatalf("got views %+v after reopen, want 1 section with NoWalls=true", views)
		}
		want := studybook.Section{ID: viewID, Name: "Mid", AtM: [3]float64{0.06, 0, 0}, Normal: [3]float64{1, 0, 0}, SizeM: 0.04}
		if views.Sections[0] != want {
			t.Errorf("got section %+v, want %+v", views.Sections[0], want)
		}
		b.choose(panels.ViewRow("S1", viewID))
		b.press(panels.CommandShow)
		if h := b.desk.Handles("flow.section"); len(h) != 1 || math.Abs(h[0].Position.X-6) > 1e-4 {
			t.Errorf("got handles %+v after reopen and Show, want X=6 cm", h)
		}
		b.expectQuietLog()
	})
}

func TestRemoveSectionByMenuAndCommand(t *testing.T) {
	solvedWithSection(t, func(b solverBench, viewID string) {
		b.menu(panels.ViewRow("S1", viewID), panels.MenuRemove)
		b.rest()
		if len(b.book().Entries[0].Views.Sections) != 0 {
			t.Fatalf("got %d sections after menu Remove, want 0", len(b.book().Entries[0].Views.Sections))
		}
		if len(b.desk.Handles("flow.section")) != 0 {
			t.Error("handle stayed after removing section")
		}
		// Add another and remove via Flow.RemoveView.
		b.press(panels.CommandAddSection)
		if len(b.book().Entries[0].Views.Sections) != 1 {
			t.Fatal("second section not added")
		}
		b.press(panels.CommandRemoveView)
		if len(b.book().Entries[0].Views.Sections) != 0 {
			t.Error("section not removed by Flow.RemoveView")
		}
		b.expectQuietLog()
	})
}
