// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"fmt"
	"slices"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/studybook"
)

const (
	answerDelete = "Delete"
	answerKeep   = "Keep"

	sayNothingDeleted = "Flow deleted nothing, because the study is not in front any more."
	failedResults     = "the study is deleted, but the results stay on this computer"
)

// promptAction handles the user's answer to one confirmation prompt.
type promptAction struct {
	failure string
	handle  func(answer string) error
}

// deletion is the wish of the user to delete a study, with what it would remove.
type deletion struct {
	document uint64
	study    string // ID
	name     string
	size     string // of the case folder, or "" when it is not known
	stored   bool   // the study can have a case folder
	hasRun   bool
	runs     bool // a run of the study goes on, or waits
}

// deleteStudy looks for results first, because no undo brings them back.
func (s *studio) deleteStudy() error {
	b, entry, err := s.chosen()
	if entry == nil || err != nil {
		return err
	}
	wish := deletion{document: b.document.ID, study: entry.Study.ID, name: entry.Study.Name, hasRun: entry.Run != nil}
	wish.runs = s.runs.busy(b.keyOf(entry.Study.ID)) != nil
	storeRoot := s.deps.StoreRoot
	s.aside("the size of a case", func() func() {
		measured := wish.measured(storeRoot)
		return s.request(failedDelete, func() error { return s.askOrDelete(measured) })
	})
	return nil
}

// measured runs in a worker, because a case has many files.
func (d deletion) measured(storeRoot func() (string, error)) deletion {
	root, err := storeRoot()
	if err != nil {
		d.stored = d.hasRun
		return d
	}
	bytes, found, err := pipeline.CaseSize(root, d.study)
	d.stored = found || err != nil
	if found {
		d.size = sizeText(bytes)
	}
	return d
}

// sizeText uses the units of a file manager: 1 MB has 1000 kB.
func sizeText(bytes int64) string {
	megabytes := float64(bytes) / 1e6
	switch {
	case megabytes < 0.1:
		return "less than 0.1 MB"
	case megabytes < 1000:
		return fmt.Sprintf("%.1f MB", megabytes)
	}
	return fmt.Sprintf("%.1f GB", megabytes/1000)
}

func (s *studio) askOrDelete(d deletion) error {
	if !d.stored && !d.hasRun && !d.runs {
		return s.remove(d)
	}
	id := fmt.Sprintf("flow.delete/%d/%s", d.document, d.study)
	s.questions[id] = promptAction{
		failure: failedDelete,
		handle: func(answer string) error {
			if answer != answerDelete {
				return nil
			}
			return s.remove(d)
		},
	}
	_, err := s.bench.link.Client().Messages().ShowPrompt(wire.ShowPromptArgs{
		ID: id, Message: d.question(), Buttons: []string{answerDelete, answerKeep}, Default: 1,
	})
	return err
}

func (d deletion) question() string {
	size := ""
	if d.size != "" {
		size = fmt.Sprintf(" The results use %s on this computer.", d.size)
	}
	if d.runs {
		size += " Its run stops."
	}
	return fmt.Sprintf("Delete %q and its results?%s You cannot get the results back.", d.name, size)
}

// handlePrompt routes a prompt answer and ignores prompts of other add-ins or closed questions.
func (s *studio) handlePrompt(question, answer string) {
	action, asked := s.questions[question]
	delete(s.questions, question)
	if !asked {
		return
	}
	s.request(action.failure, func() error { return action.handle(answer) })()
}

// remove deletes the study first: when the document refuses it, the results stay.
func (s *studio) remove(d deletion) error {
	b := s.front
	if b == nil || b.document.ID != d.document {
		return s.bench.say(sayNothingDeleted)
	}
	place := slices.IndexFunc(b.book.Entries, func(e studybook.Entry) bool { return e.Study.ID == d.study })
	if place < 0 {
		return s.bench.say(sayNothingDeleted)
	}
	if err := b.book.Remove(d.study); err != nil {
		return err
	}
	b.selectNear(place)
	ended := s.abandon(b.keyOf(d.study))
	if err := s.saveAndShow(b); err != nil || !d.stored && !ended {
		return err
	}
	s.removeResults(d.study)
	return nil
}

func (s *studio) removeResults(studyID string) {
	storeRoot := s.deps.StoreRoot
	s.aside("the removal of a case", func() func() {
		err := removeCase(storeRoot, studyID)
		if err == nil {
			return nil
		}
		return s.request(failedResults, func() error { return err })
	})
}

func removeCase(storeRoot func() (string, error), studyID string) error {
	store, err := openStore(storeRoot)
	if err != nil {
		return err
	}
	return store.RemoveCase(studyID)
}
