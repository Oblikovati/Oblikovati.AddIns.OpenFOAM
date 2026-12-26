// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
)

func (b bench) typeWall(control, text string) {
	b.Helper()
	b.desk.TypeInTaskPanel(panels.WallTaskPanel, control, text)
	b.flow.Settle()
	b.pause(time.Second)
}

func (b bench) endWall(accepted bool) {
	b.Helper()
	b.desk.EndTaskPanel(panels.WallTaskPanel, accepted)
	b.flow.Settle()
}

func TestAddSlipWallInSession(t *testing.T) {
	marked(t, func(b bench) {
		b.command(panels.CommandAddWallCondition)
		pick, active := b.desk.Picking()
		if !active || pick.PickID != panels.WallTaskPanel || !pick.Multi || !slices.Equal(pick.Accepts, []string{"face"}) {
			t.Fatalf("got pick %+v (active=%v), want multi face pick for %q", pick, active, panels.WallTaskPanel)
		}
		b.click(bore)
		b.endWall(true)

		s := b.onlyStudy()
		wall, found := s.ConditionOn("F0001")
		if !found || wall.Kind != study.ConditionSlipWall || wall.ID != "W1" {
			t.Fatalf("got wall condition %+v (found=%v), want slip wall W1 on F0001", wall, found)
		}
		row, ok := b.row(panels.WallRow("S1", "F0001"))
		if !ok || !row.Selected || row.Label != "Slip, face 1" {
			t.Errorf("got wall row %+v (ok=%v), want selected Slip, face 1", row, ok)
		}
		b.expectOutline("face:" + bore)
	})
}

func TestAddMovingWallInSession(t *testing.T) {
	marked(t, func(b bench) {
		b.command(panels.CommandAddWallCondition)
		b.click(bore)
		b.typeWall("kind", "Moving")
		b.typeWall(panels.ControlWallDraftValue, "2.5")
		b.typeWall("unit", "mm/s")
		b.typeWall("axis", "X")
		b.endWall(true)

		s := b.onlyStudy()
		wall, found := s.ConditionOn("F0001")
		if !found || wall.Kind != study.ConditionMovingWall {
			t.Fatalf("got wall condition %+v (found=%v), want movingWall", wall, found)
		}
		if wall.Value != (study.Quantity{Value: 2.5, Unit: "mm/s"}) || wall.Direction != ([3]float64{1, 0, 0}) {
			t.Errorf("got value=%v dir=%v, want 2.5 mm/s along +X", wall.Value, wall.Direction)
		}
	})
}

func TestAddRotatingWallUsesCylinderAxis(t *testing.T) {
	picking(t, hexPipeWithRoundAxis(), func(b bench) {
		b.store(encoded(t, openPipe()))
		b.pause(time.Second)

		b.command(panels.CommandAddWallCondition)
		b.click(bore)
		b.typeWall("kind", "Rotating")
		b.typeWall(panels.ControlWallDraftValue, "60")
		b.typeWall("unit", "rpm")

		panel, open := b.desk.TaskPanel(panels.WallTaskPanel)
		if !open || panel.OKDisabled {
			t.Fatalf("got wall panel %+v (open=%v), want open and OK enabled", panel, open)
		}
		axisCtrl, ok := findControl(panel.Controls, "axis")
		if !ok || !strings.HasPrefix(axisCtrl.Value, "Axis of ") {
			t.Fatalf("got axis control %+v (ok=%v), want cylinder axis selected", axisCtrl, ok)
		}
		b.endWall(true)

		s := b.onlyStudy()
		wall, found := s.ConditionOn("F0001")
		if !found || wall.Kind != study.ConditionRotatingWall {
			t.Fatalf("got wall condition %+v (found=%v), want rotatingWall", wall, found)
		}
		if wall.Value != (study.Quantity{Value: 60, Unit: "rpm"}) {
			t.Errorf("got value %v, want 60 rpm", wall.Value)
		}
		if wall.Origin != ([3]float64{0, 0.01, 0}) || wall.Direction != ([3]float64{0, 0, 1}) {
			t.Errorf("got origin=%v dir=%v, want [0 0.01 0] and [0 0 1]", wall.Origin, wall.Direction)
		}
	})
}

func TestRemoveWallConditionRestoresDefaultWallCount(t *testing.T) {
	marked(t, func(b bench) {
		wallsRow, ok := b.row(panels.WallsRow("S1"))
		if !ok || wallsRow.Label != "Walls (4)" {
			t.Fatalf("initial walls row: got %+v (ok=%v), want Walls (4)", wallsRow, ok)
		}

		b.command(panels.CommandAddWallCondition)
		b.click(bore)
		b.endWall(true)

		wallsRow, _ = b.row(panels.WallsRow("S1"))
		if wallsRow.Label != "Walls (3)" {
			t.Fatalf("after add: got %q, want Walls (3)", wallsRow.Label)
		}
		b.desk.SelectNode("flow.tree", panels.WallsRow("S1"))
		b.flow.Settle()
		b.expectOutline("face:"+outer, "face:"+end0, "face:"+end1)

		b.menu(panels.WallRow("S1", "F0001"), panels.MenuRemove)

		wallsRow, _ = b.row(panels.WallsRow("S1"))
		if wallsRow.Label != "Walls (4)" {
			t.Fatalf("after remove: got %q, want Walls (4)", wallsRow.Label)
		}
		if _, exists := b.row(panels.WallRow("S1", "F0001")); exists {
			t.Error("wall condition row stayed in tree after removal")
		}
		b.desk.SelectNode("flow.tree", panels.WallsRow("S1"))
		b.flow.Settle()
		b.expectOutline("face:"+bore, "face:"+outer, "face:"+end0, "face:"+end1)
	})
}

func TestWallToolCancelReplaceAndRefusals(t *testing.T) {
	marked(t, func(b bench) {
		// Opening pick ends when wall tool starts; Escape cancels wall tool cleanly.
		b.command(panels.CommandAddInlet)
		b.command(panels.CommandAddWallCondition)
		if _, open := b.desk.TaskPanel(panels.OpeningTaskPanel); open {
			t.Error("opening panel stayed open when wall tool started")
		}
		b.click(bore)
		b.expectOutline("face:" + bore)
		b.desk.PressEscape()
		b.flow.Settle()
		if _, open := b.desk.TaskPanel(panels.WallTaskPanel); open {
			t.Error("wall panel stayed open after cancel")
		}
		if len(b.onlyStudy().Conditions) != 2 {
			t.Fatalf("cancelled wall tool modified conditions: %+v", b.onlyStudy().Conditions)
		}

		// Replace an existing wall condition on the same face keeps its ID.
		b.command(panels.CommandAddWallCondition)
		b.click(bore)
		b.endWall(true)
		b.command(panels.CommandAddWallCondition)
		b.click(bore)
		b.typeWall("kind", "Moving")
		b.typeWall(panels.ControlWallDraftValue, "3")
		b.endWall(true)
		wall, found := b.onlyStudy().ConditionOn("F0001")
		if !found || wall.ID != "W1" || wall.Kind != study.ConditionMovingWall || wall.Value.Value != 3 {
			t.Fatalf("replaced wall condition: got %+v (found=%v), want W1 movingWall 3", wall, found)
		}

		// Remove via Flow.RemoveCondition removes selected wall condition.
		b.command(panels.CommandRemoveCondition)
		if _, stillThere := b.onlyStudy().ConditionOn("F0001"); stillThere {
			t.Error("Flow.RemoveCondition did not remove selected wall condition")
		}
	})
}

func TestWallToolRefusesWholeFaceOpening(t *testing.T) {
	snap := withBody(withKeys(hexPipe(), bore, outer, end0, end1), "pipe")
	picking(t, snap, func(b bench) {
		entry := waterEntry()
		entry.Study.Domain = study.DomainFluidBody
		entry.Study.AddOpening(end0, 0)
		b.store(encoded(t, entry))
		b.pause(time.Second)

		b.command(panels.CommandAddWallCondition)
		b.click(end0)
		panel, open := b.desk.TaskPanel(panels.WallTaskPanel)
		if !open || !panel.OKDisabled {
			t.Fatalf("whole-face opening click: got panel %+v (open=%v), want OKDisabled=true", panel, open)
		}
		b.expectStatus("This face is an opening. Click a wall face of the body.")
		b.endWall(false)
	})
}
