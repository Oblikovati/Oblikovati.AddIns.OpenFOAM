// SPDX-License-Identifier: GPL-3.0-or-later

package panels_test

import (
	"slices"
	"strings"
	"testing"

	"oblikovati.org/api/types"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

func studyWithWallConditions() panels.StudyView {
	s := readyStudy()
	s.DefaultWalls = 2
	s.DefaultWallsKnown = true
	s.FaceAxes = map[study.PatchID]domain.Axis{
		"F0001": {Origin: domain.Point{0, 0.01, 0}, Direction: domain.Point{0, 0, 1}},
	}
	s.Entry.Study.Conditions = append(s.Entry.Study.Conditions,
		study.Condition{ID: "W1", Kind: study.ConditionSlipWall, Patch: "F0002"},
		study.Condition{
			ID: "W2", Kind: study.ConditionRotatingWall, Patch: "F0001",
			Value:     study.Quantity{Value: 10, Unit: "rad/s"},
			Origin:    [3]float64{0, 0.01, 0},
			Direction: [3]float64{0, 0, 1},
		},
	)
	return s
}

func appliedWithAxes(t *testing.T, entry studybook.Entry, control, text string, axes map[study.PatchID]domain.Axis) studybook.Entry {
	t.Helper()
	changed, err := panels.Apply(panels.Edit{Control: control, Text: text, FaceAxes: axes}, entry, twoBodies)
	if err != nil {
		t.Fatalf("%s = %q: %v", control, text, err)
	}
	return changed
}

func TestTreeListsWallConditionsUnderWalls(t *testing.T) {
	s := studyWithWallConditions()
	v := viewOf(s)
	v.Row = panels.WallRow("S1", "F0001")
	walls := rowOf(t, panels.Tree(v).Nodes, panels.WallsRow("S1"))
	if !walls.Expanded || walls.Label != "Walls (2)" || !strings.Contains(walls.Tooltip, "2 default walls") {
		t.Errorf("walls row: got label=%q expanded=%v tooltip=%q", walls.Label, walls.Expanded, walls.Tooltip)
	}
	if len(walls.Children) != 2 {
		t.Fatalf("got %d wall children, want 2", len(walls.Children))
	}
	if slip := walls.Children[0]; slip.ID != panels.WallRow("S1", "F0002") || slip.Label != "Slip, face 2" {
		t.Errorf("slip row: got %+v", slip)
	}
	rot := walls.Children[1]
	if rot.ID != panels.WallRow("S1", "F0001") || rot.Label != "Rotating, face 1" || !rot.Selected {
		t.Errorf("rotating row: got %+v", rot)
	}
	if len(rot.Menu) != 1 || rot.Menu[0].ID != panels.MenuRemove {
		t.Errorf("rotating row menu: got %+v, want Remove", rot.Menu)
	}
}

func TestParseWallRow(t *testing.T) {
	if id, patch, ok := panels.ParseWallRow(panels.WallRow("S1", "F0001")); !ok || id != "S1" || patch != "F0001" {
		t.Errorf("valid wall row: got %q, %q, %v", id, patch, ok)
	}
	for _, bad := range []string{"flow", "study/S1", "study/S1/walls", "study/S1/wall/", "study/S1/opening/L0001"} {
		if _, _, ok := panels.ParseWallRow(bad); ok {
			t.Errorf("ParseWallRow(%q): got ok=true, want false", bad)
		}
	}
}

func TestWallSectionControls(t *testing.T) {
	s := studyWithWallConditions()
	v := viewOf(s)
	v.Row = panels.WallRow("S1", "F0001")
	controls := panels.Inspector(v).Controls

	if btn := controlOf(t, controls, "addWallCondition"); btn.CommandID != panels.CommandAddWallCondition {
		t.Errorf("got addWallCondition button %+v", btn)
	}
	if findControl(controls, "value:W1") != nil {
		t.Error("slip wall should not show value control")
	}
	if btn := controlOf(t, controls, "removeWall.F0001"); btn.CommandID != panels.CommandRemoveCondition {
		t.Errorf("got removeWall button %+v", btn)
	}
	axis := controlOf(t, controls, "axis:W2")
	wantOpts := []string{"X", "Y", "Z", "Axis of face 1"}
	if axis.Value != "Axis of face 1" || !slices.Equal(axis.Options, wantOpts) {
		t.Errorf("got axis %+v, want value Axis of face 1 and options %q", axis, wantOpts)
	}
}

func TestWallInspectorEdits(t *testing.T) {
	s := studyWithWallConditions()
	changed := appliedWithAxes(t, s.Entry, "kind:W1", "Moving", s.FaceAxes)
	if w1, _ := changed.Study.ConditionOn("F0002"); w1.Kind != study.ConditionMovingWall || w1.Value.Unit != "m/s" {
		t.Errorf("slip -> moving: got %+v", w1)
	}
	changed = appliedWithAxes(t, changed, "axis:W2", "Y", s.FaceAxes)
	if w2, _ := changed.Study.ConditionOn("F0001"); w2.Origin != ([3]float64{}) || w2.Direction != ([3]float64{0, 1, 0}) {
		t.Errorf("axis -> Y: got origin=%v dir=%v", w2.Origin, w2.Direction)
	}
	changed = appliedWithAxes(t, changed, "axis:W2", "Axis of face 1", s.FaceAxes)
	if w2, _ := changed.Study.ConditionOn("F0001"); w2.Origin != ([3]float64{0, 0.01, 0}) || w2.Direction != ([3]float64{0, 0, 1}) {
		t.Errorf("axis -> cylinder: got origin=%v dir=%v", w2.Origin, w2.Direction)
	}
	moved := appliedWithAxes(t, changed, "kind:W2", "Moving", s.FaceAxes)
	moved = appliedWithAxes(t, moved, "axis:W2", "Axis of face 1", s.FaceAxes)
	if w2, _ := moved.Study.ConditionOn("F0001"); w2.Origin != ([3]float64{}) || w2.Direction != ([3]float64{0, 0, 1}) {
		t.Errorf("moving wall axis: got origin=%v dir=%v", w2.Origin, w2.Direction)
	}
	s.Entry = moved
	if got := controlOf(t, panels.Inspector(viewOf(s)).Controls, "axis:W2").Value; got != "Z" {
		t.Errorf("moving wall axis dropdown: got %q, want Z", got)
	}
	slipped := appliedWithAxes(t, moved, "kind:W2", "Slip", s.FaceAxes)
	if w2, _ := slipped.Study.ConditionOn("F0001"); w2.Kind != study.ConditionSlipWall || w2.Value != (study.Quantity{}) {
		t.Errorf("moving -> slip: got %+v", w2)
	}
}

func TestWallInspectorEditErrorsAndFindings(t *testing.T) {
	s := studyWithWallConditions()
	s.DefaultWalls = 1
	s.Findings = []study.Finding{{Code: study.CodeConditionDirection, Target: "W2"}}
	nodes := panels.Tree(viewOf(s)).Nodes
	if got := rowOf(t, nodes, panels.WallRow("S1", "F0001")).BadgeText; got != "1 missing" {
		t.Errorf("wall child badge: got %q, want 1 missing", got)
	}
	if got := rowOf(t, nodes, panels.WallsRow("S1")).BadgeText; got != "1 missing" {
		t.Errorf("walls parent badge: got %q, want 1 missing", got)
	}
	if !strings.Contains(rowOf(t, nodes, panels.WallsRow("S1")).Tooltip, "1 default wall.") {
		t.Errorf("singular tooltip: got %q", rowOf(t, nodes, panels.WallsRow("S1")).Tooltip)
	}
	if row, text, found := panels.FirstMissing(s); !found || row != panels.WallRow("S1", "F0001") || !strings.HasPrefix(text, "Face 1: ") {
		t.Errorf("FirstMissing: got row=%q text=%q found=%v", row, text, found)
	}
	for _, bad := range [][2]string{{"kind:W1", "Bogus"}, {"axis:W1", "X"}, {"axis:W2", "Bogus"}} {
		if _, err := panels.Apply(panels.Edit{Control: bad[0], Text: bad[1], FaceAxes: s.FaceAxes}, s.Entry, twoBodies); err == nil {
			t.Errorf("%s = %q: expected error, got nil", bad[0], bad[1])
		}
	}
}

func TestWallTaskPanelDraft(t *testing.T) {
	d := panels.NewWallDraft()
	panel := panels.WallPanel(d)
	if panel.ID != panels.WallTaskPanel || !panel.OKDisabled || findControl(panel.Controls, panels.ControlWallDraftValue) != nil {
		t.Fatalf("empty wall panel: got %+v, want OKDisabled and hidden value", panel)
	}
	d = panels.EditWallDraft(d, "kind", "Rotating")
	d.Faces = []panels.WallFaceDraft{{
		Label: "face 1",
		Axis:  &domain.Axis{Origin: domain.Point{0, 0.01, 0}, Direction: domain.Point{0, 0, 1}},
	}}
	d = panels.SyncWallDraftAxis(d)
	d = panels.EditWallDraft(d, panels.ControlWallDraftValue, "30")
	d = panels.EditWallDraft(d, "unit", "rpm")
	d.Problem = panels.WallProblem(d)
	panel = panels.WallPanel(d)
	if panel.OKDisabled || d.AxisLabel != "Axis of face 1" {
		t.Fatalf("valid rotating panel: disabled=%v axis=%q", panel.OKDisabled, d.AxisLabel)
	}
	if d.Origin != ([3]float64{0, 0.01, 0}) || d.Direction != ([3]float64{0, 0, 1}) {
		t.Errorf("got origin=%v dir=%v, want cylinder axis", d.Origin, d.Direction)
	}
	d.Problem = "This face is on a different body."
	if prob := controlOf(t, panels.WallPanel(d).Controls, "problem"); prob.CalloutSeverity != types.CalloutWarning {
		t.Errorf("got problem callout %+v, want warning", prob)
	}
}

func TestWallDraftEditsAndValidation(t *testing.T) {
	d := panels.EditWallDraft(panels.NewWallDraft(), "kind", "Unknown")
	if d.Kind != study.ConditionSlipWall {
		t.Errorf("unknown kind changed draft: %+v", d)
	}
	d.Faces = []panels.WallFaceDraft{{Label: "face 1"}}
	d = panels.EditWallDraft(d, "kind", "Moving")
	if panels.WallProblem(d) == "" {
		t.Error("empty value on Moving draft should report problem")
	}
	d = panels.EditWallDraft(d, panels.ControlWallDraftValue, "bad")
	if p := panels.WallProblem(d); !strings.Contains(p, "expected a number") {
		t.Errorf("bad number problem: got %q", p)
	}
	d = panels.EditWallDraft(d, panels.ControlWallDraftValue, "3")
	d = panels.EditWallDraft(d, "unit", "mm/s")
	d = panels.EditWallDraft(d, "axis", "Y")
	if d.Direction != ([3]float64{0, 1, 0}) || !d.AxisChosen || panels.WallProblem(d) != "" {
		t.Errorf("moving draft after edits: %+v", d)
	}
	d = panels.EditWallDraft(d, "kind", "Slip")
	if d.Value != (study.Quantity{}) || d.Text != "" || panels.WallProblem(d) != "" {
		t.Errorf("back to slip: %+v", d)
	}
}
