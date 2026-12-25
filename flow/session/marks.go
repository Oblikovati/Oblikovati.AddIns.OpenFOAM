// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"errors"
	"maps"
	"reflect"
	"slices"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/hostlink"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

const (
	// selectionOutline is the highlight set with the faces of the selected row.
	selectionOutline = "flow.selection"
	outlineColor     = "#38bdf8" // the blue of a selection in the design system
)

// drawings is what Flow has in the view of the desktop. The marks belong to a document, and the
// host changes only those of the document in front. The outline belongs to the window.
type drawings struct {
	marked   map[uint64]wire.SetClientGraphicsArgs // for each document that can have marks; empty when they are not known
	outlined []string                              // the references of the faces
	outline  bool                                  // the set can be in the window
}

// showDrawings makes the view agree with the selected study and the selected row.
func (s *studio) showDrawings() error {
	if !s.bench.inside {
		return nil
	}
	outlineErr := s.bench.showOutline(s.selectedFaces())
	if s.front == nil {
		return outlineErr
	}
	return errors.Join(outlineErr, s.bench.showMarks(s.front.document.ID, s.marks()))
}

func (s *studio) marks() wire.SetClientGraphicsArgs {
	var arrows []picture.Arrow
	var lids []domain.Face
	if entry, found := s.front.book.Find(s.front.selected); found {
		arrows, lids = s.front.marksOf(*entry)
	}
	if lid, arrow, found := s.draftMark(); found {
		arrows, lids = append(arrows, arrow), append(lids, lid)
	}
	return picture.Marks(arrows, lids)
}

// marksOf leaves out an opening whose lid is not known, or not there any more.
func (b *openBook) marksOf(e studybook.Entry) (arrows []picture.Arrow, lids []domain.Face) {
	r, known := b.readingFor(e)
	if !known {
		return nil, nil
	}
	for _, o := range e.Study.Openings {
		lid, measured := r.lids[o.Patch]
		if !measured {
			continue
		}
		lids = append(lids, lid)
		if c, found := conditionOn(e.Study, o.Patch); found {
			arrows = append(arrows, picture.ArrowAt(lid, c.Kind != study.ConditionPressureOutlet, panels.ValueText(c.Value)))
		}
	}
	return arrows, lids
}

// draftMark shows the place that the user selects now, but not one that cannot be an opening.
// An opening with a condition has its own mark already. There is no label before the value is
// correct.
func (s *studio) draftMark() (lid domain.Face, arrow picture.Arrow, found bool) {
	t := s.opening
	if t == nil || t.draft.Selected >= len(t.draft.Loops) || t.draft.Loops[t.draft.Selected].Fault != "" {
		return domain.Face{}, picture.Arrow{}, false
	}
	label := ""
	if panels.OpeningProblem(t.draft) == "" {
		label = panels.ValueText(t.draft.Value)
	}
	lid = t.found[t.draft.Selected].Lid
	return lid, picture.ArrowAt(lid, t.draft.Inlet, label), true
}

// selectedFaces gives the faces of the selected row as references.
func (s *studio) selectedFaces() []string {
	if s.front == nil {
		return nil
	}
	entry, found := s.front.book.Find(s.front.selected)
	if !found {
		return nil
	}
	r, known := s.front.readingFor(*entry)
	if !known {
		return nil
	}
	var references []string
	for _, key := range r.facesOfRow(s.front.row, entry.Study) {
		references = append(references, hostlink.FaceReference(key))
	}
	return references
}

// facesOfRow gives the face of an opening, or all walls without a condition. The other rows
// have no face.
func (r reading) facesOfRow(row string, s study.Study) []string {
	if row == panels.WallsRow(s.ID) {
		return r.defaultWalls(s)
	}
	for _, o := range s.Openings {
		if row == panels.OpeningRow(s.ID, o.Patch) && r.faces[o.FaceKey] {
			return []string{o.FaceKey}
		}
	}
	return nil
}

// defaultWalls are the faces without a condition that are not an opening as a whole.
func (r reading) defaultWalls(s study.Study) []string {
	walls := maps.Clone(r.faces)
	for _, o := range s.Openings {
		if s.IsWholeFace(o) {
			delete(walls, o.FaceKey)
		}
	}
	for _, f := range s.Faces {
		if _, found := conditionOn(s, f.Patch); found {
			delete(walls, f.FaceKey)
		}
	}
	return slices.Sorted(maps.Keys(walls))
}

// showMarks sends only a difference.
func (w *workbench) showMarks(document uint64, marks wire.SetClientGraphicsArgs) error {
	before, drawn := w.marked[document]
	if len(marks.Nodes) == 0 && drawn {
		return w.hideMarks()
	}
	if len(marks.Nodes) == 0 || drawn && reflect.DeepEqual(before, marks) {
		return nil
	}
	return w.sendMarks(document, marks)
}

// sendMarks looks after the call which document is in front, because the user can change it
// while the marks are on their way. They are then in the wrong document and go away. The
// event of the change draws the correct marks.
func (w *workbench) sendMarks(document uint64, marks wire.SetClientGraphicsArgs) error {
	_, err := w.link.Client().Graphics().Set(marks)
	if !wasSent(err) {
		return err
	}
	front, found, frontErr := w.link.ActiveDocument()
	if w.marked == nil {
		w.marked = map[uint64]wire.SetClientGraphicsArgs{}
	}
	w.marked[document] = wire.SetClientGraphicsArgs{}
	if found {
		w.marked[front.ID] = wire.SetClientGraphicsArgs{}
	}
	if err = errors.Join(err, frontErr); err != nil {
		return err
	}
	if front.ID != document {
		return w.hideMarks()
	}
	w.marked[document] = marks
	return nil
}

// hideMarks removes the marks of the document in front. Those of a document behind it go when
// it comes to the front, because the host has no call for them.
func (w *workbench) hideMarks() error {
	if len(w.marked) == 0 {
		return nil
	}
	front, found, err := w.link.ActiveDocument()
	if err != nil || !found {
		return err
	}
	if _, drawn := w.marked[front.ID]; !drawn {
		return nil
	}
	if err := w.link.Client().Graphics().Delete(picture.MarksClient); err != nil {
		return err
	}
	delete(w.marked, front.ID)
	return nil
}

func (w *workbench) showOutline(faces []string) error {
	if slices.Equal(faces, w.outlined) {
		return nil
	}
	if err := w.dropOutline(); err != nil || len(faces) == 0 {
		return err
	}
	model := w.link.Client().Model()
	_, err := model.CreateHighlightSet(selectionOutline, outlineColor)
	w.outline = wasSent(err)
	if err != nil {
		return err
	}
	if _, err := model.AddHighlightItems(selectionOutline, faces); err != nil {
		return err
	}
	w.outlined = faces
	return nil
}

// dropOutline reads the list first, because the host refuses the end of an unknown set. A set
// of an earlier session can be there, and the host would refuse a second one with its name.
func (w *workbench) dropOutline() error {
	w.outlined = nil
	model := w.link.Client().Model()
	listed, err := model.HighlightSets()
	if err != nil {
		return err
	}
	if slices.ContainsFunc(listed.Sets, func(h wire.HighlightSetInfo) bool { return h.Name == selectionOutline }) {
		_, err = model.DeleteHighlightSet(selectionOutline)
	}
	w.outline = w.outline && err != nil
	return err
}

// clearDrawings is for the end of the workbench.
func (w *workbench) clearDrawings() error {
	var outlineErr error
	if w.outline {
		outlineErr = w.dropOutline()
	}
	return errors.Join(outlineErr, w.hideMarks())
}
