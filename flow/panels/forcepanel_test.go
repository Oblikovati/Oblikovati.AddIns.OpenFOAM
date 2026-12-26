// SPDX-License-Identifier: GPL-3.0-or-later

package panels_test

import (
	"slices"
	"strings"
	"testing"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

func studyWithForce() panels.StudyView {
	s := studyWithViews()
	s.Openings[0].Normal = [3]float64{-1, 0, 0}
	s.Openings[1].Normal = [3]float64{1, 0, 0}
	s.FaceAxes = map[study.PatchID]domain.Axis{
		"F0001": {Origin: domain.Point{0, 0.02, 0}, Direction: domain.Point{0, 0, 1}},
	}
	s.Entry.Views.Forces[0] = studybook.ForceGroup{
		ID: "V0004", Name: "Bore", Walls: []study.PatchID{"F0001"},
		AtM: [3]float64{0, 0, 0}, Axis: [3]float64{1, 0, 0},
	}
	s.Entry.Run.ViewValues = []pipeline.ReportedValue{
		{Name: "force.V0004.force.total", Unit: "N", Definition: "total force of the fluid on face 1 along X; the pressure part uses pressures relative to the reference pressure of 0 Pa", Value: 5.29e-6, Outcome: pipeline.Complete},
		{Name: "force.V0004.force.pressure", Unit: "N", Definition: "pressure force of the fluid on face 1 along X; the pressure part uses pressures relative to the reference pressure of 0 Pa", Value: -2.97e-9, Outcome: pipeline.Complete},
		{Name: "force.V0004.force.viscous", Unit: "N", Definition: "viscous force of the fluid on face 1 along X; the pressure part uses pressures relative to the reference pressure of 0 Pa", Value: 5.30e-6, Outcome: pipeline.Complete},
		{Name: "force.V0004.moment.total", Unit: "N*m", Definition: "total moment of the fluid on face 1 about X; the pressure part uses pressures relative to the reference pressure of 0 Pa", Value: -5.29e-8, Outcome: pipeline.Complete},
		{Name: "force.V0004.moment.pressure", Unit: "N*m", Definition: "pressure moment of the fluid on face 1 about X; the pressure part uses pressures relative to the reference pressure of 0 Pa", Value: 0, Outcome: pipeline.Complete},
		{Name: "force.V0004.moment.viscous", Unit: "N*m", Definition: "viscous moment of the fluid on face 1 about X; the pressure part uses pressures relative to the reference pressure of 0 Pa", Value: -5.29e-8, Outcome: pipeline.Complete},
	}
	return s
}

func TestForcePanelAndAxisChoices(t *testing.T) {
	s := studyWithForce()
	v := viewOf(s)
	v.Row = panels.ViewRow("S1", "V0004")
	controls := panels.Inspector(v).Controls

	if c := controlOf(t, controls, "addForce"); c.CommandID != panels.CommandAddForce || c.Text != "Add force" {
		t.Errorf("got addForce button %+v", c)
	}
	axis := controlOf(t, controls, panels.ForceAxisControl("V0004"))
	wantOpts := []string{"X", "Y", "Z", "Inlet 1", "Outlet 1", "Axis of face 1"}
	if axis.Value != "X" || !slices.Equal(axis.Options, wantOpts) {
		t.Errorf("got axis %+v, want value X and options %q", axis, wantOpts)
	}
	if faces := controlOf(t, controls, "forceFaces.V0004"); faces.Text != "face 1" {
		t.Errorf("got faces readout %q, want face 1", faces.Text)
	}
	if val := controlOf(t, controls, "forceValue.V0004.force.total"); val.Text != "5.29e-6 N" {
		t.Errorf("got force total %q, want 5.29e-6 N", val.Text)
	}
	if val := controlOf(t, controls, "forceValue.V0004.moment.total"); val.Text != "-5.29e-8 N*m" {
		t.Errorf("got moment total %q, want -5.29e-8 N*m", val.Text)
	}
	gotRows := map[string][]string{}
	for _, row := range controlOf(t, controls, panels.ControlValues).TableRows {
		gotRows[row.Key] = row.Cells
	}
	if want := []string{"Bore, F", "5.29e-6 N", "Complete"}; !slices.Equal(gotRows["force.V0004.force.total"], want) {
		t.Errorf("got force table row %q, want %q", gotRows["force.V0004.force.total"], want)
	}
	if want := []string{"Bore, M", "-5.29e-8 N*m", "Complete"}; !slices.Equal(gotRows["force.V0004.moment.total"], want) {
		t.Errorf("got moment table row %q, want %q", gotRows["force.V0004.moment.total"], want)
	}
}

func TestForceEditsAndAxisSelection(t *testing.T) {
	s := studyWithForce()
	changed, err := panels.Apply(panels.Edit{
		Control: panels.ForceAxisControl("V0004"), Text: "Axis of face 1",
		Openings: s.Openings, FaceAxes: s.FaceAxes,
	}, s.Entry, twoBodies)
	if err != nil {
		t.Fatal(err)
	}
	fg := changed.Views.Forces[0]
	if fg.AtM != [3]float64{0, 0.02, 0} || fg.Axis != [3]float64{0, 0, 1} {
		t.Errorf("got AtM=%v Axis=%v, want [0 0.02 0] and [0 0 1]", fg.AtM, fg.Axis)
	}
	if s.Entry.Views.Forces[0].Axis != ([3]float64{1, 0, 0}) {
		t.Error("Apply mutated its input ForceGroup")
	}
	renamed, err := panels.Apply(panels.Edit{Control: panels.ForceNameControl("V0004"), Text: "Pipe wall"}, changed, twoBodies)
	if err != nil || renamed.Views.Forces[0].Name != "Pipe wall" {
		t.Errorf("rename force: got %+v, %v", renamed.Views.Forces[0], err)
	}
	if _, err := panels.Apply(panels.Edit{Control: panels.ForceNameControl("V0004"), Text: "   "}, changed, twoBodies); err == nil {
		t.Error("blank force name was accepted")
	}
	if !panels.IsTyped(panels.ForceNameControl("V0004")) || panels.IsTyped(panels.ForceAxisControl("V0004")) {
		t.Error("wrong IsTyped classification for force controls")
	}
}

func TestForceTaskPanelStates(t *testing.T) {
	empty := panels.ForcePanel(panels.ForceDraft{Problem: "Click a face of this body."})
	if empty.ID != panels.ForceTaskPanel || !empty.OKDisabled {
		t.Fatalf("empty force panel: got %+v, want OKDisabled=true", empty)
	}
	filled := panels.ForcePanel(panels.ForceDraft{Faces: []string{"face 1", "face 2"}})
	if filled.OKDisabled {
		t.Error("filled force panel disabled OK")
	}
	if faces := controlOf(t, filled.Controls, "faces"); !strings.Contains(faces.Text, "face 1") || !strings.Contains(faces.Text, "face 2") {
		t.Errorf("got faces readout %q, want face 1 and face 2", faces.Text)
	}
}

func TestSelectedTableRowShowsDefinitionBelowTable(t *testing.T) {
	s := studyWithForce()
	s.Entry.Run.Values[4].Definition = "area mean of the static pressure on the inlet L0001 minus that on the outlet L0002"
	v := viewOf(s)
	v.ReadOnly = "A newer Flow wrote these studies."
	v.SelectedValue = "pressureDrop"
	controls := panels.Inspector(v).Controls
	section := controlOf(t, controls, "section.results").Children
	tableIdx := slices.IndexFunc(section, func(c wire.PanelControlSpec) bool { return c.ID == panels.ControlValues })
	defIdx := slices.IndexFunc(section, func(c wire.PanelControlSpec) bool { return c.ID == "valueDefinition" })
	if tableIdx < 0 || defIdx != tableIdx+1 {
		t.Fatalf("got table at %d and valueDefinition at %d, want valueDefinition directly below table", tableIdx, defIdx)
	}
	if got := section[defIdx].Text; !strings.Contains(got, "Inlet 1") || !strings.Contains(got, "Outlet 1") {
		t.Errorf("got definition %q, want user opening names", got)
	}
	v.SelectedValue = "force.V0004.force.pressure"
	def := controlOf(t, panels.Inspector(v).Controls, "valueDefinition")
	if !strings.Contains(def.Text, "reference pressure of 0 Pa") {
		t.Errorf("got force definition %q, want reference pressure of 0 Pa", def.Text)
	}
}
