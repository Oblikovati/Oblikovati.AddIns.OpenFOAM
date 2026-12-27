// SPDX-License-Identifier: GPL-3.0-or-later

package panels_test

import (
	"slices"
	"strings"
	"testing"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"

	"oblikovati.org/flow/flow/hosttest"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
)

// edited makes the edits of the user, "control=text", and judges the draft.
func edited(d panels.OpeningDraft, edits ...string) panels.OpeningDraft {
	for _, edit := range edits {
		control, text, _ := strings.Cut(edit, "=")
		d = panels.EditOpening(d, control, text)
	}
	d.Problem = panels.OpeningProblem(d)
	return d
}

// drafts has each state of the panel that looks different.
func drafts() map[string]panels.OpeningDraft {
	inlet, outlet := panels.NewOpeningDraft(true), panels.NewOpeningDraft(false)
	one, two := inlet, outlet
	one.FaceKey, one.Loops = "0c", []panels.LoopChoice{{DiameterMM: 9.987}}
	two.FaceKey, two.Loops = "0e", []panels.LoopChoice{{DiameterMM: 6}, {DiameterMM: 2.5}, {Fault: "loop 3 is not flat"}}
	inner := inlet
	inner.FaceKey, inner.Loops, inner.Selected = "0f", []panels.LoopChoice{{DiameterMM: 10}, {DiameterMM: 10, FrontInPart: true}}, 1
	return map[string]panels.OpeningDraft{
		"opening.inner": edited(inner, "value=0.5"),
		"opening.start": edited(inlet), "opening.novalue": edited(one), "opening.inlet": edited(one, "value=0.5"),
		"opening.outlet": edited(two), "opening.fault": edited(two, "loop=3: not possible"),
	}
}

func TestOpeningPanelsAreTheGoldenOnes(t *testing.T) {
	for name, d := range drafts() {
		panel := panels.OpeningPanel(d)
		compareGolden(t, name+".json", indented(t, panel))
		if _, err := client.New(hosttest.NewDesk()).TaskPanels().Show(panel); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestOKNeedsAFaceAndAValue(t *testing.T) {
	for name, want := range map[string]string{
		"opening.start": "Click the face", "opening.novalue": "Give a value", "opening.inlet": "", "opening.outlet": "", "opening.fault": "loop 3 is not flat",
	} {
		panel := panels.OpeningPanel(drafts()[name])
		if panel.ID != "flow.opening" || panel.OKDisabled != (want != "") {
			t.Errorf("%s: got the panel %q (OK disabled: %v), want flow.opening with the problem %q", name, panel.ID, panel.OKDisabled, want)
		}
		found := findControl(panel.Controls, "problem")
		if (found == nil) != (want == "") || found != nil && !strings.Contains(found.Text, want) {
			t.Errorf("%s: got the problem %+v, want %q", name, found, want)
		}
	}
}

func TestFirstValuesOfAnOpening(t *testing.T) {
	inlet, outlet := panels.NewOpeningDraft(true), panels.NewOpeningDraft(false)
	if inlet.Kind != study.ConditionFlowRateInlet || inlet.Text != "" || inlet.Value.Unit != "l/min" {
		t.Errorf("got the inlet %+v, want a volume flow in l/min without a value", inlet)
	}
	if outlet.Kind != study.ConditionPressureOutlet || outlet.Text != "0" || outlet.Value != (study.Quantity{Unit: "Pa"}) {
		t.Errorf("got the outlet %+v, want 0 Pa", outlet)
	}
	if a, b := panels.OpeningPanel(inlet).Title, panels.OpeningPanel(outlet).Title; a != "Add inlet" || b != "Add outlet" {
		t.Errorf("got the titles %q and %q", a, b)
	}
}

func TestValueOfADraft(t *testing.T) {
	start := drafts()["opening.novalue"]
	for text, want := range map[string]string{
		"2.5": "", " 2.": "", "1e-3": "", "": "Give a value", "  ": "Give a value", "2,5": "with a point", "fast": "with a point", "0": "above 0", "-1": "above 0",
	} {
		if got := edited(start, "value="+text); want == "" && got.Problem != "" || !strings.Contains(got.Problem, want) || got.Text != text {
			t.Errorf("%q: got the text %q and the problem %q, want %q", text, got.Text, got.Problem, want)
		}
	}
	if got := edited(start, "value=2.5", "value=2.x").Value.Value; got != 2.5 {
		t.Errorf("got the value %v after a wrong text, want the one before it", got)
	}
	if got := edited(drafts()["opening.outlet"], "value=-20"); got.Problem != "" || got.Value.Value != -20 {
		t.Errorf("got %+v, want a pressure below 0", got)
	}
}

func TestKindAndUnitOfADraft(t *testing.T) {
	d := edited(drafts()["opening.inlet"], "unit=l/s")
	if d.Value != (study.Quantity{Value: 0.5, Unit: "l/s"}) || d.Text != "0.5" {
		t.Errorf("got %+v after a new unit, want the same number", d)
	}
	d = edited(d, "kind=Inlet, speed")
	if d.Kind != study.ConditionVelocityInlet || d.Value.Unit != "m/s" || d.Text != "" || d.Problem == "" {
		t.Errorf("got %+v after a new kind, want a speed without a value", d)
	}
	for _, edit := range []string{"kind=Outlet, pressure", "kind=other", "unit=bar", "loop=9: 4 mm", "other=1"} {
		if got := edited(d, edit); got.Kind != d.Kind || got.Value != d.Value || got.Selected != d.Selected {
			t.Errorf("%s: got %+v, want no change", edit, got)
		}
	}
}

func TestListOfTheOpeningsOfAFace(t *testing.T) {
	d := drafts()["opening.outlet"]
	list := controlOf(t, panels.OpeningPanel(d).Controls, "loop")
	if want := []string{"1: 6 mm", "2: 2.5 mm", "3: not possible"}; !slices.Equal(list.Options, want) || list.Value != want[0] {
		t.Errorf("got the list %q with %q, want %q with the first one", list.Options, list.Value, want)
	}
	if got := edited(d, "loop=2: 2.5 mm").Selected; got != 1 {
		t.Errorf("got the selected place %d, want 1", got)
	}
	d.Loops = d.Loops[:1]
	if one := controlOf(t, panels.OpeningPanel(d).Controls, "loop"); one.Kind != types.PanelLabel || one.Text != "6 mm" {
		t.Errorf("got the control %+v for one opening, want only its diameter", one)
	}
	d.Loops[0].WholeFace = true
	if whole := controlOf(t, panels.OpeningPanel(d).Controls, "loop"); whole.Text != "Complete face, 6 mm" {
		t.Errorf("got the text %q for the face itself", whole.Text)
	}
}

func TestAddButtonsNeedAWritableStudy(t *testing.T) {
	for name, want := range map[string]bool{"new": true, "readonly": false} {
		for _, id := range []string{"addInlet", "addOutlet"} {
			button := controlOf(t, panels.Inspector(views()[name]).Controls, id)
			if enabled := button.Enabled == nil || *button.Enabled; enabled != want {
				t.Errorf("%s: the button %s is enabled: %v, want %v", name, id, enabled, want)
			}
		}
	}
}

func TestValueText(t *testing.T) {
	for want, q := range map[string]study.Quantity{"0.5 l/min": {Value: 0.5, Unit: "l/min"}, "0 Pa": {Unit: "Pa"}, "-1.25 bar": {Value: -1.25, Unit: "bar"}} {
		if got := panels.ValueText(q); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestWallsRow(t *testing.T) {
	if row := findRow(panels.Tree(viewOf(readyStudy())).Nodes, panels.WallsRow("S1")); row == nil {
		t.Error("the tree has no row with the ID of the walls")
	}
}

func TestOpeningPanelOffersMassAndOutflowKinds(t *testing.T) {
	checkOptions := func(d panels.OpeningDraft, want []string) {
		t.Helper()
		got := controlOf(t, panels.OpeningPanel(d).Controls, "kind").Options
		if !slices.Equal(got, want) {
			t.Errorf("got options %q, want %q", got, want)
		}
	}
	checkOptions(drafts()["opening.inlet"], []string{"Inlet, volume flow", "Inlet, mass flow", "Inlet, speed", "Inlet, total pressure"})
	checkOptions(drafts()["opening.outlet"], []string{"Outlet, pressure", "Outlet, volume flow", "Outlet, mass flow"})

	massInlet := edited(drafts()["opening.inlet"], "kind=Inlet, mass flow", "value=0.5")
	expectDraft(t, massInlet, study.ConditionMassFlowInlet, study.Quantity{Value: 0.5, Unit: "kg/s"}, "")
	if label := controlOf(t, panels.OpeningPanel(massInlet).Controls, "label.value").Text; label != "Mass flow" {
		t.Errorf("mass inlet label: got %q, want Mass flow", label)
	}

	outletDraft := drafts()["opening.outlet"]
	expectDraft(t, edited(outletDraft, "kind=Outlet, volume flow", "value=0"),
		study.ConditionFlowRateOutlet, study.Quantity{Value: 0, Unit: "l/min"}, "above 0")
	expectDraft(t, edited(outletDraft, "kind=Outlet, mass flow", "unit=g/s", "value=1.5"),
		study.ConditionMassFlowOutlet, study.Quantity{Value: 1.5, Unit: "g/s"}, "")
}

func expectDraft(t *testing.T, got panels.OpeningDraft, kind study.ConditionKind, value study.Quantity, problem string) {
	t.Helper()
	if got.Kind != kind || got.Value != value {
		t.Errorf("got %s %v, want %s %v", got.Kind, got.Value, kind, value)
	}
	if (problem == "") != (got.Problem == "") || !strings.Contains(got.Problem, problem) {
		t.Errorf("got problem %q, want %q", got.Problem, problem)
	}
}
