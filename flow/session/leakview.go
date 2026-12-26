// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"errors"
	"maps"
	"strings"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/studybook"
)

const (
	failedLeakView = "the leak path cannot be shown"
	sayNoLeakFiles = "The leak path of the last run is not on this computer. Solve again to see the leak."
)

var errNoLeakOnDisk = errors.New("no matching leak report on disk")

// leakView tracks the leak path graphic for one leaking study.
type leakView struct {
	key     runKey
	run     studybook.RunSummary
	loading bool
	failed  bool
	content drawing
}

func isLeakSummary(run studybook.RunSummary) bool {
	return run.Outcome == pipeline.Failed && strings.HasPrefix(run.Reason, "leak")
}

func (s *studio) openLeak(key runKey, summary studybook.RunSummary) {
	delete(s.clearedLeaks, key)
	if !isLeakSummary(summary) {
		s.endLeakViewOf(key)
		return
	}
	if s.entryInFront(key) == nil {
		return
	}
	s.startLeakLoad(key, summary)
}

func (s *studio) startLeakLoad(key runKey, run studybook.RunSummary) {
	v := &leakView{key: key, run: run, loading: true}
	s.leakView = v
	storeRoot := s.deps.StoreRoot
	s.aside("the leak path in the view", func() func() {
		graphics, err := loadLeakPath(storeRoot, key.study, run)
		return s.request(failedLeakView, func() error { return s.leakLoaded(v, graphics, err) })
	})
}

func loadLeakPath(storeRoot func() (string, error), studyID string, run studybook.RunSummary) (wire.SetClientGraphicsArgs, error) {
	root, err := storeRoot()
	if err != nil {
		return wire.SetClientGraphicsArgs{}, err
	}
	report, found, err := pipeline.LastReport(root, studyID)
	if err != nil {
		return wire.SetClientGraphicsArgs{}, err
	}
	if !matchesLeakReport(found, report, run) {
		return wire.SetClientGraphicsArgs{}, errNoLeakOnDisk
	}
	path, err := pipeline.FindLeakPath(root, studyID)
	if err != nil {
		return wire.SetClientGraphicsArgs{}, err
	}
	return picture.Leak(path), nil
}

func matchesLeakReport(found bool, report pipeline.Report, run studybook.RunSummary) bool {
	if !found {
		return false
	}
	if run.Fingerprint != "" && report.Fingerprint != run.Fingerprint {
		return false
	}
	return run.StudyDigest == "" || report.StudyDigest == run.StudyDigest
}

func (s *studio) leakLoaded(v *leakView, graphics wire.SetClientGraphicsArgs, err error) error {
	if s.leakView != v {
		return nil
	}
	v.loading = false
	if err == nil {
		v.content = drawing{graphics: graphics}
		s.request(failedShow, s.show)()
		return nil
	}
	v.failed, v.content = true, drawing{}
	s.request(failedShow, s.show)()
	if errors.Is(err, errNoLeakOnDisk) {
		return s.bench.say(sayNoLeakFiles)
	}
	return err
}

func (s *studio) endLeakView() {
	s.leakView = nil
}

func (s *studio) endLeakViewOf(key runKey) {
	if s.leakView != nil && s.leakView.key == key {
		s.leakView = nil
	}
}

func (s *studio) clearLeakOf(key runKey, run *studybook.RunSummary) {
	s.endLeakViewOf(key)
	if run == nil || !isLeakSummary(*run) {
		return
	}
	if s.clearedLeaks == nil {
		s.clearedLeaks = map[runKey]studybook.RunSummary{}
	}
	s.clearedLeaks[key] = *run
}

func (s *studio) isLeakCleared(key runKey, run studybook.RunSummary) bool {
	cleared, ok := s.clearedLeaks[key]
	return ok && sameRun(cleared, run)
}

func (s *studio) forgetLeakOf(document uint64) {
	if s.leakView != nil && s.leakView.key.document == document {
		s.leakView = nil
	}
	maps.DeleteFunc(s.clearedLeaks, func(k runKey, _ studybook.RunSummary) bool { return k.document == document })
}

// reviewLeakView keeps the leak path in sync with the selected study and its last run.
func (s *studio) reviewLeakView() {
	if s.front == nil || !s.bench.inside {
		s.endLeakView()
		return
	}
	entry, found := s.front.book.Find(s.front.selected)
	if !found {
		s.endLeakView()
		return
	}
	key := s.front.keyOf(entry.Study.ID)
	last := s.front.lastRun(*entry)
	if last == nil || !isLeakSummary(*last) || s.runs.busy(key) != nil || s.isLeakCleared(key, *last) {
		s.endLeakView()
		return
	}
	if s.leakView != nil && s.leakView.key == key && sameRun(s.leakView.run, *last) {
		return
	}
	s.startLeakLoad(key, *last)
}

func (s *studio) showLeakPicture() error {
	var content drawing
	if s.leakView != nil {
		content = s.leakView.content
	}
	return s.bench.leak.show(s.bench.link, s.front.document.ID, content)
}
