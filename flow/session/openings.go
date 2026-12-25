// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"cmp"
	"errors"
	"reflect"
	"slices"
	"time"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

const (
	sayTaken  = "This opening has a condition already. Select it in the tree to change it."
	sayIsWall = "This face has a condition for a wall. A face cannot be a wall and an opening."

	mmPerMetre = 1000
)

// openingTool is the task panel for a new opening and its pick in the view. The study changes
// only when the user accepts the panel.
type openingTool struct {
	book    *openBook
	study   string // ID
	draft   panels.OpeningDraft
	face    string             // the clicked face, or ""
	found   []domain.Candidate // the places of draft.Loops, see setPlaces
	refusal string             // why the last click gave no place, or "", see setPlaces
	isNew   bool               // no place of this face is selected yet
	reads   int                // the number of the last reading of a face
	domain  study.DomainKind   // of the study at the last reading of a face
	shown   bool               // the panel can be in the desktop
	picking bool               // the pick can be active
	pause   *time.Timer        // nil when no key waits for the panel
	sent    wire.TaskPanelSpec // what the host has, or empty when that is not known
}

func (s *studio) addInlet() error  { return s.startOpening(true) }
func (s *studio) addOutlet() error { return s.startOpening(false) }

// startOpening replaces an open tool, and keeps its panel and its pick in the desktop.
func (s *studio) startOpening(inlet bool) error {
	b, entry, err := s.chosen()
	if entry == nil || err != nil {
		return err
	}
	t := &openingTool{book: b, study: entry.Study.ID, draft: panels.NewOpeningDraft(inlet)}
	if before := s.opening; before != nil {
		before.stopPause()
		t.shown, t.picking = before.shown, before.picking
	}
	s.opening = t
	if err := errors.Join(s.show(), s.beginPick(t)); err != nil {
		return errors.Join(err, s.endOpening())
	}
	return nil
}

// studyOf is false when the tool has lost its study: a different study or document is
// selected, the study is not there any more, or the workbench is closed.
func (s *studio) studyOf(t *openingTool) (*studybook.Entry, bool) {
	b := t.book
	if !s.bench.inside || s.front != b || b.locked != "" || b.selected != t.study {
		return nil, false
	}
	return b.book.Find(t.study)
}

// showOpening makes the draft, and then the panel, agree with the tool and the study. Only the
// panel waits for the end of the typing, because a new one could overwrite the next key. The
// marks come from the draft at once.
func (s *studio) showOpening() error {
	t := s.opening
	if t == nil {
		return nil
	}
	entry, open := s.studyOf(t)
	if !open {
		return s.endOpening()
	}
	s.judge(t, entry.Study)
	if t.pause != nil {
		return nil
	}
	return s.sendOpening(t, panels.OpeningPanel(t.draft))
}

func (s *studio) sendOpening(t *openingTool, panel wire.TaskPanelSpec) error {
	if t.shown && reflect.DeepEqual(panel, t.sent) {
		return nil
	}
	taskPanels := s.bench.link.Client().TaskPanels()
	send := taskPanels.Show
	if t.shown {
		send = taskPanels.Update
	}
	_, err := send(panel)
	t.shown, t.sent = t.shown || wasSent(err), wire.TaskPanelSpec{}
	if err == nil {
		t.sent = panel
	}
	return err
}

// setPlaces is the only function that changes the places of the face. The list in the draft and
// the places that it shows thus always have the same length and order.
func (t *openingTool) setPlaces(found []domain.Candidate, refusal string) {
	t.found, t.refusal = found, refusal
	t.draft.FaceKey, t.draft.Loops = "", nil
	for _, c := range found {
		center, _ := domain.LidAxis(c.Lid)
		t.draft.FaceKey = t.face
		t.draft.Loops = append(t.draft.Loops, panels.LoopChoice{DiameterMM: c.DiameterM * mmPerMetre, Center: center})
	}
	t.draft.Selected = min(t.draft.Selected, max(len(found)-1, 0))
}

// judge reads the face again when the study has a different domain than at the last reading,
// because the domain decides what an opening of a face is.
func (s *studio) judge(t *openingTool, of study.Study) {
	if t.face != "" && t.domain != of.Domain {
		t.isNew = true
		t.setPlaces(nil, sayReading)
		s.readFace(t)
	}
	t.judge(of)
}

// judge compares the places of the face with the study.
func (t *openingTool) judge(of study.Study) {
	for i, c := range t.found {
		t.draft.Loops[i].Fault, t.draft.Loops[i].WholeFace = faultOf(c, of), of.IsWholeFace(c.Opening)
	}
	if t.isNew && len(t.found) != 0 {
		t.draft.Selected = max(slices.IndexFunc(t.draft.Loops, func(l panels.LoopChoice) bool { return l.Fault == "" }), 0)
		t.isNew = false
	}
	t.draft.Problem = cmp.Or(t.refusal, panels.OpeningProblem(t.draft))
}

func faultOf(c domain.Candidate, of study.Study) string {
	if c.Fault != nil {
		return c.Fault.Error()
	}
	for _, o := range of.Openings {
		if _, taken := conditionOn(of, o.Patch); taken && o.FaceKey == c.Opening.FaceKey && o.Loop == c.Opening.Loop {
			return sayTaken
		}
	}
	for _, f := range of.Faces {
		if _, isWall := conditionOn(of, f.Patch); isWall && f.FaceKey == c.Opening.FaceKey && of.IsWholeFace(c.Opening) {
			return sayIsWall
		}
	}
	return ""
}

func conditionOn(s study.Study, patch study.PatchID) (study.Condition, bool) {
	i := slices.IndexFunc(s.Conditions, func(c study.Condition) bool { return c.Patch == patch })
	if i < 0 {
		return study.Condition{}, false
	}
	return s.Conditions[i], true
}

// draftEdited takes a key or a choice in the panel. The host now has a text there that Flow did
// not send.
func (s *studio) draftEdited(control, text string) error {
	t := s.opening
	if t == nil {
		return nil
	}
	t.draft, t.sent = panels.EditOpening(t.draft, control, text), wire.TaskPanelSpec{}
	if control == panels.ControlOpeningValue {
		s.restart(&t.pause, typingPause, failedOpeningUI, s.show)
		return nil
	}
	return s.show()
}

func (t *openingTool) stopPause() {
	if t.pause != nil {
		t.pause.Stop()
		t.pause = nil
	}
}

// panelClosed comes after OK, and after Cancel or the button of the title. The host has
// removed the panel.
func (s *studio) panelClosed(accepted bool) error {
	t := s.opening
	if t == nil {
		return nil
	}
	t.stopPause()
	t.shown = false
	if accepted {
		return s.acceptOpening(t)
	}
	return errors.Join(s.endOpening(), s.show())
}

// acceptOpening makes one edit of the document. The study or the last text can be newer than
// the button, so Flow reads the studies again, and a draft with a problem opens the panel again.
func (s *studio) acceptOpening(t *openingTool) error {
	if err := errors.Join(s.flush(), s.readAgain(t.book)); err != nil {
		return errors.Join(err, s.show())
	}
	entry, open := s.studyOf(t)
	if !open {
		return s.show()
	}
	if s.judge(t, entry.Study); t.draft.Problem != "" {
		return s.show()
	}
	patch := t.addTo(&entry.Study)
	if r := t.book.readings[t.study]; r.lids != nil {
		r.lids[patch] = t.found[t.draft.Selected].Lid // until the next reading ends
	}
	t.book.row = panels.OpeningRow(t.study, patch)
	return errors.Join(s.endOpening(), s.saveAndShow(t.book))
}

// addTo adds the opening, its witness, and its condition. A face that is an opening as a whole
// is no wall any more.
func (t *openingTool) addTo(s *study.Study) study.PatchID {
	place := t.found[t.draft.Selected].Opening
	patch := s.AddOpening(place.FaceKey, place.Loop)
	s.SetWitness(patch, *place.Witness)
	if s.IsWholeFace(place) {
		s.Faces = slices.DeleteFunc(s.Faces, func(f study.PatchBinding) bool { return f.FaceKey == place.FaceKey })
	}
	s.Conditions = append(s.Conditions, study.Condition{ID: freeConditionID(*s, patch), Kind: t.draft.Kind, Patch: patch, Value: t.draft.Value})
	return patch
}

// freeConditionID comes from the patch, whose ID the study never uses again. A study of a
// different program can have a condition with this ID.
func freeConditionID(s study.Study, patch study.PatchID) string {
	id := "C-" + string(patch)
	for slices.ContainsFunc(s.Conditions, func(c study.Condition) bool { return c.ID == id }) {
		id += "x"
	}
	return id
}

// endOpening removes the panel and the pick. The view changes with the next show.
func (s *studio) endOpening() error {
	t := s.opening
	if t == nil {
		return nil
	}
	s.opening = nil
	t.stopPause()
	s.endPick(t)
	if !t.shown {
		return nil
	}
	_, err := s.bench.link.Client().TaskPanels().Close(panels.OpeningTaskPanel)
	return err
}
