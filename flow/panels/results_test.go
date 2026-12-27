// SPDX-License-Identifier: GPL-3.0-or-later

package panels_test

import (
	"slices"
	"strings"
	"testing"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

// solvedPipe has the numbers of a real run of the pipe.
func solvedPipe(outcome pipeline.Outcome) panels.StudyView {
	s := withRun(outcome, studybook.Fresh)
	value := func(name, unit string, number float64) pipeline.ReportedValue {
		return pipeline.ReportedValue{Name: name, Unit: unit, Value: number, Outcome: outcome}
	}
	s.Entry.Run.Values = []pipeline.ReportedValue{
		value("meanPressure.L0001", "Pa", 0.069049), value("volumeFlow.L0001", "m3/s", -1.570796e-07),
		value("meanPressure.L0002", "Pa", 0), value("volumeFlow.L0002", "m3/s", 1.570796e-07),
		value("pressureDrop", "Pa", 0.069049), value("massBalance", "%", 1.2e-6), value("referencePressure", "Pa", 0),
	}
	return s
}

func failedPipe() panels.StudyView {
	s := withRun(pipeline.Failed, studybook.Fresh)
	s.Entry.Run.Reason = "regime.turbulent: opening L0001: the Reynolds number is 2500, expected 2000 or less"
	s.Entry.Run.Source = &study.Source{Kind: study.SourceCondition, ID: "inlet"}
	s.Entry.Run.Warnings = []string{
		"layers: the wall F0001 got 1 of 3 layers and 30 % of their thickness, expected 80 % or more of both",
		`patch area: L0002 (CAD face "end-1") has 1 m2 in the mesh and 2 m2 in the CAD model`,
	}
	return s
}

func results(t *testing.T, s panels.StudyView) []wire.PanelControlSpec {
	t.Helper()
	controls := panels.Results(s.Entry, s.Freshness)
	if len(controls) == 0 {
		t.Fatal("got no control for a study with a run")
	}
	return controls
}

func TestTableHasThePressureDropFirst(t *testing.T) {
	table := controlOf(t, results(t, solvedPipe(pipeline.Complete)), "values")
	var rows []string
	for _, row := range table.TableRows {
		rows = append(rows, strings.Join(row.Cells, " | "))
	}
	want := []string{
		"Pressure drop | 0.069 Pa | Complete", "At Inlet 1 | 0.069 Pa | Complete", "In, Inlet 1 | 0.00942 l/min | Complete",
		"At Outlet 1 | 0 Pa | Complete", "Out, Outlet 1 | 0.00942 l/min | Complete", "Flow error | < 0.0001 % | Complete",
	}
	if !slices.Equal(rows, want) {
		t.Errorf("got  %q\nwant %q", rows, want)
	}
}

// With 3 digits, an outlet at 101325 Pa had 101000 Pa in the table.
func TestTableKeepsTheDigitsBeforeThePoint(t *testing.T) {
	s := solvedPipe(pipeline.Complete)
	s.Entry.Run.Values = []pipeline.ReportedValue{
		{Name: "meanPressure.L0001", Unit: "Pa", Value: 101325.989}, {Name: "meanPressure.L0002", Unit: "Pa", Value: -101325},
		{Name: "pressureDrop", Unit: "Pa", Value: 999.6}, {Name: "volumeFlow.L0001", Unit: "m3/s", Value: 1234.4 / 60_000},
	}
	var got []string
	for _, row := range controlOf(t, results(t, s), "values").TableRows {
		got = append(got, row.Cells[1])
	}
	if want := []string{"1000 Pa", "101326 Pa", "-101325 Pa", "1234 l/min"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// F05.1: the user selects the unit of a pressure. The numbers are as exact as in Pa, so the
// pressure that the user typed at the outlet comes back with all its digits. A small number has
// the form of the legend, because zeros would fill the narrow column.
func TestTableHasTheUnitOfTheStudy(t *testing.T) {
	for unit, want := range map[string][]string{
		"Pa":  {"0.069 Pa", "101326 Pa", "-101325 Pa", "0 Pa", "1.23e-5 Pa", "1000 Pa"},
		"kPa": {"6.9e-5 kPa", "101.326 kPa", "-101.325 kPa", "0 kPa", "1.23e-8 kPa", "1 kPa"},
		"bar": {"6.9e-7 bar", "1.01326 bar", "-1.01325 bar", "0 bar", "1.23e-10 bar", "0.01 bar"},
		"psi": {"1e-5 psi", "14.6961 psi", "-14.6959 psi", "0 psi", "1.78e-9 psi", "0.145 psi"},
		"ell": {"0.069 Pa", "101326 Pa", "-101325 Pa", "0 Pa", "1.23e-5 Pa", "1000 Pa"}, // of a damaged document
	} {
		if got := pressuresIn(t, unit, ""); !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", unit, got, want)
		}
	}
}

func pressuresIn(t *testing.T, ofRun, ofStudy string) []string {
	t.Helper()
	s := solvedPipe(pipeline.Complete)
	s.Entry.Run.PressureUnit = ofRun
	s.Entry.Study.Conditions[1].Value.Unit = ofStudy
	s.Entry.Run.Values = nil
	for _, pa := range []float64{0.069049, 101325.989, -101325, 0, 1.23e-5, 999.6} {
		s.Entry.Run.Values = append(s.Entry.Run.Values, pipeline.ReportedValue{Name: "meanPressure.L0001", Unit: "Pa", Value: pa})
	}
	var got []string
	for _, row := range controlOf(t, results(t, s), "values").TableRows {
		got = append(got, row.Cells[1])
	}
	return got
}

// The legend stays in the unit of its run, and the table is beside it. A run from before this
// rule has no unit.
func TestStaleTableKeepsTheUnitOfItsRun(t *testing.T) {
	if got := pressuresIn(t, "bar", "psi")[1]; got != "1.01326 bar" {
		t.Errorf("got %q, want the unit of the run", got)
	}
	if got := pressuresIn(t, "", "psi")[1]; got != "14.6961 psi" {
		t.Errorf("got %q, want the unit of the study for a run without one", got)
	}
}

// A number without its outcome could look like a good result.
func TestEachNumberHasItsOutcome(t *testing.T) {
	for _, row := range controlOf(t, results(t, solvedPipe(pipeline.NotConverged)), "values").TableRows {
		if row.Cells[2] != "Not converged" {
			t.Errorf("got the row %q, want its outcome", row.Cells)
		}
	}
}

// The part or the study of a stale number is a different one, so the word is in each row. It is
// the first word, because the host cuts a long text. A number of a part that nobody knows yet is
// not better.
func TestEachDoubtfulNumberSaysSo(t *testing.T) {
	for want, c := range map[string]struct {
		outcome   pipeline.Outcome
		freshness studybook.Freshness
	}{
		"Stale":                {pipeline.Complete, studybook.Stale},
		"Stopped, Stale":       {pipeline.Stopped, studybook.Stale},
		"Not converged, Stale": {pipeline.NotConverged, studybook.Stale},
		"Checking":             {pipeline.Complete, studybook.Checking},
		"Stopped, Checking":    {pipeline.Stopped, studybook.Checking},
		"Not checked":          {pipeline.Complete, studybook.Unknown},
		"Stopped, Not checked": {pipeline.Stopped, studybook.Unknown},
	} {
		s := solvedPipe(c.outcome)
		s.Freshness = c.freshness
		for _, row := range controlOf(t, results(t, s), "values").TableRows {
			if row.Cells[2] != want {
				t.Errorf("%s: got the row %q, want the state %q", c.outcome, row.Cells, want)
			}
		}
	}
}

func TestOnlyCompleteIsASuccess(t *testing.T) {
	want := map[pipeline.Outcome]types.CalloutSeverity{
		pipeline.Complete: types.CalloutSuccess, pipeline.NotConverged: types.CalloutWarning, pipeline.Stopped: types.CalloutWarning,
		pipeline.Diverged: types.CalloutError, pipeline.Failed: types.CalloutError, "Unknown": types.CalloutError,
	}
	for outcome, severity := range want {
		if got := controlOf(t, results(t, withRun(outcome, studybook.Fresh)), "outcome"); got.CalloutSeverity != severity || got.Title == "" {
			t.Errorf("%s: got the callout %+v, want the severity %v", outcome, got, severity)
		}
	}
	old := controlOf(t, results(t, withRun(pipeline.Complete, studybook.Stale)), "outcome")
	if old.CalloutSeverity != types.CalloutWarning || !strings.Contains(old.Title, "Stale") || !strings.Contains(old.Title, "Complete") {
		t.Errorf("got %+v for a stale result, want a warning with both words", old)
	}
}

// A check takes only a moment, so it is no warning. It is also no success, because nobody knows
// the part.
func TestResultBeforeTheCheckIsNoSuccess(t *testing.T) {
	for _, c := range []struct {
		outcome   pipeline.Outcome
		freshness studybook.Freshness
		title     string
		severity  types.CalloutSeverity
	}{
		{pipeline.Complete, studybook.Checking, "Complete, Checking", types.CalloutInfo},
		{pipeline.NotConverged, studybook.Checking, "Not converged, Checking", types.CalloutWarning},
		{pipeline.Failed, studybook.Checking, "Failed, Checking", types.CalloutError},
		{pipeline.Complete, studybook.Unknown, "Complete, Not checked", types.CalloutWarning},
		{pipeline.Failed, studybook.Unknown, "Failed, Not checked", types.CalloutError},
	} {
		got := controlOf(t, results(t, withRun(c.outcome, c.freshness)), "outcome")
		if got.Title != c.title || got.CalloutSeverity != c.severity || strings.Contains(got.Text, "values are stable") {
			t.Errorf("got the callout %q (%v) %q, want %q (%v) without the text of a valid result", got.Title, got.CalloutSeverity, got.Text, c.title, c.severity)
		}
	}
}

func TestReasonHasTheNamesOfTheUser(t *testing.T) {
	controls := results(t, failedPipe())
	if text := controlOf(t, controls, "outcome").Text; text != "Opening Inlet 1: the Reynolds number is 2500, expected 2000 or less." {
		t.Errorf("got the reason %q", text)
	}
	warnings := controlOf(t, controls, "warnings")
	want := "Layers: the wall face 1 got 1 of 3 layers and 30 % of their thickness, expected 80 % or more of both.\n" +
		"Patch area: Outlet 1 has 1 m2 in the mesh and 2 m2 in the CAD model."
	if warnings.Title != "2 warnings" || warnings.Text != want || warnings.CalloutSeverity != types.CalloutWarning {
		t.Errorf("got %q and\n%q, want\n%q", warnings.Title, warnings.Text, want)
	}
}

func TestCauseHasAButtonToItsRow(t *testing.T) {
	for id, c := range map[string]struct {
		source study.Source
		row    string
		label  string
	}{
		"condition": {study.Source{Kind: study.SourceCondition, ID: "inlet"}, "study/S1/opening/L0001", "Select Inlet 1"},
		"opening":   {study.Source{Kind: study.SourcePatch, ID: "L0002"}, "study/S1/opening/L0002", "Select Outlet 1"},
		"face":      {study.Source{Kind: study.SourcePatch, ID: "F0001"}, "study/S1/walls", "Select Walls"},
		"field":     {study.Source{Kind: study.SourceField, ID: "mesh.maxCells"}, "study/S1/mesh", "Select Mesh"},
		"solve":     {study.Source{Kind: study.SourceField, ID: "stop.residualTarget"}, "study/S1/solve", "Select Solve"},
		"study":     {study.Source{Kind: study.SourceField, ID: "domain"}, "study/S1", "Select the study"},
		"gone":      {study.Source{Kind: study.SourceCondition, ID: "C9"}, "study/S1/openings", "Select Openings"},
	} {
		s := failedPipe()
		s.Entry.Run.Source = &c.source
		if row, found := panels.CauseRow(s.Entry); !found || row != c.row {
			t.Errorf("%s: got the row %q, %v; want %q", id, row, found, c.row)
		}
		button := controlOf(t, results(t, s), "cause")
		if button.Text != c.label || button.CommandID != "Flow.ShowCause" {
			t.Errorf("%s: got the button %+v, want %q", id, button, c.label)
		}
	}
	s := solvedPipe(pipeline.Complete)
	if _, found := panels.CauseRow(s.Entry); found || findControl(results(t, s), "cause") != nil {
		t.Error("got a cause for a run without one")
	}
}

func TestStudyWithoutARunHasNoResult(t *testing.T) {
	s := readyStudy()
	if controls := panels.Results(s.Entry, s.Freshness); controls != nil {
		t.Errorf("got %+v, want nothing", controls)
	}
	if _, found := panels.CauseRow(s.Entry); found {
		t.Error("got a cause without a run")
	}
}

func TestFoundResultHasAButton(t *testing.T) {
	s := readyStudy()
	s.Found = &studybook.RunSummary{Outcome: pipeline.Complete}
	controls := panels.Inspector(viewOf(s)).Controls
	if offer := controlOf(t, controls, "found"); !strings.Contains(offer.Text, "Complete") {
		t.Errorf("got %+v, want the outcome in the offer", offer)
	}
	if button := controlOf(t, controls, "useFound"); button.CommandID != "Flow.UseFoundResult" {
		t.Errorf("got the button %+v", button)
	}
}

// The window draws its footer below all controls, so a button there would be out of view.
func TestHeaderStopsARunThatGoesOn(t *testing.T) {
	running, waiting, other, readOnly := viewOf(readyStudy()), viewOf(readyStudy()), viewOf(readyStudy()), viewOf(newStudy())
	running.Run = panels.RunView{StudyID: "S1", Stage: pipeline.StageMesh}
	waiting.Run = panels.RunView{StudyID: "S2", Waiting: []string{"S1"}}
	other.Run = panels.RunView{StudyID: "S2"}
	readOnly.ReadOnly = "no"
	for name, c := range map[string]struct {
		view     panels.View
		commands []string
		title    string
	}{
		"running": {running, []string{"Flow.Finish", "Flow.Stop"}, "Meshing"}, "waiting": {waiting, []string{"Flow.Finish", "Flow.Stop"}, "Waiting"},
		"other": {other, []string{"Flow.Finish", "Flow.Solve"}, "Ready"}, "missing": {viewOf(newStudy()), []string{"Flow.Finish", "Flow.Solve"}, "3 missing"},
		"read only": {readOnly, []string{"Flow.Finish"}, "3 missing"},
	} {
		window := panels.Inspector(c.view)
		if !slices.Equal(window.HeaderCommandIDs, c.commands) || window.Footer != nil {
			t.Errorf("%s: got the header %q and the footer %+v, want %q and none", name, window.HeaderCommandIDs, window.Footer, c.commands)
		}
		if title := controlOf(t, window.Controls, "state").Title; title != c.title {
			t.Errorf("%s: got the state %q, want %q", name, title, c.title)
		}
	}
	if badge := rowOf(t, panels.Tree(waiting).Nodes, "study/S1").BadgeText; badge != "Waiting" {
		t.Errorf("got the badge %q for a study that waits", badge)
	}
}

// The user cannot reach the run of a closed document, so the study that waits for it has the button.
func TestStudyThatWaitsForAClosedDocument(t *testing.T) {
	for name, c := range map[string]struct {
		run  panels.RunView
		text string
		has  bool
	}{
		"closed":    {panels.RunView{Waiting: []string{"S1"}, ClosedRun: true}, "closed document", true},
		"open":      {panels.RunView{Waiting: []string{"S1"}}, "end of a different run", false},
		"not asked": {panels.RunView{ClosedRun: true}, "all that a run needs", false},
	} {
		v := viewOf(readyStudy())
		v.Run = c.run
		controls := panels.Inspector(v).Controls
		if text := controlOf(t, controls, "state").Text; !strings.Contains(text, c.text) {
			t.Errorf("%s: got the text %q, want %q in it", name, text, c.text)
		}
		button := findControl(controls, "stopOther")
		if (button != nil) != c.has || c.has && button.CommandID != "Flow.StopOther" {
			t.Errorf("%s: got the button %+v, want one: %v", name, button, c.has)
		}
	}
}

func TestFirstMissingIsAtItsRow(t *testing.T) {
	s := newStudy()
	row, text, found := panels.FirstMissing(s)
	if !found || row != "study/SNEW/fluid" || text != panels.Missing(s)[0] {
		t.Errorf("got %q, %q, %v; want the row of the fluid", row, text, found)
	}
	s = readyStudy()
	s.Findings = []study.Finding{{Code: panels.CodeBodyLost, Target: "domain"}}
	if row, _, _ := panels.FirstMissing(s); row != "study/S1" {
		t.Errorf("got the row %q for the body, want that of the study", row)
	}
	if _, _, found := panels.FirstMissing(readyStudy()); found {
		t.Error("got a missing thing for a study that is ready")
	}
}

func TestRowsOfTheRun(t *testing.T) {
	for row, want := range map[string]bool{"study/S1/solve": true, "study/S1/results": true, "study/S1": false, "study/S1/mesh": false, "flow": false} {
		if got := panels.ShowsRun(row); got != want {
			t.Errorf("%s: got %v, want %v", row, got, want)
		}
	}
}

func TestPressureHasOneButton(t *testing.T) {
	for state, want := range map[panels.PressureState]string{
		panels.PressureHidden: panels.CommandShow, panels.PressureComes: panels.CommandHide, panels.PressureShown: panels.CommandHide,
	} {
		v := viewOf(solvedPipe(pipeline.NotConverged))
		v.Pressure = state
		section := controlOf(t, panels.Inspector(v).Controls, "section.results").Children
		if section[0].ID != "outcome" || section[1].CommandID != want && section[2].CommandID != want {
			t.Errorf("%d: got the controls %+v, want %s below the outcome", state, section[:3], want)
		}
		if told := findControl(section, "pressureComes") != nil; told != (state == panels.PressureComes) {
			t.Errorf("%d: got a text about a picture on its way: %v", state, told)
		}
	}
	diverged := panels.Inspector(viewOf(solvedPipe(pipeline.Diverged))).Controls
	if findControl(diverged, "showPressure") != nil || findControl(diverged, "hidePressure") != nil {
		t.Error("got a button for the pressure of a run that has none")
	}
}

func TestLeakResultHasAddOpeningButtons(t *testing.T) {
	s := withRun(pipeline.Failed, studybook.Fresh)
	s.Entry.Run.Reason = "leak: postProcessing/constant/leakPath.vtp"
	controls := results(t, s)
	if controls[0].ID != "outcome" || controls[1].ID != "grid.leakAdd" {
		t.Fatalf("got controls %+v, want outcome followed by leak add buttons", controls)
	}
	inlet := controlOf(t, controls, "leak.addInlet")
	outlet := controlOf(t, controls, "leak.addOutlet")
	if inlet.Text != "Add inlet" || inlet.CommandID != panels.CommandAddInlet ||
		outlet.Text != "Add outlet" || outlet.CommandID != panels.CommandAddOutlet {
		t.Errorf("got buttons %+v and %+v, want Add inlet and Add outlet", inlet, outlet)
	}

	// Non-leak failed runs and complete runs do not show leak add buttons.
	nonLeak := failedPipe()
	if findControl(results(t, nonLeak), "grid.leakAdd") != nil {
		t.Error("got leak add buttons for a non-leak failure")
	}
	complete := solvedPipe(pipeline.Complete)
	if findControl(results(t, complete), "grid.leakAdd") != nil {
		t.Error("got leak add buttons for a complete run")
	}

	// A stale leak run keeps the buttons and shows Stale in the outcome callout.
	s.Freshness = studybook.Stale
	staleControls := results(t, s)
	if !strings.Contains(controlOf(t, staleControls, "outcome").Title, "Stale") {
		t.Errorf("got title %q, want Stale", controlOf(t, staleControls, "outcome").Title)
	}
	if findControl(staleControls, "leak.addOutlet") == nil {
		t.Error("stale leak run lost the Add outlet button")
	}
}

func TestContinueButtonRespectsCanContinueAndState(t *testing.T) {
	s := solvedPipe(pipeline.Stopped)
	s.CanContinue = true
	controls := panels.Inspector(viewOf(s)).Controls
	btn := controlOf(t, controls, "continue")
	if btn.Text != "Continue" || btn.CommandID != panels.CommandContinue {
		t.Errorf("got continue button %+v, want Continue/%s", btn, panels.CommandContinue)
	}
	v := viewOf(s)
	v.ReadOnly = "read only"
	if findControl(panels.Inspector(v).Controls, "continue") != nil {
		t.Error("got continue button for a read-only study")
	}
	v = viewOf(s)
	v.Run = panels.RunView{StudyID: "S1", Stage: pipeline.StageSolve}
	if findControl(panels.Inspector(v).Controls, "continue") != nil {
		t.Error("got continue button while study is running")
	}
	s.CanContinue = false
	if findControl(panels.Inspector(viewOf(s)).Controls, "continue") != nil {
		t.Error("got continue button when CanContinue is false")
	}
}
