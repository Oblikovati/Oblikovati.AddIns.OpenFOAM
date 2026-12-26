// SPDX-License-Identifier: GPL-3.0-or-later

//go:build live && linux

package livetest

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/hostlink"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

func (d *Desktop) book() studybook.Book {
	d.t.Helper()
	raw, _, err := hostlink.New(d.line).LoadBook(d.activeDocument())
	d.check("read the studies", err)
	book, err := studybook.Decode(raw)
	d.check("decode the studies", err)
	return book
}

// control gives a control of the inspector, and false when it is not there.
func (d *Desktop) control(id string) (wire.PanelControlSpec, bool) {
	d.t.Helper()
	for _, w := range d.windows() {
		if w.ID == panels.InspectorWindow {
			return findControl(w.Controls, id)
		}
	}
	return wire.PanelControlSpec{}, false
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

func (d *Desktop) waitForValue(id, want string) {
	d.t.Helper()
	d.WaitFor("the text "+want+" in "+id, answerLimit, func() bool {
		c, shown := d.control(id)
		return shown && c.Value == want
	})
}

func (d *Desktop) setValue(id, text string) {
	d.t.Helper()
	_, err := d.Client().DockableWindows().SetValue(panels.InspectorWindow, id, text)
	d.check("set "+id, err)
}

// waterStudy is a complete study of the pipe with a length of 100 mm.
func (d *Desktop) waterStudy(pipe wire.BodyInfo) studybook.Entry {
	d.t.Helper()
	return d.studyBetween(pipe, 0, 0.1)
}

// studyBetween has the inlet and the outlet in the end faces at two places of the X axis, in
// metres.
func (d *Desktop) studyBetween(body wire.BodyInfo, inletM, outletM float64) studybook.Entry {
	d.t.Helper()
	link := hostlink.New(d.line)
	solids, err := link.SolidBodies()
	d.check("list the solids", err)
	snap, err := link.ReadShape(study.Study{}, solids[0])
	d.check("read the part", err)
	s := study.New("SLIVE", "Water at 0.1 l/min")
	s.Fluid = study.Fluid{Name: "Water", DensityKgM3: 998.2, KinematicViscosityM2S: 1.0034e-6}
	d.addEnd(&s, snap, inletM)
	d.addEnd(&s, snap, outletM)
	s.Conditions = []study.Condition{
		{ID: "in", Kind: study.ConditionFlowRateInlet, Patch: "L0001", Value: study.Quantity{Value: 0.1, Unit: "l/min"}},
		{ID: "out", Kind: study.ConditionPressureOutlet, Patch: "L0002", Value: study.Quantity{Unit: "Pa"}},
	}
	return studybook.Entry{Study: s, BodyKey: body.Key, Fluid: studybook.FluidChoice{Library: "Water", Celsius: 20}}
}

// addEnd makes an opening of the hole in the end face at this place.
func (d *Desktop) addEnd(s *study.Study, snap domain.Snapshot, x float64) {
	d.t.Helper()
	end := slices.IndexFunc(snap.Faces, func(f domain.Face) bool { return isEndAt(f, x) })
	if end < 0 {
		d.t.Fatalf("got no face of %d at x = %g m, expected an end of the part", len(snap.Faces), x)
	}
	witness, err := domain.Witness(snap.Faces[end], 1)
	d.check("find the hole of the end face", err)
	s.SetWitness(s.AddOpening(snap.Faces[end].Key, 1), witness)
}

// isEndAt is true for a face across the X axis at this place.
func isEndAt(f domain.Face, x float64) bool {
	return !slices.ContainsFunc(f.Vertices, func(p domain.Point) bool { return math.Abs(p[0]-x) > 1e-9 })
}

func (d *Desktop) store(entries ...studybook.Entry) {
	d.t.Helper()
	raw, err := studybook.Encode(studybook.Book{Format: studybook.Format, Entries: entries})
	d.check("encode the studies", err)
	d.check("store the studies", hostlink.New(d.line).SaveBook(d.activeDocument(), raw))
}

func (d *Desktop) openFlow() {
	d.t.Helper()
	d.execute("Flow.Open")
	d.WaitFor("the open workbench", answerLimit, d.isOpen)
}

func TestStudyStaysInTheDocument(t *testing.T) {
	d := Open(t)
	d.Pipe(10, 16, 100)
	d.execute("Flow.NewStudy")
	d.waitForValue("name", "Study 1")
	d.Picture("new")
	d.setValue("fluid", "Water")
	d.setValue("cells", "16")
	d.setValue("name", "Cold water")
	d.WaitFor("the saved values", answerLimit, func() bool {
		s := d.book().Entries[0].Study
		return s.Name == "Cold water" && s.Mesh.CellsAcrossOpening == 16
	})
	d.SaveCloseOpen()
	d.openFlow()
	d.waitForValue("name", "Cold water")
	d.waitForValue("cells", "16")
	d.waitForValue("fluid", "Water")
	d.Picture("inspector")
}

// pipeWithWater opens the workbench on a complete study, and waits for the sizes of its openings.
func (d *Desktop) pipeWithWater() {
	d.t.Helper()
	d.store(d.waterStudy(d.Pipe(10, 16, 100)))
	d.openFlow()
	d.WaitFor("the size of the inlet", answerLimit, func() bool {
		c, shown := d.control("reynolds.L0001")
		return shown && c.Text != "not known"
	})
}

func (d *Desktop) inletValue() float64 { return d.book().Entries[0].Study.Conditions[0].Value.Value }

func TestInspectorOfACompleteStudy(t *testing.T) {
	d := Open(t)
	d.pipeWithWater()
	for id, want := range map[string]string{"diameter.L0001": "10 mm", "speed.L0001": "21.2 mm/s", "reynolds.L0001": "212"} {
		if c, _ := d.control(id); c.Text != want {
			t.Errorf("%s: got %q, want %q", id, c.Text, want)
		}
	}
	d.WaitFor("the end of the search for OpenFOAM", startLimit, func() bool {
		_, isSearching := d.control("noRuntime")
		return !isSearching
	})
	d.Picture("complete")
	for range 10 {
		d.Mouse(1200, 460, WheelDown)
	}
	d.Picture("end")
}

// Flow sends the window again after each pause. The field must keep its focus, its cursor, and
// the text of the user.
func TestTypeWithRealKeys(t *testing.T) {
	d := Open(t)
	d.pipeWithWater()
	d.Mouse(1400, 618, LeftButton) // behind the text 0.1 of the inlet
	d.Type("5")
	d.WaitFor("the saved value", answerLimit, func() bool { return d.inletValue() == 0.15 })
	d.Type("25")
	d.WaitFor("the value after the second pause", answerLimit, func() bool { return d.inletValue() == 0.1525 })
	d.Type(",")
	d.WaitFor("the message about the comma", answerLimit, func() bool {
		c, _ := d.control("value:in")
		return c.Value == "0.1525," && c.ValidationText != ""
	})
	d.Picture("draft")
	if got := d.inletValue(); got != 0.1525 {
		t.Errorf("got the value %v after a wrong text, want the one before it", got)
	}
	// The button also takes the focus from the field. A field with the focus keeps its text, and the
	// host sends this text as a new edit.
	for _, want := range []float64{0.15, 0.1} {
		d.Mouse(143, 19, LeftButton) // the button "Undo"
		d.WaitFor("the value from before", answerLimit, func() bool { return d.inletValue() == want })
	}
	d.waitForValue("value:in", "0.1")
	d.Picture("undone")
}

// The host writes the file before Flow gets the event of the command. The last value is thus not
// in the file. This test waits until Flow has saved the value: the document then counts as
// changed, and the host does not close it silently. A close in the same moment as the save is
// different: the host accepts it without a question, and the last value is lost (ADR-0013).
func TestSaveDirectlyAfterAKey(t *testing.T) {
	d := Open(t)
	d.pipeWithWater()
	documents, id := d.Client().Documents(), d.activeDocument()
	saved, err := documents.SaveAs(id, d.path("early.opd"))
	d.check("save the document", err)
	d.Mouse(1400, 618, LeftButton) // behind the text 0.1 of the inlet
	d.xdotool("key", "5", "key", "ctrl+s")
	d.WaitFor("the saved value", answerLimit, func() bool { return d.inletValue() == 0.15 })
	if _, err := documents.Close(id, false); err == nil || !strings.Contains(err.Error(), "unsaved changes") {
		t.Fatalf("got the error %v from the close, want one about unsaved changes", err)
	}
	_, err = documents.Close(id, true)
	d.check("close the document", err)
	_, err = documents.Open(wire.OpenDocumentArgs{FullDocumentName: saved.FullDocumentName, Visible: true})
	d.check("open the document", err)
	if got := d.inletValue(); got != 0.1 {
		t.Errorf("got the value %v in the file, want 0.1 from before the key", got)
	}
}

func TestQuestionBeforeADelete(t *testing.T) {
	d := Open(t)
	entry := d.waterStudy(d.Pipe(10, 16, 100))
	entry.Run = &studybook.RunSummary{StudyDigest: entry.Study.Digest(), Outcome: pipeline.Complete}
	folder := d.path("data", "oblikovati-flow", "cases", entry.Study.ID)
	d.check("make a case", os.MkdirAll(folder, 0o700))
	d.check("fill the case", os.WriteFile(filepath.Join(folder, "p"), make([]byte, 2_500_000), 0o600))
	d.store(entry)
	d.openFlow()
	d.execute("Flow.DeleteStudy")
	time.Sleep(time.Second) // the contract cannot tell that a question is open
	d.Picture("question")
	d.Mouse(588, 447, LeftButton) // the button "Keep"
	if _, err := os.Stat(folder); err != nil || len(d.book().Entries) != 1 {
		t.Fatalf("got the error %v and %d studies after Keep, want both kept", err, len(d.book().Entries))
	}
	d.execute("Flow.DeleteStudy")
	time.Sleep(time.Second)
	d.Mouse(534, 447, LeftButton) // the button "Delete"
	d.WaitFor("the end of the case", answerLimit, func() bool {
		_, err := os.Stat(folder)
		return os.IsNotExist(err)
	})
	if got := len(d.book().Entries); got != 0 {
		t.Errorf("got %d studies after Delete, want none", got)
	}
	d.Picture("deleted")
}

func (d *Desktop) badge(row string) string {
	d.t.Helper()
	return badgeIn(d.nodes(), row)
}

// nodes are the rows of the tree of Flow, and none while the tree is closed.
func (d *Desktop) nodes() []wire.BrowserNodeSpec {
	d.t.Helper()
	listed, err := d.Client().Browser().ListPanes()
	d.check("read the tree", err)
	for _, p := range listed.Panes {
		if p.ID == panels.TreePane {
			return p.Nodes
		}
	}
	return nil
}

// selectedRow is the ID of the row that the tree of Flow shows as selected, or "".
func (d *Desktop) selectedRow() string {
	d.t.Helper()
	return selectedIn(d.nodes())
}

func selectedIn(nodes []wire.BrowserNodeSpec) string {
	for _, node := range nodes {
		if node.Selected {
			return node.ID
		}
		if found := selectedIn(node.Children); found != "" {
			return found
		}
	}
	return ""
}

func badgeIn(nodes []wire.BrowserNodeSpec, row string) string {
	for _, n := range nodes {
		if n.ID == row {
			return n.BadgeText
		}
		if badge := badgeIn(n.Children, row); badge != "" {
			return badge
		}
	}
	return ""
}

func (d *Desktop) waitForBadge(want string) {
	d.t.Helper()
	d.waitForBadges(want, "SLIVE")
}

func (d *Desktop) waitForBadges(want string, studies ...string) {
	d.t.Helper()
	for _, id := range studies {
		d.WaitFor("the badge "+want+" of "+id, answerLimit, func() bool { return d.badge(panels.StudyRow(id)) == want })
	}
}

// addSolvedCopy gives the document a second study with the result of the first one. Only the
// first one stays selected.
func (d *Desktop) addSolvedCopy(id string) {
	d.t.Helper()
	entries := d.book().Entries
	second, run := entries[0], *entries[0].Run
	second.Study.ID, second.Study.Name = id, "Not selected"
	run.StudyDigest = second.Study.Digest()
	second.Run = &run
	d.store(append(entries, second)...)
}

func (d *Desktop) setPipeLength(expression string) {
	d.t.Helper()
	_, err := d.Client().Parameters().Set(wire.ParameterSetArgs{Name: PipeLength, Expression: expression})
	d.check("change the length of the pipe", err)
}

// solvedPipe opens the workbench on a study with a result that belongs to the part.
func (d *Desktop) solvedPipe() {
	d.t.Helper()
	entry := d.waterStudy(d.Pipe(10, 16, 100))
	snap, err := hostlink.New(d.line).ReadForStudy(entry.Study, entry.BodyKey)
	d.check("read the pipe", err)
	entry.Run = &studybook.RunSummary{StudyDigest: entry.Study.Digest(), Fingerprint: snap.Fingerprint(), Outcome: pipeline.Complete}
	d.store(entry)
	d.openFlow()
	d.waitForBadge("Complete")
}

// The value is the name, because each other one makes the result stale also without a change of
// the part.
func TestChangedPartAfterAnOwnSaveIsStale(t *testing.T) {
	d := Open(t)
	d.solvedPipe()
	d.setValue("name", "New name")
	d.WaitFor("the saved name", answerLimit, func() bool { return d.book().Entries[0].Study.Name == "New name" })
	time.Sleep(time.Second) // Flow reads the part again after its own save, and says "Checking"
	d.waitForBadge("Complete")
	d.setPipeLength("120 mm")
	d.waitForBadge("Stale")
	d.Picture("stale")
}
