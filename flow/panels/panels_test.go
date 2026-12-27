// SPDX-License-Identifier: GPL-3.0-or-later

package panels_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/hosttest"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

// updateGolden writes the golden files again: go test ./flow/panels -update
var updateGolden = flag.Bool("update", false, "write the golden files in testdata")

func emptyView() panels.View {
	return panels.View{Document: "Pipe", Row: panels.RootRow, Bodies: []panels.BodyChoice{{Key: "pipe", Name: "Solid1"}}, Searching: true}
}

func viewOf(s panels.StudyView) panels.View {
	v := emptyView()
	v.Searching, v.Runtimes, v.Runtime = false, []string{"docker 2606 opencfd/openfoam-run:2606"}, "docker 2606 opencfd/openfoam-run:2606"
	v.Studies, v.Selected, v.Row = []panels.StudyView{s}, s.Entry.Study.ID, panels.StudyRow(s.Entry.Study.ID)
	return v
}

func newStudy() panels.StudyView {
	s := study.New("SNEW", "Study 1")
	return panels.StudyView{Entry: studybook.Entry{Study: s, BodyKey: "pipe"}, Findings: study.Check(s), Freshness: studybook.NoRun}
}

// readyStudy is water in a bore of 10 mm with a mean speed of 2 mm/s.
func readyStudy() panels.StudyView {
	s := flowtest.PipeStudy(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64))
	return panels.StudyView{
		Entry:     studybook.Entry{Study: s, BodyKey: "pipe", Fluid: studybook.FluidChoice{Library: "Water", Celsius: 20}},
		Freshness: studybook.NoRun, EstimatedCells: 132456,
		Openings: []panels.OpeningView{
			{Patch: "L0001", Condition: s.Conditions[0], DiameterM: 0.009987, SpeedMS: 0.0020032, Reynolds: 20.003, Known: true},
			{Patch: "L0002", Condition: s.Conditions[1], DiameterM: 0.009987},
		},
	}
}

func withRun(outcome pipeline.Outcome, freshness studybook.Freshness) panels.StudyView {
	s := readyStudy()
	s.Entry.Run, s.Freshness = &studybook.RunSummary{Outcome: outcome}, freshness
	return s
}

func views() map[string]panels.View {
	readOnly := viewOf(withRun(pipeline.Complete, studybook.Fresh))
	readOnly.ReadOnly = "A newer Flow wrote these studies."
	running, waiting, found := viewOf(readyStudy()), viewOf(readyStudy()), readyStudy()
	running.Run = panels.RunView{StudyID: "S1", Stage: pipeline.StageSolve}
	waiting.Run = panels.RunView{Waiting: []string{"S1"}}
	blocked := viewOf(readyStudy())
	blocked.Run = panels.RunView{Waiting: []string{"S1"}, ClosedRun: true}
	comes, shown := viewOf(solvedPipe(pipeline.Complete)), viewOf(solvedPipe(pipeline.Stopped))
	comes.Pressure, shown.Pressure = panels.PressureComes, panels.PressureShown
	found.Found = &studybook.RunSummary{Outcome: pipeline.Complete}
	return map[string]panels.View{
		"running": running, "waiting": waiting, "blocked": blocked, "found": viewOf(found), "comes": comes, "shown": shown,
		"inner": viewOf(innerStudy()), "complete": viewOf(solvedPipe(pipeline.Complete)), "failed": viewOf(failedPipe()),
		"empty": emptyView(), "nopart": {Row: panels.RootRow}, "new": viewOf(newStudy()), "ready": viewOf(readyStudy()),
		"stale": viewOf(withRun(pipeline.Complete, studybook.Stale)), "readonly": readOnly,
		"checking": viewOf(withRun(pipeline.Complete, studybook.Checking)), "unchecked": viewOf(withRun(pipeline.Complete, studybook.Unknown)),
	}
}

func TestSurfacesAreTheGoldenOnes(t *testing.T) {
	for name, v := range views() {
		compareGolden(t, name+".tree.json", indented(t, panels.Tree(v)))
		compareGolden(t, name+".inspector.json", indented(t, panels.Inspector(v)))
	}
}

func indented[S wire.BrowserPaneSpec | wire.DockableWindowSpec | wire.TaskPanelSpec](t *testing.T, surface S) []byte {
	t.Helper()
	var raw bytes.Buffer
	encoder := json.NewEncoder(&raw)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", " ")
	if err := encoder.Encode(surface); err != nil {
		t.Fatal(err)
	}
	return raw.Bytes()
}

func compareGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *updateGolden {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s is different from the surface; read the change, then run the test with -update", path)
	}
}

func TestHostAcceptsTheSurfaces(t *testing.T) {
	for name, v := range views() {
		host := client.New(hosttest.NewDesk())
		if _, err := host.Browser().SetPane(panels.Tree(v)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := host.DockableWindows().Set(panels.Inspector(v)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func rowOf(t *testing.T, nodes []wire.BrowserNodeSpec, id string) wire.BrowserNodeSpec {
	t.Helper()
	if found := findRow(nodes, id); found != nil {
		return *found
	}
	t.Fatalf("got no row %q in %+v", id, nodes)
	return wire.BrowserNodeSpec{}
}

func findRow(nodes []wire.BrowserNodeSpec, id string) *wire.BrowserNodeSpec {
	for i := range nodes {
		if nodes[i].ID == id {
			return &nodes[i]
		}
		if found := findRow(nodes[i].Children, id); found != nil {
			return found
		}
	}
	return nil
}

// The font of the host has only some signs outside ASCII. It draws a question mark for each other
// one, for example for a small 2 or 3.
func TestTextsHaveOnlySignsOfTheHostFont(t *testing.T) {
	for name, v := range views() {
		raw, err := json.Marshal(struct {
			Pane   wire.BrowserPaneSpec
			Window wire.DockableWindowSpec
		}{panels.Tree(v), panels.Inspector(v)})
		if err != nil {
			t.Fatal(err)
		}
		if i := strings.IndexFunc(string(raw), func(r rune) bool { return r > '~' && !strings.ContainsRune("°±×–—…→←", r) }); i >= 0 {
			t.Errorf("%s: got the text %.40s, want only signs that the host can draw", name, raw[i:])
		}
	}
}

func TestStateOfAStudyIsATextAndAColor(t *testing.T) {
	running := viewOf(readyStudy())
	running.Run = panels.RunView{StudyID: "S1", Stage: "Solving"}
	draft := readyStudy()
	draft.Drafts = map[string]string{"value:inlet": "2,5"}
	for badge, c := range map[string]struct {
		view   panels.View
		status types.BrowserNodeStatus
	}{
		"Ready":         {viewOf(readyStudy()), types.BrowserStatusValid},
		"3 missing":     {viewOf(newStudy()), types.BrowserStatusWarning},
		"1 missing":     {viewOf(draft), types.BrowserStatusWarning},
		"Solving":       {running, types.BrowserStatusActive},
		"Stale":         {viewOf(withRun(pipeline.Complete, studybook.Stale)), types.BrowserStatusStale},
		"Checking":      {viewOf(withRun(pipeline.Complete, studybook.Checking)), types.BrowserStatusActive},
		"Not checked":   {viewOf(withRun(pipeline.Complete, studybook.Unknown)), types.BrowserStatusWarning},
		"Complete":      {viewOf(withRun(pipeline.Complete, studybook.Fresh)), types.BrowserStatusValid},
		"Not converged": {viewOf(withRun(pipeline.NotConverged, studybook.Fresh)), types.BrowserStatusWarning},
		"Diverged":      {viewOf(withRun(pipeline.Diverged, studybook.Fresh)), types.BrowserStatusError},
		"Stopped":       {viewOf(withRun(pipeline.Stopped, studybook.Fresh)), types.BrowserStatusWarning},
		"Failed":        {viewOf(withRun(pipeline.Failed, studybook.Fresh)), types.BrowserStatusError},
	} {
		row := rowOf(t, panels.Tree(c.view).Nodes, panels.StudyRow(c.view.Selected))
		if row.BadgeText != badge || row.Status != c.status {
			t.Errorf("got the badge %q with the status %q, want %q with %q", row.BadgeText, row.Status, badge, c.status)
		}
	}
}

// Each finding belongs to the row where the user repairs it.
func TestFindingsAreCountedAtTheirRow(t *testing.T) {
	s := readyStudy()
	s.Findings = []study.Finding{
		{Code: study.CodeFluidMissing, Target: "fluid"}, {Code: study.CodeMeshRange, Target: "mesh.layers"},
		{Code: study.CodeStopRange, Target: "stop.maxIterations"}, {Code: study.CodeConditionNotAbove0, Target: "inlet"},
		{Code: panels.CodeFaceLost, Target: "L0002"}, {Code: study.CodeFaceBothRoles, Target: "F0001"},
		{Code: study.CodeOpeningTooFew, Target: "openings"}, {Code: study.CodeConditionPatch, Target: "gone"},
		{Code: study.CodeDomainUnknown, Target: "domain"},
	}
	s.Drafts = map[string]string{"cells": "x", "unit:outlet": "x", "name": ""}
	nodes := panels.Tree(viewOf(s)).Nodes
	for row, want := range map[string]string{
		"study/S1": "12 missing", "study/S1/fluid": "1 missing", "study/S1/openings": "5 missing",
		panels.OpeningRow("S1", "L0001"): "1 missing", panels.OpeningRow("S1", "L0002"): "2 missing",
		"study/S1/walls": "1 missing", "study/S1/mesh": "2 missing", "study/S1/solve": "1 missing", "study/S1/results": "No run",
	} {
		if got := rowOf(t, nodes, row).BadgeText; got != want {
			t.Errorf("%s: got %q, want %q", row, got, want)
		}
	}
}

func TestOpeningsHaveNamesForTheUser(t *testing.T) {
	s := readyStudy()
	s.Openings = append(s.Openings,
		panels.OpeningView{Patch: "L0003", Condition: study.Condition{ID: "C3", Kind: study.ConditionMassFlowInlet}},
		panels.OpeningView{Patch: "L0004", Condition: study.Condition{ID: "C4", Kind: study.ConditionFlowRateOutlet}},
		panels.OpeningView{Patch: "L0005", Condition: study.Condition{ID: "C5", Kind: study.ConditionMassFlowOutlet}},
		panels.OpeningView{Patch: "L0006"})
	nodes := panels.Tree(viewOf(s)).Nodes
	for patch, want := range map[study.PatchID]string{
		"L0001": "Inlet 1", "L0002": "Outlet 1", "L0003": "Inlet 2",
		"L0004": "Outlet 2", "L0005": "Outlet 3", "L0006": "Opening 1",
	} {
		if got := rowOf(t, nodes, panels.OpeningRow("S1", patch)).Label; got != want {
			t.Errorf("%s: got the name %q, want %q", patch, got, want)
		}
	}
}

func TestParseRow(t *testing.T) {
	for row, want := range map[string][2]string{
		panels.RootRow: {}, "study/S1": {"S1", ""}, "study/S1/fluid": {"S1", ""}, panels.OpeningRow("S1", "L0002"): {"S1", "L0002"},
	} {
		if id, patch := panels.ParseRow(row); id != want[0] || string(patch) != want[1] {
			t.Errorf("%s: got %q and %q, want %q", row, id, patch, want)
		}
	}
}

func controlOf(t *testing.T, controls []wire.PanelControlSpec, id string) wire.PanelControlSpec {
	t.Helper()
	if found := findControl(controls, id); found != nil {
		return *found
	}
	t.Fatalf("got no control %q", id)
	return wire.PanelControlSpec{}
}

func findControl(controls []wire.PanelControlSpec, id string) *wire.PanelControlSpec {
	for i := range controls {
		if controls[i].ID == id {
			return &controls[i]
		}
		if found := findControl(controls[i].Children, id); found != nil {
			return found
		}
	}
	return nil
}

// All codes of the engine that a study can have before a run. A new one needs a text.
func TestEachFindingHasATextForTheUser(t *testing.T) {
	s := readyStudy()
	codes := []string{
		study.CodeFluidMissing, study.CodeOpeningTooFew, study.CodeOpeningNoInlet, study.CodeOpeningNoOutlet, study.CodeConditionMissing, study.CodeConditionDuplicate, study.CodeConditionPatch,
		study.CodeConditionUnit, study.CodeConditionNotAbove0, study.CodePressureNoReference, study.CodeFlowImbalance, study.CodeConditionPatchKind, study.CodeConditionDirection,
		study.CodeDomainUnknown, study.CodeInsidePoint, study.CodeFaceBothRoles, study.CodeRegimeTurbulent, study.CodeRegimeNoGeometry, domain.CodeLoopChanged, domain.CodeFrontInPart,
		panels.CodeFaceLost, panels.CodeBodyLost, panels.CodeMeshTooLarge,
	}
	for _, code := range codes {
		s.Findings = append(s.Findings, study.Finding{Code: code, Target: "inlet", Message: "condition \"inlet\" on L0001"})
	}
	text := controlOf(t, panels.Inspector(viewOf(s)).Controls, "state").Text
	lines := strings.Split(text, "\n")
	if len(lines) != len(codes) || strings.Contains(text, "L0001") || strings.Contains(text, "is not correct") {
		t.Errorf("got %d lines for %d codes: %s", len(lines), len(codes), text)
	}
	if !strings.HasPrefix(lines[0], "Inlet 1: ") {
		t.Errorf("got the line %q, want the name of the opening before it", lines[0])
	}
}

func TestEachRangeHasATextForTheUser(t *testing.T) {
	s := readyStudy()
	s.Entry.Study.Mesh, s.Entry.Study.Stop = study.MeshRequest{Layers: -1, SurfaceLevel: -1}, study.StopRules{VelocityRelaxation: 2}
	s.Findings = study.Check(s.Entry.Study)
	text := controlOf(t, panels.Inspector(viewOf(s)).Controls, "state").Text
	if len(s.Findings) != 10 || len(strings.Split(text, "\n")) != 10 || strings.Contains(text, "is not correct") {
		t.Errorf("got %d findings and the text %s, want 10 different lines", len(s.Findings), text)
	}
}

// The text of the user stays, because a text in a different form overwrites the field.
func TestFieldKeepsTheTextOfTheUser(t *testing.T) {
	s := readyStudy()
	s.Typed = map[string]string{"cells": "012", "value:inlet": "0.50"}
	s.Drafts = map[string]string{"iterations": "2,5"}
	controls := panels.Inspector(viewOf(s)).Controls
	for id, want := range map[string]string{"cells": "012", "value:inlet": "0.50", "iterations": "2,5", "layers": "3"} {
		if got := controlOf(t, controls, id).Value; got != want {
			t.Errorf("%s: got %q, want %q", id, got, want)
		}
	}
	if got := controlOf(t, controls, "iterations").ValidationText; got != `"2,5": expected a number without a point, for example 2000` {
		t.Errorf("got the error %q", got)
	}
	if got := controlOf(t, controls, "cells").ValidationText; got != "" {
		t.Errorf("got the error %q for a valid text", got)
	}
}

func TestMeasuresNeedTheGeometry(t *testing.T) {
	s := readyStudy()
	controls := panels.Inspector(viewOf(s)).Controls
	for id, want := range map[string]string{
		"diameter.L0001": "9.99 mm", "speed.L0001": "2 mm/s", "reynolds.L0001": "20", "diameter.L0002": "9.99 mm", "estimate": "at most 132 456",
	} {
		if got := controlOf(t, controls, id).Text; got != want {
			t.Errorf("%s: got %q, want %q", id, got, want)
		}
	}
	s.EstimatedCells = 0
	s.Openings[0].Known, s.Openings[0].DiameterM = false, 0
	controls = panels.Inspector(viewOf(s)).Controls
	for _, id := range []string{"diameter.L0001", "speed.L0001", "reynolds.L0001", "estimate"} {
		if got := controlOf(t, controls, id).Text; got != "not known" {
			t.Errorf("%s: got %q, want not known", id, got)
		}
	}
}

// The flow through an outlet is a result, so before a run the inspector has only its size.
func TestOutletWithoutASpeedHasOnlyItsDiameter(t *testing.T) {
	controls := panels.Inspector(viewOf(readyStudy())).Controls
	for _, id := range []string{"speed.L0002", "label.speed.L0002", "reynolds.L0002", "label.reynolds.L0002"} {
		if findControl(controls, id) != nil {
			t.Errorf("got the control %s of an outlet, want none", id)
		}
	}
	s := readyStudy()
	s.Openings[1].Known, s.Openings[1].SpeedMS, s.Openings[1].Reynolds = true, 0.002, 20
	if got := controlOf(t, panels.Inspector(viewOf(s)).Controls, "speed.L0002").Text; got != "2 mm/s" {
		t.Errorf("got the speed %q of an outlet with a known speed, want 2 mm/s", got)
	}
}

func TestLargeCountsHaveNoExponent(t *testing.T) {
	s := readyStudy()
	s.Entry.Study.Mesh.CellsAcrossOpening, s.Entry.Study.Mesh.Layers, s.Entry.Study.Stop.MaxIterations = 1_000_000, 2_000_000, 30_000_000
	controls := panels.Inspector(viewOf(s)).Controls
	for id, want := range map[string]string{"cells": "1000000", "layers": "2000000", "iterations": "30000000"} {
		if got := controlOf(t, controls, id).Value; got != want {
			t.Errorf("%s: got %q, want %q", id, got, want)
		}
	}
}

// The user compares the number with the list, so two findings with one text are one.
func TestCountAgreesWithTheList(t *testing.T) {
	s := readyStudy()
	s.Findings = []study.Finding{
		{Code: study.CodeConditionPatch, Target: "gone"}, {Code: study.CodeConditionPatch, Target: "gone too"},
		{Code: study.CodeFluidMissing, Target: "fluid.density"}, {Code: study.CodeFluidMissing, Target: "fluid.viscosity"},
	}
	s.Drafts = map[string]string{"value:inlet": "x", "cells": "x", "iterations": "x"}
	want := []string{
		"The opening of a condition is not in the study.", "Select a fluid, or give a density and a viscosity above 0.",
		"Cells across the opening: Correct the marked entry.", "Iterations: Correct the marked entry.", "Inlet 1: Correct the marked entry.",
	}
	if got := panels.Missing(s); !slices.Equal(got, want) {
		t.Errorf("got the texts %q, want %q", got, want)
	}
	if state := controlOf(t, panels.Inspector(viewOf(s)).Controls, "state"); state.Title != "5 missing" {
		t.Errorf("got the title %q, want 5 missing", state.Title)
	}
	nodes := panels.Tree(viewOf(s)).Nodes
	for row, badge := range map[string]string{
		"study/S1": "5 missing", "study/S1/openings": "2 missing", "study/S1/fluid": "1 missing", "study/S1/mesh": "1 missing", "study/S1/solve": "1 missing",
	} {
		if got := rowOf(t, nodes, row).BadgeText; got != badge {
			t.Errorf("%s: got %q, want %q", row, got, badge)
		}
	}
}

func TestBodiesWithOneNameAreDifferentChoices(t *testing.T) {
	v := viewOf(readyStudy())
	v.Bodies = []panels.BodyChoice{{Key: "a", Name: "Solid1"}, {Key: "pipe", Name: "Solid1"}}
	body := controlOf(t, panels.Inspector(v).Controls, "body")
	if !slices.Equal(body.Options, []string{"Solid1", "Solid1 (2)"}) || body.Value != "Solid1 (2)" {
		t.Errorf("got the options %q and the value %q", body.Options, body.Value)
	}
	v.Bodies = nil
	if body := controlOf(t, panels.Inspector(v).Controls, "body"); body.Value != "" || body.Placeholder == "" {
		t.Errorf("got %+v for a lost body, want the placeholder", body)
	}
}

func TestProgramThatIsNotThere(t *testing.T) {
	v := viewOf(newStudy())
	v.Runtimes, v.Runtime = nil, ""
	if row := rowOf(t, panels.Tree(v).Nodes, "runtime"); row.BadgeText != "Not found" || row.Status != types.BrowserStatusWarning {
		t.Errorf("got the row %+v", row)
	}
	if text := controlOf(t, panels.Inspector(v).Controls, "noRuntime").Text; !strings.Contains(text, "No OpenFOAM") {
		t.Errorf("got the text %q", text)
	}
	v.Problem = "OpenFOAM version 2512 is not supported."
	if row := rowOf(t, panels.Tree(v).Nodes, "runtime"); row.BadgeText != "Not supported" || row.Tooltip != v.Problem {
		t.Errorf("got the row %+v, want the problem", row)
	}
	if text := controlOf(t, panels.Inspector(v).Controls, "noRuntime").Text; text != v.Problem {
		t.Errorf("got the text %q, want the problem", text)
	}
	v.Searching = true
	if text := controlOf(t, panels.Inspector(v).Controls, "noRuntime").Text; !strings.Contains(text, "looks for") {
		t.Errorf("got the text %q during the search", text)
	}
}
