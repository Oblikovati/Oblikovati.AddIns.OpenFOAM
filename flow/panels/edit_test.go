// SPDX-License-Identifier: GPL-3.0-or-later

package panels_test

import (
	"math"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

var twoBodies = []panels.BodyChoice{{Key: "pipe", Name: "Solid1"}, {Key: "rod", Name: "Solid2"}}

func applied(t *testing.T, entry studybook.Entry, control, text string) studybook.Entry {
	t.Helper()
	changed, err := panels.Apply(panels.Edit{StudyID: entry.Study.ID, Control: control, Text: text}, entry, twoBodies)
	if err != nil {
		t.Fatalf("%s = %q: %v", control, text, err)
	}
	return changed
}

func TestApplyChangesOneThing(t *testing.T) {
	entry := readyStudy().Entry
	for _, c := range []struct {
		control, text string
		holds         func(e studybook.Entry) bool
	}{
		{"name", " Warm water ", func(e studybook.Entry) bool { return e.Study.Name == "Warm water" }},
		{"body", "Solid2", func(e studybook.Entry) bool { return e.BodyKey == "rod" }},
		{"domain", "The body", func(e studybook.Entry) bool { return e.Study.Domain == study.DomainFluidBody }},
		{"domain", "Inside the part", func(e studybook.Entry) bool { return e.Study.Domain == study.DomainInternal }},
		{"fluid", "Air", func(e studybook.Entry) bool { return e.Fluid.Library == "Air" && e.Study.Fluid.DensityKgM3 < 2 }},
		{"temperature", "80", func(e studybook.Entry) bool { return e.Fluid.Celsius == 80 && e.Study.Fluid.DensityKgM3 < 980 }},
		{"density", "850.5", func(e studybook.Entry) bool { return e.Study.Fluid.DensityKgM3 == 850.5 && e.Fluid.Library == "" }},
		{"viscosity", "4.6", func(e studybook.Entry) bool { return math.Abs(e.Study.Fluid.KinematicViscosityM2S-4.6e-6) < 1e-18 }},
		{"cells", " 16", func(e studybook.Entry) bool { return e.Study.Mesh.CellsAcrossOpening == 16 }},
		{"layers", "0", func(e studybook.Entry) bool { return e.Study.Mesh.Layers == 0 }},
		{"iterations", "500", func(e studybook.Entry) bool { return e.Study.Stop.MaxIterations == 500 }},
		{"velocityRelaxation", "0.7", func(e studybook.Entry) bool { return e.Study.Stop.VelocityRelaxation == 0.7 }},
		{"velocityRelaxation", "  ", func(e studybook.Entry) bool { return e.Study.Stop.VelocityRelaxation == 0 }},
		{"value:inlet", "2.", func(e studybook.Entry) bool {
			return e.Study.Conditions[0].Value == study.Quantity{Value: 2, Unit: "l/min"}
		}},
		{"value:outlet", "-1.5e3", func(e studybook.Entry) bool { return e.Study.Conditions[1].Value.Value == -1500 }},
	} {
		if got := applied(t, entry, c.control, c.text); !c.holds(got) {
			t.Errorf("%s = %q: got %+v", c.control, c.text, got)
		}
	}
	if entry.Study.Conditions[0].Value.Value != 0.00942477796 {
		t.Error("the edit changed its argument")
	}
}

func TestUnitKeepsTheNumber(t *testing.T) {
	got := applied(t, readyStudy().Entry, "unit:inlet", "l/s").Study.Conditions[0].Value
	if want := (study.Quantity{Value: 0.00942477796, Unit: "l/s"}); got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestKindKeepsAValueOfTheSameSort(t *testing.T) {
	entry := applied(t, readyStudy().Entry, "value:outlet", "3")
	entry = applied(t, entry, "unit:outlet", "bar")
	entry = applied(t, entry, "kind:outlet", "Inlet, total pressure")
	if got := entry.Study.Conditions[1]; got.Value != (study.Quantity{Value: 3, Unit: "bar"}) || got.Kind != study.ConditionTotalPressureInlet {
		t.Errorf("got %+v, want 3 bar", got)
	}
	entry = applied(t, entry, "kind:inlet", "Inlet, speed")
	if got := entry.Study.Conditions[0]; got.Value != (study.Quantity{Value: 0, Unit: "m/s"}) || got.Kind != study.ConditionVelocityInlet {
		t.Errorf("got %+v, want a new value: a flow is no speed", got)
	}
}

func TestOwnFluidStartsFromThePresentOne(t *testing.T) {
	entry := readyStudy().Entry
	own := applied(t, entry, "fluid", "Own values")
	if own.Fluid.Library != "" || own.Study.Fluid.DensityKgM3 != entry.Study.Fluid.DensityKgM3 {
		t.Errorf("got the fluid %+v, want the numbers of %+v", own.Study.Fluid, entry.Study.Fluid)
	}
	if cold := applied(t, applied(t, applied(t, own, "fluid", "Air"), "temperature", "-30"), "fluid", "Water"); cold.Fluid.Celsius != 20 {
		t.Errorf("got water at %v °C, want 20: water has no properties at -30", cold.Fluid.Celsius)
	}
}

func TestRefusedTextNamesTheExpectedForm(t *testing.T) {
	entry := readyStudy().Entry
	for _, c := range [][3]string{
		{"value:inlet", "2,5", `"2,5": expected a number with a point, for example 2.5`},
		{"value:inlet", "", `"": expected a number with a point, for example 2.5`},
		{"value:inlet", "Inf", "expected a number with a point"},
		{"value:inlet", "0x10", "expected a number with a point"},
		{"value:inlet", "1e999", "expected a number with a point"},
		{"density", "1 000", "expected a number with a point"},
		{"viscosity", "x", "expected a number with a point"},
		{"temperature", "x", "expected a number with a point"},
		{"temperature", "120", `"120": expected 0 to 100 °C for Water, for example 20`},
		{"cells", "2.5", `"2.5": expected a number without a point, for example 12`},
		{"name", "  ", "expected a name of 1 to 80 letters"},
		{"name", strings.Repeat("ü", 81), "expected a name of 1 to 80 letters"},
		{"body", "Solid9", "expected a body of the part, for example Solid1"},
		{"domain", "x", "Inside the part"},
		{"fluid", "Lava", "expected a fluid of the list, for example Water"},
		{"unit:inlet", "bar", "expected one of l/min"},
		{"kind:inlet", "x", "expected one of Inlet, volume flow"},
		{"value:gone", "1", "expected a control of the inspector"},
		{"runtime", "x", "expected a control of the inspector"},
	} {
		got, err := panels.Apply(panels.Edit{Control: c[0], Text: c[1]}, entry, twoBodies)
		if err == nil || !strings.Contains(err.Error(), c[2]) {
			t.Errorf("%s = %q: got the error %v, want %s", c[0], c[1], err, c[2])
		}
		if got.Study.Digest() != entry.Study.Digest() {
			t.Errorf("%s = %q changed the study", c[0], c[1])
		}
	}
	entry.Fluid.Library = ""
	if _, err := panels.Apply(panels.Edit{Control: "temperature", Text: "20"}, entry, nil); err == nil {
		t.Error("got no error for the temperature of own values")
	}
}

func TestControlsThatTheUserTypes(t *testing.T) {
	for control, want := range map[string]bool{"name": true, "cells": true, "value:C1": true, "unit:C1": false, "kind:C1": false, "body": false, "fluid": false, "domain": false} {
		if got := panels.IsTyped(control); got != want {
			t.Errorf("%s: got %v, want %v", control, got, want)
		}
	}
	if value, isKind := panels.ValueOfKind("kind:C1"); value != "value:C1" || !isKind {
		t.Errorf("got %q and %v, want value:C1", value, isKind)
	}
	if value, isKind := panels.ValueOfKind("unit:C1"); value != "" || isKind {
		t.Errorf("got %q and %v for a unit, want nothing", value, isKind)
	}
}

func TestInsidePointInspectorAndEdit(t *testing.T) {
	s := readyStudy()
	auto := [3]float64{0.0025, 0, 0}
	s.InsidePointM = &auto
	expectPreviewControls(t, s)

	changed := mustApplyInside(t, panels.Edit{Control: panels.ControlInsideX, Text: "50", InsidePointM: &auto}, s.Entry, [3]float64{0.05, 0, 0})
	if s.Entry.Study.InsidePointM != nil {
		t.Error("Apply mutated original Entry.Study.InsidePointM")
	}
	changed2 := mustApplyInside(t, panels.Edit{Control: panels.ControlInsideY, Text: "1.5"}, changed, [3]float64{0.05, 0.0015, 0})
	if *changed.Study.InsidePointM != [3]float64{0.05, 0, 0} {
		t.Error("second Apply mutated previous InsidePointM pointer")
	}
	s.Entry = changed2
	if controlOf(t, panels.Inspector(viewOf(s)).Controls, "resetInsidePoint").CommandID != panels.CommandResetInsidePoint {
		t.Error("expected Reset inside point button when InsidePointM is custom")
	}
	if _, err := panels.Apply(panels.Edit{Control: panels.ControlInsideZ, Text: "bad"}, changed2, twoBodies); err == nil {
		t.Error("expected error for invalid Inside Z text")
	}
}

func expectPreviewControls(t *testing.T, s panels.StudyView) {
	t.Helper()
	v := viewOf(s)
	v.Preview = true
	controls := panels.Inspector(v).Controls
	if controlOf(t, controls, "hidePreview").CommandID != panels.CommandHidePreview {
		t.Error("expected Hide preview button when Preview is true")
	}
	if got := controlOf(t, controls, panels.ControlInsideX).Value; got != "2.5" {
		t.Errorf("got Inside X=%q, want 2.5", got)
	}
	if findControl(controls, "resetInsidePoint") != nil {
		t.Error("expected no Reset button before custom InsidePointM is set")
	}
}

func mustApplyInside(t *testing.T, e panels.Edit, entry studybook.Entry, want [3]float64) studybook.Entry {
	t.Helper()
	changed, err := panels.Apply(e, entry, twoBodies)
	if err != nil || changed.Study.InsidePointM == nil || *changed.Study.InsidePointM != want {
		t.Fatalf("%s=%q: got InsidePointM=%v err=%v, want %v", e.Control, e.Text, changed.Study.InsidePointM, err, want)
	}
	return changed
}
