// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"bytes"
	"strings"
	"testing"

	"oblikovati.org/api/client"

	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/hosttest"
	"oblikovati.org/flow/flow/studybook"
)

func TestSolveRefusesADraft(t *testing.T) {
	flow, desk := pipeWithAStudy(t)
	if _, reason := flow.studio.readyToSolve(); reason != "" {
		t.Fatalf("got the reason %q for a complete study, want none", reason)
	}
	if _, err := client.New(desk).DockableWindows().SetValue("flow.inspector", "value:inlet", "2,5"); err != nil {
		t.Fatal(err)
	}
	flow.Settle()
	if _, reason := flow.studio.readyToSolve(); !strings.Contains(reason, "marked") {
		t.Errorf("got the reason %q, want the wrong value", reason)
	}
}

func TestSolveNeedsAStudyWithoutAGap(t *testing.T) {
	flow, desk := pipeWithAStudy(t)
	desk.ChooseNodeMenu("flow.tree", "study/S1/opening/L0002", "remove")
	flow.Settle()
	if _, reason := flow.studio.readyToSolve(); reason == "" {
		t.Error("got no reason for a study with one opening")
	}
	desk.ChooseNodeMenu("flow.tree", "study/S1", "delete")
	flow.Settle()
	if _, reason := flow.studio.readyToSolve(); reason != sayNoStudy {
		t.Errorf("got the reason %q without a study, want %q", reason, sayNoStudy)
	}
	desk.CloseDocument(1)
	flow.Settle()
	if _, reason := flow.studio.readyToSolve(); reason != sayNoPart {
		t.Errorf("got the reason %q without a part, want %q", reason, sayNoPart)
	}
}

func pipeWithAStudy(t *testing.T) (*Session, *hosttest.Desk) {
	t.Helper()
	pipe := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16)
	desk := hosttest.NewDesk()
	part := desk.AddPart("Pipe", pipe)
	raw, err := studybook.Encode(studybook.Book{Format: studybook.Format, Entries: []studybook.Entry{{Study: flowtest.PipeStudy(pipe), BodyKey: "pipe"}}})
	if err != nil {
		t.Fatal(err)
	}
	flow := startedOn(desk, &bytes.Buffer{})
	desk.OnEvent(flow.Notify)
	t.Cleanup(flow.Shutdown)
	if err := flow.studio.bench.link.SaveBook(part, raw); err != nil {
		t.Fatal(err)
	}
	if _, err := client.New(desk).Commands().Execute("Flow.Open"); err != nil {
		t.Fatal(err)
	}
	flow.Settle()
	return flow, desk
}
