// SPDX-License-Identifier: GPL-3.0-or-later

package panels_test

import (
	"strings"
	"testing"

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
)

// oddID is an ID that a study of a different program can have.
const oddID = `a "L0002" (b): \ c`

// workbenchStudy has the IDs that the workbench gives. The ID of a condition has the ID of its
// opening in it.
func workbenchStudy() study.Study {
	s := readyStudy().Entry.Study
	s.Conditions = []study.Condition{
		{ID: "C-L0001", Kind: study.ConditionTotalPressureInlet, Patch: "L0001", Value: study.Quantity{Value: 20, Unit: "Pa"}},
		{ID: "C-L0002", Kind: study.ConditionPressureOutlet, Patch: "L0002", Value: study.Quantity{Unit: "Pa"}},
		{ID: "lid", Kind: study.ConditionMovingWall, Patch: "F0001", Value: study.Quantity{Value: 1, Unit: "m/s"}},
		{ID: oddID, Kind: study.ConditionPressureOutlet, Patch: "L0002"},
	}
	return s
}

// Each form that a reason, a warning, or a refusal of the engine has. The comment of pull request
// 1 had the first one: the user saw 'condition "C-Inlet 1"'.
func TestEngineTextHasOnlyTheNamesOfTheUser(t *testing.T) {
	const laminar = " gives Reynolds number 2500: expected 2000 or less for laminar flow"
	for text, want := range map[string]string{
		`regime.turbulent: opening L0001: condition "C-L0001"` + laminar: "Inlet 1" + laminar,
		`condition "C-L0001"` + laminar:                                  "Inlet 1" + laminar,
		`condition "a \"L0002\" (b): \\ c"` + laminar:                    "Outlet 1" + laminar,
		`condition "C-L0009"` + laminar:                                  "an earlier condition" + laminar,
		`opening L0009: condition "C-L0009"` + laminar:                   "an earlier opening" + laminar,
		`regime.noGeometry: opening L0001: condition "C-L0001" on patch L0001 has diameter 0 m and area 0 m2: expected both above 0`:                                                     "Inlet 1 has diameter 0 m and area 0 m2: expected both above 0",
		`condition "lid" moves F0001 (CAD face "bore") in the direction [0 0 1]`:                                                                                                         "the condition of face 1 moves face 1 in the direction [0 0 1]",
		`the mesh has no faces on L0001 (condition "C-L0001"), L0002 (condition "a \"L0002\" (b): \\ c"), expected faces`:                                                                "the mesh has no faces on Inlet 1, Outlet 1, expected faces",
		`flow.reversed: opening L0002 (condition "C-L0002" of kind pressureOutlet) has a flow of 1 m3/s that enters`:                                                                     "opening Outlet 1 has a flow of 1 m3/s that enters",
		`1 m3/s goes through a part of the opening L0001 (condition "C-L0001") against its net flow`:                                                                                     "1 m3/s goes through a part of the opening Inlet 1 against its net flow",
		`1 m3/s goes through a part of the opening L0009 (condition "C-L0009") against its net flow`:                                                                                     "1 m3/s goes through a part of an earlier opening against its net flow",
		`patch area: L0002 (loop 1 of the CAD face "end \"1\"") has 1 m2 in the mesh`:                                                                                                    "patch area: Outlet 1 has 1 m2 in the mesh",
		"layers: the wall F0012 got 1 of 3 layers":                                                                                                                                       "layers: the wall face 12 got 1 of 3 layers",
		"opening.frontInPart: the space in front of L0002 is in the part":                                                                                                                "the space in front of Outlet 1 is in the part",
		"the pressure on L0001 changes; the flow on L0002 changes":                                                                                                                       "the pressure on Inlet 1 changes; the flow on Outlet 1 changes",
		"blockMesh ends with FATAL ERROR in system/blockMeshDict":                                                                                                                        "blockMesh ends with FATAL ERROR in system/blockMeshDict",
		`the study has 2 findings, expected none: condition.notTangent (lid): condition "lid" moves F0001; opening.loopChanged (L0001): opening L0001 is loop 1 of the CAD face "end-0"`: "the study has 2 findings, expected none: the condition of face 1 moves face 1; opening Inlet 1 is loop 1 of face 3",
		"no inside point found: opening L0001: the patch F0001 is between the lid and the point":                                                                                         "no inside point found: opening Inlet 1: face 1 is between the lid and the point",
	} {
		if got := panels.EngineText(text, workbenchStudy()); got != want {
			t.Errorf("%s\ngot  %s\nwant %s", text, got, want)
		}
	}
}

// The messages come from the checks themselves, so a new form of a message cannot pass.
func TestEngineTextKnowsEachFindingOfAStudy(t *testing.T) {
	faulty := workbenchStudy()
	faulty.Fluid = study.Fluid{Name: "x", DensityKgM3: 1, KinematicViscosityM2S: 1e-9}
	for i, c := range []study.Condition{
		{Kind: study.ConditionVelocityInlet, Patch: "L0001", Value: study.Quantity{Value: 1, Unit: "m/s"}},
		{Kind: study.ConditionFlowRateInlet, Patch: "L0001", Value: study.Quantity{Value: -1, Unit: "l/min"}},
		{Kind: study.ConditionMovingWall, Patch: "L0002", Value: study.Quantity{Value: 1, Unit: "bar"}},
		{Kind: "x", Patch: "L0009"},
	} {
		c.ID = "C-" + string(c.Patch) + strings.Repeat("x", i)
		faulty.Conditions = append(faulty.Conditions, c)
	}
	faulty.Openings = append(faulty.Openings, study.Opening{Patch: "L0007", FaceKey: "e"})
	found := append(study.Check(faulty), study.CheckRegime(faulty, map[study.PatchID]float64{"L0001": 1}, nil)...)
	if len(found) < 8 {
		t.Fatalf("got %d findings, want one of each sort", len(found))
	}
	for _, f := range found {
		if text := panels.EngineText(f.Message, faulty); strings.Contains(text, "L00") || strings.Contains(text, "C-") {
			t.Errorf("got %q for %q, want no ID", text, f.Message)
		}
	}
}

// The panel for a new opening shows the fault of a place, and its face has no name yet.
func TestEngineSentenceOfAPlace(t *testing.T) {
	text := `face "9f0c": the opening at loop 1 is blocked: the face "9f0d" lies on its lid, expected a free opening`
	want := "The face: the opening at loop 1 is blocked: the face lies on its lid, expected a free opening."
	if got := panels.EngineSentence(text, workbenchStudy()); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := panels.EngineSentence("", workbenchStudy()); got != "" {
		t.Errorf("got %q for no text, want none", got)
	}
}

func TestReasonOfAPressureInletAboveTheLimit(t *testing.T) {
	s := failedPipe()
	s.Entry.Study = workbenchStudy()
	s.Entry.Run.Reason = `regime.turbulent: opening L0001: condition "C-L0001" gives Reynolds number 2500: expected 2000 or less for laminar flow`
	want := "Inlet 1 gives Reynolds number 2500: expected 2000 or less for laminar flow."
	if text := controlOf(t, results(t, s), "outcome").Text; text != want {
		t.Errorf("got the reason %q, want %q", text, want)
	}
}
