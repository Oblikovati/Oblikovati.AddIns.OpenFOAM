// SPDX-License-Identifier: GPL-3.0-or-later

package panels_test

import (
	"strings"
	"testing"

	"oblikovati.org/api/types"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
)

// innerStudy is a ready study whose outlet has the part in front of it.
func innerStudy() panels.StudyView {
	s := readyStudy()
	s.Notices = []study.Finding{{Code: domain.CodeFrontInPart, Target: "L0002", Message: "the space in front of L0002"}}
	return s
}

func TestNoticeIsAtTheRowOfItsOpening(t *testing.T) {
	nodes := panels.Tree(viewOf(innerStudy())).Nodes
	for row, want := range map[string]string{
		panels.OpeningRow("S1", "L0002"): "1 warning", "study/S1/openings": "1 warning",
		panels.OpeningRow("S1", "L0001"): "Ready", "study/S1": "Ready", "study/S1/walls": "Ready",
	} {
		if got := rowOf(t, nodes, row); got.BadgeText != want || (got.Status == types.BrowserStatusWarning) != (want == "1 warning") {
			t.Errorf("%s: got the badge %q with the status %q, want %q", row, got.BadgeText, got.Status, want)
		}
	}
	if got := rowOf(t, nodes, panels.OpeningRow("S1", "L0002")).Tooltip; !strings.Contains(got, "does not calculate the flow there") {
		t.Errorf("got the tooltip %q, want the reason of the warning", got)
	}
}

// What the user must repair is more important than what they must know.
func TestMissingGoesBeforeANotice(t *testing.T) {
	s := innerStudy()
	s.Notices = append(s.Notices, study.Finding{Code: domain.CodeFrontInPart, Target: "L0001"})
	s.Findings = []study.Finding{{Code: study.CodeConditionNotAbove0, Target: "outlet"}}
	nodes := panels.Tree(viewOf(s)).Nodes
	for row, want := range map[string]string{
		panels.OpeningRow("S1", "L0002"): "1 missing", panels.OpeningRow("S1", "L0001"): "1 warning", "study/S1/openings": "1 missing",
	} {
		if got := rowOf(t, nodes, row).BadgeText; got != want {
			t.Errorf("%s: got the badge %q, want %q", row, got, want)
		}
	}
	s.Findings = nil
	if got := rowOf(t, panels.Tree(viewOf(s)).Nodes, "study/S1/openings").BadgeText; got != "2 warnings" {
		t.Errorf("got the badge %q for two openings, want 2 warnings", got)
	}
}

func TestNoticeDoesNotStopARun(t *testing.T) {
	s := innerStudy()
	if _, text, found := panels.FirstMissing(s); found {
		t.Errorf("got %q against a run, want nothing", text)
	}
	controls := panels.Inspector(viewOf(s)).Controls
	if state := controlOf(t, controls, "state"); state.Title != "Ready" {
		t.Errorf("got the state %q, want Ready", state.Title)
	}
	notice := controlOf(t, controlOf(t, controls, "opening.L0002").Children, "notice.L0002")
	if notice.CalloutSeverity != types.CalloutWarning || !strings.Contains(notice.Text, "does not calculate the flow there") || strings.Contains(notice.Text, "L0002") {
		t.Errorf("got the callout %+v, want a warning without a patch ID", notice)
	}
	if findControl(controls, "notice.L0001") != nil {
		t.Error("got a warning at the opening without one")
	}
}

func TestPanelTellsThatThePartIsInFront(t *testing.T) {
	d := drafts()["opening.inner"]
	panel := panels.OpeningPanel(d)
	if notice := controlOf(t, panel.Controls, "notice"); panel.OKDisabled || !strings.Contains(notice.Text, "does not calculate the flow there") {
		t.Errorf("got the callout %+v (OK disabled: %v), want a warning and a possible OK", notice, panel.OKDisabled)
	}
	if got := panels.OpeningPanel(edited(d, "loop=1: 10 mm")); findControl(got.Controls, "notice") != nil {
		t.Error("got a warning for the opening at the end of the channel")
	}
	d.Loops[1].Fault = "not flat"
	if got := panels.OpeningPanel(edited(d)); findControl(got.Controls, "notice") != nil {
		t.Error("got a warning for an opening that is not possible")
	}
}

func TestResultHasTheTextOfTheNotice(t *testing.T) {
	s := solvedPipe("Complete")
	s.Entry.Run.Warnings = []string{domain.CodeFrontInPart + ": " + domain.CheckFronts(map[study.PatchID]float64{"L0002": 1}, 0.1)[0].Message}
	want := "The space in front of Outlet 1 is within the outer limits of the part, and Flow does not calculate the flow there."
	if got := controlOf(t, results(t, s), "warnings"); got.Text != want {
		t.Errorf("got the warning %q, want %q", got.Text, want)
	}
}
