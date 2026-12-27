// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"errors"
	"maps"
	"slices"
	"time"

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

const (
	// typingPause is the time without a key after which a value is complete. One value is thus
	// one undo step.
	typingPause = 400 * time.Millisecond
	failedSave  = "the value cannot be saved"
)

// typing is the edit of one control whose keys still come. A text that is not valid must not
// change the study, also when an earlier key made a valid one, so each key starts from the
// entry of the time before the first key.
type typing struct {
	book    *openBook
	study   string // ID
	control string
	before  studybook.Entry
	pause   *time.Timer
}

// stopPause does nothing for a pause that has ended.
func (t *typing) stopPause() {
	if t.pause != nil {
		t.pause.Stop()
	}
}

// replacedTexts has the controls whose value a choice replaces.
var replacedTexts = map[string][]string{"fluid": {"temperature", "density", "viscosity"}}

// edited takes a key of the user, or a choice. An event can be older than the last window, so
// the control must still be there.
func (s *studio) edited(control, text string) error {
	b := s.front
	if b == nil || !s.bench.changedByUser(control) {
		return nil
	}
	if control == panels.ControlRuntime {
		s.programs.choose(text)
		return errors.Join(s.flush(), s.show())
	}
	if control == panels.ControlValues {
		b.selectedValue = text
		return errors.Join(s.flush(), s.show())
	}
	entry, found := b.book.Find(b.selected)
	if !found {
		return nil
	}
	if panels.IsTyped(control) {
		return s.key(b, entry, control, text)
	}
	return s.choice(b, entry, control, text)
}

// choice saves at once, because the user makes it with one click.
func (s *studio) choice(b *openBook, entry *studybook.Entry, control, text string) error {
	if err := s.flush(); err != nil {
		return err
	}
	id := entry.Study.ID
	entry, found := b.book.Find(id) // the flush can read the studies again
	if !found {
		return nil
	}
	changed, err := panels.Apply(panels.Edit{
		StudyID: id, Control: control, Text: text, Openings: b.openingViews(*entry), FaceAxes: b.faceAxesFor(*entry), InsidePointM: s.shownInsidePoint(b, *entry),
	}, *entry, b.bodies)
	if err != nil {
		return errors.Join(err, s.show())
	}
	*entry = changed
	s.reprojectCachedForces(b, entry)
	for _, one := range replacedControls(control) {
		delete(b.texts[id], one)
	}
	return s.saveAndShow(b)
}

func replacedControls(control string) []string {
	if value, isKind := panels.ValueOfKind(control); isKind {
		return []string{value}
	}
	if pos, isDir := panels.PositionOfDirection(control); isDir {
		return []string{pos}
	}
	return replacedTexts[control]
}

// key shows nothing. The end of the pause does it.
func (s *studio) key(b *openBook, entry *studybook.Entry, control, text string) error {
	id := entry.Study.ID
	if t := s.typing; t != nil && (t.book != b || t.study != id || t.control != control) {
		if err := s.flush(); err != nil {
			return err
		}
		if entry, _ = b.book.Find(id); entry == nil {
			return s.show()
		}
	}
	if s.typing == nil {
		s.typing = &typing{book: b, study: id, control: control, before: *entry}
	}
	s.waitForMore(s.typing)
	b.keepText(id, control, text)
	// The error is not for the status bar. The view shows it at the control.
	*entry, _ = panels.Apply(panels.Edit{
		StudyID: id, Control: control, Text: text, Openings: b.openingViews(s.typing.before), FaceAxes: b.faceAxesFor(s.typing.before), InsidePointM: s.shownInsidePoint(b, s.typing.before),
	}, s.typing.before, b.bodies)
	return nil
}

func (s *studio) waitForMore(t *typing) {
	s.restart(&t.pause, typingPause, failedSave, func() error {
		if s.typing != t {
			return nil // a save came after the end of this pause
		}
		return s.endTyping()
	})
}

// restart begins a pause again, and does the work at its end. The end of the pause before it
// can wait in the mailbox already, and then does nothing.
func (s *studio) restart(running **time.Timer, length time.Duration, failure string, work func() error) {
	if *running != nil {
		(*running).Stop()
	}
	var pause *time.Timer
	ended := s.request(failure, func() error {
		if *running != pause {
			return nil
		}
		*running = nil
		return work()
	})
	pause = s.guard.After(length, "the end of a pause", func() { s.mail.post(ended) })
	*running = pause
}

// endTyping saves the value and shows what follows from it.
func (s *studio) endTyping() error {
	if s.typing == nil {
		return nil
	}
	return errors.Join(s.flush(), s.show())
}

// flush saves the value that the user types now. The studies in the document can be newer, for
// example when the user pressed undo directly after a key. The document wins then.
func (s *studio) flush() error {
	t := s.typing
	if t == nil {
		return nil
	}
	t.stopPause()
	s.typing = nil
	if err := s.readAgain(t.book); err != nil {
		return err
	}
	return s.save(t.book)
}

// dropTyping is for studies that are not there any more.
func (s *studio) dropTyping(b *openBook) {
	if s.typing != nil && s.typing.book == b {
		s.typing.stopPause()
		s.typing = nil
	}
}

func (b *openBook) keepText(study, control, text string) {
	if b.texts[study] == nil {
		b.texts[study] = map[string]string{}
	}
	b.texts[study][control] = text
}

// forgetTexts drops the texts of the conditions that the study does not have any more. Nobody
// could correct them.
func (b *openBook) forgetTexts(of study.Study) {
	maps.DeleteFunc(b.texts[of.ID], func(control, _ string) bool {
		id, isOfOne := panels.ConditionOf(control)
		return isOfOne && !slices.ContainsFunc(of.Conditions, func(c study.Condition) bool { return c.ID == id })
	})
}

// forgetViewTexts drops the texts of a removed view so stale entries cannot linger.
func (b *openBook) forgetViewTexts(studyID, viewID string) {
	maps.DeleteFunc(b.texts[studyID], func(control, _ string) bool {
		id, isView := panels.ViewOf(control)
		return isView && id == viewID
	})
}

// sortTexts divides the texts of the user into those that are in the study and those that the
// user must correct.
func (b *openBook) sortTexts(e studybook.Entry) (typed, drafts map[string]string) {
	typed, drafts = map[string]string{}, map[string]string{}
	openings, axes := b.openingViews(e), b.faceAxesFor(e)
	for control, text := range b.texts[e.Study.ID] {
		if _, err := panels.Apply(panels.Edit{StudyID: e.Study.ID, Control: control, Text: text, Openings: openings, FaceAxes: axes}, e, b.bodies); err != nil {
			drafts[control] = text
			continue
		}
		typed[control] = text
	}
	return typed, drafts
}

// readyToSolve gives the first reason against a run of the selected study, and the row where
// the user repairs it. The reason is "" for a study that is ready.
func (s *studio) readyToSolve() (row, reason string) {
	if s.front == nil {
		return panels.RootRow, sayNoPart
	}
	v := s.view()
	i := slices.IndexFunc(v.Studies, func(one panels.StudyView) bool { return one.Entry.Study.ID == v.Selected })
	if i < 0 {
		return panels.RootRow, sayNoStudy
	}
	row, reason, _ = panels.FirstMissing(v.Studies[i])
	return row, reason
}
