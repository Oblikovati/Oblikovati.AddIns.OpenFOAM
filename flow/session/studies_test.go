// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/hosttest"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

// stored gives the text of the studies in the active document.
func (b bench) stored() string {
	b.Helper()
	listed, err := b.host.Documents().Interests(0)
	if err != nil {
		b.Fatal(err)
	}
	for _, r := range listed.Interests {
		if r.ClientID == "com.oblikovati.flow" && r.Name == "studies" {
			return r.ClientData
		}
	}
	return ""
}

func (b bench) book() studybook.Book {
	b.Helper()
	book, err := studybook.Decode(b.stored())
	if err != nil {
		b.Fatal(err)
	}
	return book
}

// store writes a text as a different program does.
func (b bench) store(raw string) {
	b.Helper()
	_, err := b.host.Documents().AddInterest(0, types.DocumentInterestRecord{ClientID: "com.oblikovati.flow", Name: "studies", DataVersion: 1, ClientData: raw})
	if err != nil {
		b.Fatal(err)
	}
	b.flow.Settle()
}

// pipeEntry is a complete study of the pipe of the desk.
func pipeEntry() studybook.Entry {
	return studybook.Entry{Study: flowtest.PipeStudy(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16)), BodyKey: "pipe"}
}

// movingEntry has a wall that moves, so Solve asks the host for the axis of its face. No other
// part of the session makes this call: a test can keep it to stay in the reading.
func movingEntry() studybook.Entry {
	entry := pipeEntry()
	i := slices.IndexFunc(entry.Study.Faces, func(f study.PatchBinding) bool { return f.FaceKey == "bore" })
	entry.Study.Conditions = append(entry.Study.Conditions, study.Condition{
		ID: "moving", Kind: study.ConditionMovingWall, Patch: entry.Study.Faces[i].Patch, Value: study.Quantity{Value: 1, Unit: "mm/s"}, Direction: [3]float64{1, 0, 0},
	})
	return entry
}

func encoded(t *testing.T, entries ...studybook.Entry) string {
	t.Helper()
	raw, err := studybook.Encode(studybook.Book{Format: studybook.Format, Entries: entries})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// openWith opens the workbench on a part that already has studies.
func openWith(t *testing.T, entries ...studybook.Entry) bench {
	t.Helper()
	b := newBench(t)
	b.store(encoded(t, entries...))
	b.command("Flow.Open")
	return b
}

func (b bench) row(id string) (wire.BrowserNodeSpec, bool) {
	pane, _ := b.desk.Pane("flow.tree")
	return findRow(pane.Nodes, id)
}

func findRow(nodes []wire.BrowserNodeSpec, id string) (wire.BrowserNodeSpec, bool) {
	for _, n := range nodes {
		if n.ID == id {
			return n, true
		}
		if found, ok := findRow(n.Children, id); ok {
			return found, true
		}
	}
	return wire.BrowserNodeSpec{}, false
}

func (b bench) menu(row, item string) {
	b.Helper()
	b.desk.ChooseNodeMenu("flow.tree", row, item)
	b.flow.Settle()
}

func (b bench) control(id string) wire.PanelControlSpec {
	b.Helper()
	window, _ := b.desk.Window("flow.inspector")
	found, ok := findControl(window.Controls, id)
	if !ok {
		b.Fatalf("the inspector has no control %q", id)
	}
	return found
}

func findControl(controls []wire.PanelControlSpec, id string) (wire.PanelControlSpec, bool) {
	for _, c := range controls {
		if c.ID == id {
			return c, true
		}
		if found, ok := findControl(c.Children, id); ok {
			return found, true
		}
	}
	return wire.PanelControlSpec{}, false
}

func (b bench) expectStatus(want string) {
	b.Helper()
	if got := b.desk.StatusText(); !strings.Contains(got, want) {
		b.Errorf("got the status text %q, want %q in it", got, want)
	}
}

func TestNewStudyIsSavedInTheDocument(t *testing.T) {
	b := newBench(t)
	b.command("Flow.Open")
	b.command("Flow.NewStudy")
	b.menu("flow", "new")
	entries := b.book().Entries
	if len(entries) != 2 || entries[0].Study.Name != "Study 1" || entries[1].Study.Name != "Study 2" || entries[0].BodyKey != "pipe" {
		t.Fatalf("got the studies %+v, want two of the body pipe", entries)
	}
	if got := count(b.desk.Calls(), wire.MethodDocumentsAddInterest); got != 2 {
		t.Errorf("got %d saves, want one for each study", got)
	}
	row, shown := b.row(panels.StudyRow(entries[1].Study.ID))
	if !shown || !row.Selected || row.Label != "Study 2" || row.BadgeText != "3 missing" {
		t.Errorf("got the row %+v, want the new study selected", row)
	}
	if name, body := b.control("name").Value, b.control("body").Value; name != "Study 2" || body != "Solid1" {
		t.Errorf("got the name %q and the body %q in the inspector", name, body)
	}
	b.expectQuietLog()
}

func TestNewStudyOpensTheWorkbench(t *testing.T) {
	b := newBench(t)
	b.command("Flow.NewStudy")
	b.expectOpen(true)
	if got := len(b.book().Entries); got != 1 {
		t.Errorf("got %d studies, want 1", got)
	}
	none := startOn(t, hosttest.NewDesk())
	none.command("Flow.NewStudy")
	none.expectOpen(false)
	none.expectStatus("Open a part to use Flow.")
}

func TestNewStudyTakesTheSelectedBody(t *testing.T) {
	desk := hosttest.NewDesk() // the host has keys with hex digits
	part := desk.AddPart("Pipe", withKeys(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16), "0a", "0b", "0c", "0d"))
	desk.AddSolid(part, withKeys(flowtest.FluidCylinder(0.010, 0.050, 16), "1a", "1b", "1c"))
	b := startOn(t, desk)
	b.command("Flow.Open")
	for selected, want := range map[string]string{"face:1a": "cylinder", "face:0a": "pipe", "face:ff": "pipe", "edge:1": "pipe"} {
		b.desk.Select(selected)
		b.command("Flow.NewStudy")
		entries := b.book().Entries
		if got := entries[len(entries)-1].BodyKey; got != want {
			t.Errorf("%s: got the body %q, want %q", selected, got, want)
		}
	}
	b.desk.Select()
	b.command("Flow.NewStudy")
	if got := b.control("body").Value; got != "Solid1" {
		t.Errorf("got the body %q without a selection, want the first one", got)
	}
}

func TestNewStudyNeedsASolidBody(t *testing.T) {
	desk := hosttest.NewDesk()
	desk.AddEmptyPart("Pipe")
	b := startOn(t, desk)
	b.command("Flow.Open")
	b.command("Flow.NewStudy")
	b.expectStatus("The part has no solid body.")
	if b.stored() != "" {
		t.Error("got a study without a body")
	}
	b.expectQuietLog()
}

func TestCopyIsIndependent(t *testing.T) {
	b := openWith(t, pipeEntry())
	b.menu(panels.StudyRow("S1"), "copy")
	entries := b.book().Entries
	if len(entries) != 2 || entries[1].Study.Name != "Pipe copy" || entries[1].Study.ID == "S1" {
		t.Fatalf("got the studies %+v, want a copy with a different ID", entries)
	}
	id := entries[1].Study.ID
	b.menu(panels.OpeningRow(id, "L0001"), "remove")
	entries = b.book().Entries
	if len(entries[0].Study.Conditions) != 2 || len(entries[1].Study.Conditions) != 1 {
		t.Errorf("got %d and %d conditions, want 2 in the first study and 1 in the copy", len(entries[0].Study.Conditions), len(entries[1].Study.Conditions))
	}
}

func named(e studybook.Entry, id, name string) studybook.Entry {
	e.Study.ID, e.Study.Name = id, name
	return e
}

func TestUndoRestoresADeletedCondition(t *testing.T) {
	b := openWith(t, pipeEntry())
	b.desk.SelectNode("flow.tree", panels.OpeningRow("S1", "L0001"))
	b.command("Flow.RemoveCondition")
	s := b.book().Entries[0].Study
	if len(s.Conditions) != 1 || len(s.Openings) != 1 {
		t.Errorf("got %d conditions and %d openings, want 1 and 1", len(s.Conditions), len(s.Openings))
	}
	if _, shown := b.row(panels.OpeningRow("S1", "L0001")); shown {
		t.Error("the tree has the removed opening")
	}
	b.desk.Undo()
	b.flow.Settle()
	if got := b.stored(); got != encoded(t, pipeEntry()) {
		t.Errorf("got the studies %s, want those from before", got)
	}
	if row, shown := b.row(panels.OpeningRow("S1", "L0001")); !shown || row.Label != "Inlet 1" {
		t.Errorf("got the row %+v, want Inlet 1", row)
	}
	b.command("Flow.RemoveCondition")
	b.expectStatus("Select an opening in the tree.")
	b.expectQuietLog()
}

func withKeys(snap domain.Snapshot, keys ...string) domain.Snapshot {
	for i := range snap.Faces {
		snap.Faces[i].Key = keys[i]
	}
	return snap
}

func TestWallConditionsStayAfterTheRemovalOfAnOpening(t *testing.T) {
	entry := pipeEntry()
	entry.Study.Conditions = append(entry.Study.Conditions, study.Condition{ID: "slip", Kind: study.ConditionSlipWall, Patch: "F0001"})
	b := openWith(t, entry)
	b.menu(panels.OpeningRow("S1", "L0002"), "remove")
	conditions := b.book().Entries[0].Study.Conditions
	if len(conditions) != 2 || conditions[1].ID != "slip" {
		t.Errorf("got the conditions %+v, want the inlet and the wall", conditions)
	}
}

// The menu of an earlier tree can name a row that is not there any more. The selected study
// must not take its place.
func TestMenuOfARowThatIsGone(t *testing.T) {
	for _, c := range []struct{ row, item string }{
		{"study/GONE", panels.MenuDelete}, {"study/GONE", panels.MenuCopy}, {panels.OpeningRow("GONE", "L0001"), panels.MenuRemove},
		{panels.OpeningRow("S1", "L0009"), panels.MenuRemove},
	} {
		t.Run(c.item+" "+c.row, func(t *testing.T) {
			b := openWith(t, pipeEntry())
			b.desk.SelectNode("flow.tree", panels.OpeningRow("S1", "L0001"))
			b.flow.Settle()
			before := b.stored()
			b.flow.Notify(fmt.Appendf(nil, `{"type":"browser.node","pane":"flow.tree","node":%q,"gesture":"menu","menuItem":%q}`, c.row, c.item))
			b.flow.Settle()
			if b.stored() != before {
				t.Errorf("got the studies %s, want no change", b.stored())
			}
			b.expectStatus("This row is not there any more.")
			if row, _ := b.row(panels.OpeningRow("S1", "L0001")); !row.Selected {
				t.Error("the selection changed, want the row from before")
			}
			b.expectQuietLog()
		})
	}
}
