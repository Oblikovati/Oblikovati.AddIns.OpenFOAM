// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"context"
	"errors"
	"time"

	"oblikovati.org/flow/flow/guard"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/studybook"
)

// The messages about a request that has nothing to work on.
const (
	sayNoPart    = "Open a part to use Flow."
	sayNoStudy   = "Select a study in the tree."
	sayNoOpening = "Select an opening in the tree."
)

// studio has the studies of the open documents, and shows those of the part in front on the
// workbench. Only the goroutine of the mailbox uses it.
type studio struct {
	deps      Deps
	mail      *mailbox
	guard     *guard.Guard
	running   context.Context
	bench     *workbench
	books     map[uint64]*openBook // for each document that was in front
	front     *openBook            // nil when no part is in front, or the workbench is closed
	typing    *typing              // nil when no key waits for a save
	partPause *time.Timer          // nil when the part did not change a short time ago
	reading   bool                 // a worker reads the geometry
	programs  programs
	questions map[string]deletion // the open questions to the user
}

// aside does slow work in a worker. The worker gives the work that brings its result to the
// goroutine of the mailbox, or nil. It must not use the studio.
func (s *studio) aside(task string, work func() func()) {
	ended := s.mail.expect()
	s.guard.Go(task, func() {
		defer ended()
		if then := work(); then != nil {
			s.mail.post(then)
		}
	})
}

// open enters the workbench with a part. In an open workbench it shows closed surfaces again,
// also with a different document in front.
func (s *studio) open() error {
	if err := s.look(); err != nil {
		return err
	}
	if s.front == nil && !s.bench.inside {
		return s.bench.say(sayNoPart)
	}
	if err := s.bench.open(s.view()); err != nil {
		return err
	}
	s.searchPrograms()
	return s.show()
}

func (s *studio) finish() error {
	saveErr := s.flush()
	err := s.bench.finish()
	s.leave()
	return errors.Join(saveErr, err)
}

// leave forgets the document in front of a closed workbench. The next open reads it again.
func (s *studio) leave() {
	if !s.bench.inside {
		s.front = nil
	}
}

func (s *studio) follow(told string) error {
	entered, err := s.bench.follow(told)
	if err == nil && entered {
		return s.open()
	}
	if !s.bench.inside {
		err = errors.Join(err, s.flush())
	}
	s.leave()
	return err
}

// show waits for the end of the typing, because a new window could overwrite the next key.
func (s *studio) show() error {
	if s.typing != nil {
		return nil
	}
	s.measure()
	return s.bench.show(s.view())
}

// selectRow is a click in the tree, which also shows a closed inspector again.
func (s *studio) selectRow(row string) error {
	err := s.flush()
	s.bench.reopenInspector()
	s.choose(row)
	return errors.Join(err, s.show())
}

// choose selects a row. A row of an earlier tree can name a study that is not there any more.
func (s *studio) choose(row string) {
	if s.front != nil {
		s.front.choose(row)
	}
}

func (s *studio) view() panels.View {
	v := panels.View{
		Row: panels.RootRow, Runtimes: s.programs.labels(), Runtime: s.programs.chosen,
		Searching: s.programs.searching, Problem: s.programs.problem,
	}
	b := s.front
	if b == nil {
		return v
	}
	v.Document, v.ReadOnly, v.Selected, v.Row, v.Bodies = b.document.Name, b.locked, b.selected, b.row, b.bodies
	for _, e := range b.book.Entries {
		v.Studies = append(v.Studies, b.studyView(e))
	}
	return v
}

func (b *openBook) studyView(e studybook.Entry) panels.StudyView {
	shown := panels.StudyView{Entry: e, Findings: b.findings(e), Freshness: b.freshness(e)}
	shown.Typed, shown.Drafts = b.sortTexts(e)
	for _, o := range e.Study.Openings {
		shown.Openings = append(shown.Openings, b.openingView(e, o.Patch))
	}
	if r, known := b.readingFor(e); known {
		shown.EstimatedCells = r.cells(e.Study)
	}
	return shown
}
