// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/studybook"
)

func TestDeleteStudyWithoutResults(t *testing.T) {
	b := openWith(t, pipeEntry(), named(pipeEntry(), "S2", "Second"))
	b.desk.SelectNode("flow.tree", panels.StudyRow("S1"))
	b.command("Flow.DeleteStudy")
	if entries := b.book().Entries; len(entries) != 1 || entries[0].Study.ID != "S2" {
		t.Errorf("got the studies %+v, want only S2", entries)
	}
	if row, _ := b.row(panels.StudyRow("S2")); !row.Selected {
		t.Error("the other study is not selected")
	}
	b.command("Flow.DeleteStudy")
	b.command("Flow.DeleteStudy")
	b.expectStatus("Select a study in the tree.")
	b.expectQuietLog()
}

func withRun(e studybook.Entry) studybook.Entry {
	e.Run = &studybook.RunSummary{StudyDigest: e.Study.Digest(), Fingerprint: "f", Outcome: pipeline.Complete}
	return e
}

func (b bench) makeCase(id string, bytes int) string {
	b.Helper()
	folder := filepath.Join(b.computer.root, id, "100")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "p"), make([]byte, bytes), 0o600); err != nil {
		b.Fatal(err)
	}
	return filepath.Dir(folder)
}

func (b bench) question() (string, wire.ShowPromptArgs) {
	b.Helper()
	for _, study := range []string{"S1", "S2"} {
		id := "flow.delete/1/" + study
		if asked, open := b.desk.Prompt(id); open {
			return id, asked
		}
	}
	b.Fatal("got no question")
	return "", wire.ShowPromptArgs{}
}

func TestDeleteStudyWithResultsAsksFirst(t *testing.T) {
	b := openWith(t, withRun(pipeEntry()))
	folder := b.makeCase("S1", 2_500_000)
	b.menu(panels.StudyRow("S1"), "delete")
	id, asked := b.question()
	if !strings.Contains(asked.Message, "2.5 MB") || !strings.Contains(asked.Message, "Pipe") || !slices.Equal(asked.Buttons, []string{"Delete", "Keep"}) || asked.Default != 1 {
		t.Errorf("got the question %+v, want the size and the name", asked)
	}
	b.desk.AnswerPrompt(id, "Keep")
	b.flow.Settle()
	if _, err := os.Stat(folder); err != nil || len(b.book().Entries) != 1 {
		t.Errorf("the answer Keep removed something: %v", err)
	}
	b.menu(panels.StudyRow("S1"), "delete")
	b.desk.AnswerPrompt(id, "Delete")
	b.flow.Settle()
	if _, err := os.Stat(folder); !os.IsNotExist(err) || len(b.book().Entries) != 0 {
		t.Errorf("got the error %v for the case folder and %d studies, want both removed", err, len(b.book().Entries))
	}
	b.expectQuietLog()
}

// A case folder can be there without a summary, for example after a crash during a run.
func TestDeleteAsksForACaseWithoutASummary(t *testing.T) {
	b := openWith(t, pipeEntry())
	b.makeCase("S1", 400)
	b.command("Flow.DeleteStudy")
	if _, asked := b.question(); !strings.Contains(asked.Message, "less than 0.1 MB") {
		t.Errorf("got the question %q, want a small size", asked.Message)
	}
}

// The user can go to a different document before the answer. The answer is only for the study
// of the question.
func TestAnswerForAnotherDocumentDeletesNothing(t *testing.T) {
	b := openWith(t, withRun(pipeEntry()))
	folder := b.makeCase("S1", 10)
	b.command("Flow.DeleteStudy")
	id, _ := b.question()
	b.desk.AddPart("Elbow", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
	b.desk.AnswerPrompt(id, "Delete")
	b.flow.Settle()
	b.desk.Activate(1)
	b.flow.Settle()
	if _, err := os.Stat(folder); err != nil || len(b.book().Entries) != 1 {
		t.Errorf("got the error %v and %d studies, want both kept", err, len(b.book().Entries))
	}
	b.expectStatus("Flow deleted nothing")
}

func TestCaseThatCannotBeRemovedIsTold(t *testing.T) {
	b := openWith(t, withRun(pipeEntry()))
	b.computer.root = "" // the store is not known
	b.command("Flow.DeleteStudy")
	id, asked := b.question()
	if strings.Contains(asked.Message, "MB") {
		t.Errorf("got the question %q with a size that nobody knows", asked.Message)
	}
	b.desk.AnswerPrompt(id, "Delete")
	b.flow.Settle()
	b.expectStatus("the results stay on this computer")
	if len(b.book().Entries) != 0 {
		t.Error("the study is still in the document")
	}
}
