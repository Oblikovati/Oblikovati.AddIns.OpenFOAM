// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"strings"
	"testing"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/hosttest"
	"oblikovati.org/flow/flow/panels"
)

func TestNewerBookIsNeverWritten(t *testing.T) {
	for name, c := range map[string]struct{ raw, text string }{
		"newer":   {`{"format":2,"studies":[]}`, "format 2"},
		"study":   {`{"format":1,"entries":[{"study":{"format":2,"id":"S1","newField":true},"bodyKey":"pipe"}]}`, "(format 2). This Flow reads format 1."},
		"entry":   {`{"format":1,"entries":[{"study":{"format":2,"id":"S1"},"bodyKey":"pipe","newField":true}]}`, "(format 2). This Flow reads format 1."},
		"damaged": {`{"format":1,"entries":7}`, "cannot read the studies"},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			b.store(c.raw)
			b.command("Flow.Open")
			saves := count(b.desk.Calls(), wire.MethodDocumentsAddInterest)
			for _, id := range []string{"Flow.NewStudy", "Flow.DeleteStudy", "Flow.RemoveCondition"} {
				b.command(id)
			}
			if asked := b.control("readOnly").Text; !strings.Contains(asked, c.text) {
				t.Errorf("got the text %q, want %q in it", asked, c.text)
			}
			if row, _ := b.row("flow"); row.BadgeText != "Read only" {
				t.Errorf("got the badge %q, want Read only", row.BadgeText)
			}
			b.expectStatus(c.text)
			b.flow.Shutdown()
			if got := count(b.desk.Calls(), wire.MethodDocumentsAddInterest); got != saves || b.stored() != c.raw {
				t.Errorf("got %d saves and the text %s, want the text without a change", got-saves, b.stored())
			}
		})
	}
}

// The name of a document is not unique, and the host names only the name after a change.
func TestTwoDocumentsWithOneName(t *testing.T) {
	desk := hosttest.NewDesk()
	first := desk.AddPart("Pipe", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
	second := desk.AddPart("Pipe", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
	b := startOn(t, desk)
	b.command("Flow.Open")
	b.command("Flow.NewStudy")
	desk.Activate(first)
	b.flow.Settle()
	if _, shown := b.row("empty"); !shown {
		t.Error("the first document shows the study of the second one")
	}
	b.command("Flow.NewStudy")
	b.command("Flow.NewStudy")
	if got := len(b.book().Entries); got != 2 {
		t.Errorf("got %d studies in the first document, want 2", got)
	}
	desk.Recolor(second)
	desk.Activate(second)
	b.flow.Settle()
	if got := len(b.book().Entries); got != 1 {
		t.Errorf("got %d studies in the second document, want 1", got)
	}
	if name := b.control("name").Value; name != "Study 1" {
		t.Errorf("got the name %q in the inspector, want Study 1", name)
	}
	b.expectQuietLog()
}

func TestDocumentsWithoutAPart(t *testing.T) {
	b := openWith(t, pipeEntry())
	b.desk.AddAssembly("Pump")
	b.flow.Settle()
	if row, _ := b.row("empty"); row.Label != "Open a part to use Flow" {
		t.Errorf("got the row %+v for an assembly", row)
	}
	b.command("Flow.NewStudy")
	b.expectStatus("Open a part to use Flow.")
	b.desk.CloseDocument(2)
	b.flow.Settle()
	if _, shown := b.row(panels.StudyRow("S1")); !shown {
		t.Error("the studies of the part are not in the tree after the assembly closed")
	}
	b.expectQuietLog()
}

func TestSelectedStudyStaysForEachDocument(t *testing.T) {
	b := openWith(t, pipeEntry(), named(pipeEntry(), "S2", "Second"))
	b.desk.SelectNode("flow.tree", panels.StudyRow("S2"))
	b.desk.AddPart("Elbow", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
	b.desk.Activate(1)
	b.flow.Settle()
	if name := b.control("name").Value; name != "Second" {
		t.Errorf("got the study %q, want the selected one", name)
	}
}

func TestEqualSurfacesAreNotSentAgain(t *testing.T) {
	b := openWith(t, pipeEntry())
	panes, windows := count(b.desk.Calls(), wire.MethodBrowserSetPane), count(b.desk.Calls(), wire.MethodDockableWindowsSet)
	b.desk.SelectNode("flow.tree", panels.StudyRow("S1"))
	b.desk.Recolor(1)
	b.flow.Settle()
	if got := count(b.desk.Calls(), wire.MethodBrowserSetPane) - panes; got != 0 {
		t.Errorf("got %d panes with equal content, want none", got)
	}
	if got := count(b.desk.Calls(), wire.MethodDockableWindowsSet) - windows; got != 0 {
		t.Errorf("got %d windows with equal content, want none", got)
	}
}

// A change of the part must not open a window that the user closed.
func TestClosedInspectorStaysClosedAfterAChange(t *testing.T) {
	b := openWith(t, pipeEntry())
	if _, err := b.host.DockableWindows().SetVisible("flow.inspector", false); err != nil {
		t.Fatal(err)
	}
	b.command("Flow.NewStudy")
	if window, _ := b.desk.Window("flow.inspector"); window.Visible {
		t.Error("the inspector opened by itself")
	}
	b.desk.SelectNode("flow.tree", panels.StudyRow("S1"))
	b.flow.Settle()
	if window, _ := b.desk.Window("flow.inspector"); !window.Visible || b.control("name").Value != "Pipe" {
		t.Errorf("got the inspector %+v, want the selected study", window)
	}
}

func TestFailedSaveIsToldAndRepeated(t *testing.T) {
	b := newBench(t)
	b.command("Flow.Open")
	b.desk.FailNext(wire.MethodDocumentsAddInterest, "the document is locked")
	b.command("Flow.NewStudy")
	b.expectStatus("the document is locked")
	b.command("Flow.NewStudy")
	if got := len(b.book().Entries); got != 2 {
		t.Errorf("got %d studies after a good save, want both", got)
	}
}

func TestLargeBookGivesAWarning(t *testing.T) {
	entry := pipeEntry()
	for range 3000 {
		entry.Study.BindFace(strings.Repeat("0a", 16) + string(rune('a'+len(entry.Study.Faces)%26)) + strings.Repeat("b", len(entry.Study.Faces)/26))
	}
	b := openWith(t, entry)
	b.command("Flow.NewStudy")
	b.expectStatus("The flow studies make this document large")
}

// A study needs the program only for a run, so all of the setup is possible without it.
func TestProgramIsSearchedAfterTheOpen(t *testing.T) {
	c := &computer{files: map[string]string{}, root: t.TempDir()}
	c.install("2606")
	c.install("2512")
	b := startWith(t, deskWithAPart(), c)
	if asked := c.questions(); len(asked) != 0 {
		t.Errorf("the start looked at the computer: %q", asked)
	}
	b.command("Flow.Open")
	if row, _ := b.row("runtime"); row.BadgeText != "Ready" || !strings.Contains(row.Tooltip, "2606") {
		t.Errorf("got the row %+v, want the supported version", row)
	}
	b.command("Flow.NewStudy")
	if options := b.control("runtime").Options; len(options) != 1 {
		t.Errorf("got the programs %q, want only the supported one", options)
	}
	asked := len(c.questions())
	b.command("Flow.Open")
	if got := len(c.questions()); got != asked {
		t.Error("the second open searched again")
	}
	b.expectQuietLog()
}

func TestProgramThatIsNotThereIsSearchedAgain(t *testing.T) {
	c := &computer{files: map[string]string{}, root: t.TempDir()}
	c.install("2512")
	b := startWith(t, deskWithAPart(), c)
	b.command("Flow.Open")
	if row, _ := b.row("runtime"); row.BadgeText != "Not supported" || !strings.Contains(row.Tooltip, "2512") || !strings.Contains(row.Tooltip, "2606") {
		t.Errorf("got the row %+v, want both versions", row)
	}
	c.install("2612")
	b.command("Flow.Open")
	if row, _ := b.row("runtime"); row.BadgeText != "Ready" {
		t.Errorf("got the row %+v after an installation, want Ready", row)
	}
}

// Without the text of the document, a save could overwrite studies that Flow never saw.
func TestUnreadStudiesAreNotOverwritten(t *testing.T) {
	b := newBench(t)
	b.store(encoded(t, pipeEntry()))
	b.command("Flow.Open")
	raw := b.stored()
	b.desk.FailNext(wire.MethodDocumentsListInterests, "no answer")
	b.desk.AddPart("Elbow", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
	b.flow.Settle()
	b.expectStatus("no answer")
	saves := b.saves()
	b.command("Flow.NewStudy")
	if got := b.saves() - saves; got != 0 {
		t.Errorf("got %d saves in a document that Flow could not read, want none", got)
	}
	b.desk.Activate(1)
	b.flow.Settle()
	if b.stored() != raw {
		t.Error("the studies of the other document changed")
	}
	b.desk.Activate(2)
	b.command("Flow.NewStudy")
	if got := b.saves() - saves; got != 1 {
		t.Errorf("got %d saves after a good reading, want 1", got)
	}
}

// The host can close a document while the event of its last change is on the way. The document is
// then not there to read, and the event of the close comes next.
func TestChangeOfAClosedDocumentIsNoError(t *testing.T) {
	b := openWith(t, pipeEntry())
	b.desk.OnEvent(func(raw []byte) {
		if strings.Contains(string(raw), "document.closed") {
			b.flow.Notify([]byte(`{"type":"model.changed","document":"Pipe","changes":1}`))
		}
		b.flow.Notify(raw)
	})
	b.desk.CloseDocument(1)
	b.flow.Settle()
	b.expectQuietLog()
}

// A document that stays in front and gives no studies is a fault.
func TestStudiesThatCannotBeReadAreAnError(t *testing.T) {
	b := openWith(t, pipeEntry())
	b.desk.FailNext(wire.MethodDocumentsListInterests, "the store has no answer")
	b.desk.Recolor(1)
	b.flow.Settle()
	if !strings.Contains(b.log.String(), "the store has no answer") {
		t.Errorf("got the log %q, want the reason", b.log.String())
	}
}
