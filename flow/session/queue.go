// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"context"
	"errors"
	"maps"
	"slices"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/hostlink"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

const (
	failedSolve = "the run cannot start"
	failedStop  = "the run cannot stop"
	failedQueue = "the run queue cannot change"

	sayRunsNow        = "This study runs now. You can stop it."
	sayWaitsNow       = "The run of this study waits for its start."
	sayStopsNow       = "The run of this study stops now. Wait for its end."
	sayNoRun          = "No run of this study goes on."
	sayNotWaiting     = "This study does not wait in the run queue."
	sayNoOther        = "No run of a closed document goes on."
	sayPartBehind     = "The part was not in front any more, so the run did not start. Go to the part and solve again."
	saySearching      = "Flow looks for OpenFOAM on this computer. Try again in a moment."
	sayNoProgram      = "No OpenFOAM is on this computer. Install it, then open Flow again."
	sayCannotContinue = "This study cannot continue from the last result. Solve from the start."
)

// runKey names the runs of one study. Two documents can have a study with the same ID, for
// example after a copy of the file.
type runKey struct {
	document uint64
	study    string
}

type runPhase int

const (
	runWaits runPhase = iota
	runGoes
	runStops // the user stopped it, and the solver writes its last results
	runEnded
)

// flowRun is one Solve of the user, with the study, the part, and the program of that moment.
// Later changes of the document thus have no effect on it.
type flowRun struct {
	key             runKey
	entry           studybook.Entry // shares no memory with the book
	of              basis
	program         foamrun.Runtime
	facets          *runFacets // nil until a worker read them
	phase           runPhase
	confirmedMemory bool
	continueRun     bool
	cancel          context.CancelFunc // nil before the start
	live            *liveSurface
	progress
}

// runFacets is the part at the time of the Solve.
type runFacets struct {
	snapshot domain.Snapshot
	reading  reading
	cores    int
	availMem int64
	hasAvail bool
}

// runQueue has the runs of all documents. One run goes at a time, because each one uses almost
// all cores of the computer.
type runQueue struct {
	current *flowRun // nil while none goes on
	waiting []*flowRun
	last    map[runKey]*flowRun // the newest one of each study, for the monitor
}

func (q *runQueue) add(r *flowRun) {
	q.waiting = append(q.waiting, r)
	if q.last == nil {
		q.last = map[runKey]*flowRun{}
	}
	q.last[r.key] = r
}

// drop removes a run that waits. It is false for one that does not wait any more.
func (q *runQueue) drop(r *flowRun) bool {
	i := slices.Index(q.waiting, r)
	if i < 0 {
		return false
	}
	q.waiting = slices.Delete(q.waiting, i, i+1)
	r.phase = runEnded
	if q.last[r.key] == r {
		delete(q.last, r.key)
	}
	return true
}

// waitingRun returns the waiting run for key, or nil when key is not in the waiting queue.
func (q *runQueue) waitingRun(key runKey) *flowRun {
	i := slices.IndexFunc(q.waiting, func(r *flowRun) bool { return r.key == key })
	if i < 0 {
		return nil
	}
	return q.waiting[i]
}

func (q *runQueue) moveUp(key runKey) bool   { return q.move(key, -1) }
func (q *runQueue) moveDown(key runKey) bool { return q.move(key, 1) }

func (q *runQueue) move(key runKey, step int) bool {
	i := slices.IndexFunc(q.waiting, func(r *flowRun) bool { return r.key == key })
	if i < 0 {
		return false
	}
	j := q.neighbor(i, key.document, step)
	if j < 0 {
		return false
	}
	q.waiting[i], q.waiting[j] = q.waiting[j], q.waiting[i]
	return true
}

func (q *runQueue) neighbor(from int, document uint64, step int) int {
	for j := from + step; j >= 0 && j < len(q.waiting); j += step {
		if q.waiting[j].key.document == document {
			return j
		}
	}
	return -1
}

// busy gives the run of a study that waits or goes on, or nil. It also knows a run whose
// document was closed.
func (q *runQueue) busy(key runKey) *flowRun {
	if q.current != nil && q.current.key == key {
		return q.current
	}
	return q.waitingRun(key)
}

// forget is for a closed document. Its runs go on to their end.
func (q *runQueue) forget(document uint64) {
	maps.DeleteFunc(q.last, func(key runKey, _ *flowRun) bool { return key.document == document })
}

func (r *flowRun) stateText() string {
	return map[runPhase]string{runWaits: sayWaitsNow, runGoes: sayRunsNow, runStops: sayStopsNow, runEnded: sayNoRun}[r.phase]
}

// solve starts the selected study, or leads the user to the first thing that is missing.
func (s *studio) solve() error {
	b, entry, program, err := s.prepareRunStart()
	if program == nil || err != nil {
		return err
	}
	return s.checkMemoryAndEnqueue(b, *entry, program)
}

// continueRun resumes the last run of the selected study without re-meshing.
func (s *studio) continueRun() error {
	b, entry, program, err := s.prepareRunStart()
	if program == nil || err != nil {
		return err
	}
	if !s.canContinue(b, *entry) {
		return s.bench.say(sayCannotContinue)
	}
	return s.enqueueRun(b, *entry, program, true, true)
}

func (s *studio) prepareRunStart() (*openBook, *studybook.Entry, foamrun.Runtime, error) {
	b, entry, err := s.chosen()
	if entry == nil || err != nil {
		return nil, nil, nil, err
	}
	if r := s.runs.busy(b.keyOf(entry.Study.ID)); r != nil {
		return nil, nil, nil, s.bench.say(r.stateText())
	}
	if row, reason := s.readyToSolve(); reason != "" {
		b.choose(row)
		return nil, nil, nil, errors.Join(s.bench.say(reason), s.show())
	}
	program, reason := s.programs.toRun()
	if reason != "" {
		return nil, nil, nil, s.bench.say(reason)
	}
	return b, entry, program, nil
}

func (b *openBook) keyOf(studyID string) runKey { return runKey{b.document.ID, studyID} }

func (s *studio) enqueue(b *openBook, entry studybook.Entry, program foamrun.Runtime, confirmedMemory bool) error {
	return s.enqueueRun(b, entry, program, confirmedMemory, false)
}

func (s *studio) enqueueRun(b *openBook, entry studybook.Entry, program foamrun.Runtime, confirmedMemory, continueRun bool) error {
	r := &flowRun{key: b.keyOf(entry.Study.ID), entry: entry, of: b.basisOf(entry), program: program, confirmedMemory: confirmedMemory, continueRun: continueRun}
	var err error
	if r.entry.Study, err = ownCopy(entry.Study); err != nil {
		return err
	}
	s.endSampleOf(r.key)
	s.endMeshViewOf(r.key)
	s.clearLeakOf(r.key, b.lastRun(entry))
	s.runs.add(r)
	s.bench.reopenMonitor()
	s.readFacets(r)
	return s.show()
}

// ownCopy goes through the codec, which also copies each list. The user edits the study of the
// book while the run goes on.
func ownCopy(of study.Study) (study.Study, error) {
	raw, err := study.Encode(of)
	if err != nil {
		return study.Study{}, err
	}
	return study.Decode(raw)
}

// readFacets works at once, also for a run that will wait: the host reads only the part in
// front, and the user means the part of this moment.
func (s *studio) readFacets(r *flowRun) {
	link, key, of, entry := s.bench.link, r.key, r.of, r.entry
	coresFn, availFn := s.deps.Cores, s.deps.AvailableMemory
	s.aside("the facets of a run", func() func() {
		facets, err := facetsForRun(link, key.document, of, entry, coresFn, availFn)
		return s.request(failedSolve, func() error { return s.facetsRead(r, facets, err) })
	})
}

// facetsForRun gives nil when a different document came to the front.
func facetsForRun(link hostlink.Link, document uint64, of basis, entry studybook.Entry, coresFn func() int, availFn func() (int64, bool)) (*runFacets, error) {
	snapshot, readErr := link.ReadForStudy(entry.Study, entry.BodyKey)
	inFront, err := isInFront(link, document)
	if err != nil || !inFront {
		return nil, err
	}
	if readErr != nil {
		return nil, readErr
	}
	avail, hasAvail := availFn()
	return &runFacets{snapshot: snapshot, reading: readingOf(of, snapshot), cores: readCores(coresFn), availMem: avail, hasAvail: hasAvail}, nil
}

// facetsRead does nothing for a run that the user stopped during the reading.
func (s *studio) facetsRead(r *flowRun, facets *runFacets, err error) error {
	if !slices.Contains(s.runs.waiting, r) {
		return nil
	}
	if facets == nil {
		return s.dropUnreadableRun(r, err)
	}
	r.facets = facets
	if row, reason := s.gapOf(r); reason != "" {
		return s.refuse(r, row, reason)
	}
	if need, over := needsMemoryConfirm(r); over {
		s.runs.drop(r)
		s.startNext()
		return errors.Join(s.promptHighMemory(r.key.document, r.key.study, need, facets.availMem), s.show())
	}
	r.entry.Study = withFaces(r.entry.Study, facets.snapshot)
	s.startNext()
	return s.show()
}

func (s *studio) dropUnreadableRun(r *flowRun, err error) error {
	s.runs.drop(r)
	s.startNext()
	if err == nil {
		err = s.bench.say(sayPartBehind)
	}
	return errors.Join(err, s.show())
}

func needsMemoryConfirm(r *flowRun) (int64, bool) {
	if r.confirmedMemory || !r.facets.hasAvail || r.facets.availMem <= 0 {
		return 0, false
	}
	size, ok := r.facets.reading.sizing(r.entry.Study)
	if !ok {
		return 0, false
	}
	ranks := pipeline.DefaultRanks(r.facets.cores, size.EstimatedCells)
	need := casegen.EstimateMemoryBytes(size, ranks)
	return need, need > r.facets.availMem
}

// gapOf looks again with the facets of the run, because the part can have changed a moment
// before the Solve.
func (s *studio) gapOf(r *flowRun) (row, reason string) {
	b, open := s.books[r.key.document]
	if !open {
		return "", ""
	}
	now := r.facets.reading
	if before := b.readings[r.key.study]; before.fingerprint == now.fingerprint {
		now.found = before.found // the user can stop this run before its start
	}
	b.readings[r.key.study] = now
	view := b.studyView(r.entry, s.cores)
	view.Drafts = nil // the user can type already the next value
	row, reason, _ = panels.FirstMissing(view)
	return row, reason
}

func (s *studio) refuse(r *flowRun, row, reason string) error {
	s.runs.drop(r)
	s.startNext()
	s.books[r.key.document].choose(row)
	return errors.Join(s.bench.say(reason), s.show())
}

// startNext starts the run that waits longest, when no other goes on. A run whose facets are
// not there yet keeps its place.
func (s *studio) startNext() {
	q := &s.runs
	if q.current != nil || len(q.waiting) == 0 || q.waiting[0].facets == nil {
		return
	}
	r := q.waiting[0]
	q.waiting = slices.Delete(q.waiting, 0, 1)
	q.current, r.phase = r, runGoes
	s.start(r)
}

// stop cancels the run that the monitor shows, or removes it when it waits.
func (s *studio) stop() error {
	r := s.shownRun()
	if r == nil || r.phase == runStops || r.phase == runEnded {
		text := sayNoRun
		if r != nil {
			text = r.stateText()
		}
		return s.bench.say(text)
	}
	s.endRun(r)
	return s.show()
}

// stopOther ends the run of a closed document. No surface shows that run, and the document
// cannot come back when nobody saved it, but the studies of the open documents wait for it.
func (s *studio) stopOther() error {
	r := s.closedRun()
	if r == nil {
		return s.bench.say(sayNoOther)
	}
	s.endRun(r)
	return s.show()
}

// closedRun is the run that goes on when its document is closed, or nil. A run that stops
// already needs no more help of the user.
func (s *studio) closedRun() *flowRun {
	r := s.runs.current
	if r == nil || r.phase != runGoes {
		return nil
	}
	if _, open := s.books[r.key.document]; open {
		return nil
	}
	return r
}

func (s *studio) endRun(r *flowRun) {
	if s.runs.drop(r) {
		s.startNext()
		return
	}
	r.phase = runStops
	r.cancel()
}

// abandon ends the run of a study that the user deleted, and takes it from the monitor. It is
// true when there was one. The run can be newer than the question to the user.
func (s *studio) abandon(key runKey) bool {
	r := s.runs.busy(key)
	if r != nil {
		s.endRun(r)
	}
	delete(s.runs.last, key)
	return r != nil
}

// shownRun is the last run of the selected study, or the run of a different study of this
// document. It is nil without one: a document shows nothing of the runs of the others.
func (s *studio) shownRun() *flowRun {
	b := s.front
	if b == nil {
		return nil
	}
	if r, known := s.runs.last[b.keyOf(b.selected)]; known {
		return r
	}
	if r := s.runs.current; r != nil && s.runs.last[r.key] == r && r.key.document == b.document.ID {
		return r
	}
	return nil
}

func (s *studio) queueUp() error   { return s.moveQueued((*runQueue).moveUp) }
func (s *studio) queueDown() error { return s.moveQueued((*runQueue).moveDown) }

func (s *studio) moveQueued(move func(*runQueue, runKey) bool) error {
	r, err := s.selectedWaiting()
	if r == nil || err != nil {
		return err
	}
	if !move(&s.runs, r.key) {
		return nil
	}
	s.startNext()
	return s.show()
}

func (s *studio) cancelQueued() error {
	r, err := s.selectedWaiting()
	if r == nil || err != nil {
		return err
	}
	s.runs.drop(r)
	s.startNext()
	return s.show()
}

func (s *studio) selectedWaiting() (*flowRun, error) {
	if s.front == nil {
		return nil, s.bench.say(sayNoPart)
	}
	if _, found := s.front.book.Find(s.front.selected); !found {
		return nil, s.bench.say(sayNoStudy)
	}
	key := s.front.keyOf(s.front.selected)
	if s.runs.current != nil && s.runs.current.key == key {
		return nil, s.bench.say(s.runs.current.stateText())
	}
	r := s.runs.waitingRun(key)
	if r == nil {
		return nil, s.bench.say(sayNotWaiting)
	}
	return r, nil
}

func (s *studio) waitingItems() []panels.QueueItem {
	b := s.front
	if b == nil {
		return nil
	}
	var items []panels.QueueItem
	for _, r := range s.runs.waiting {
		if r.key.document != b.document.ID {
			continue
		}
		name := r.entry.Study.Name
		if entry, found := b.book.Find(r.key.study); found {
			name = entry.Study.Name
		}
		items = append(items, panels.QueueItem{StudyID: r.key.study, Name: name})
	}
	return items
}

func (s *studio) runView() panels.RunView {
	v := panels.RunView{ClosedRun: s.closedRun() != nil, WaitingItems: s.waitingItems()}
	document := s.front.document.ID
	if r := s.runs.current; r != nil && r.key.document == document {
		v.StudyID, v.Stage = r.key.study, r.stageText()
	}
	for _, item := range v.WaitingItems {
		v.Waiting = append(v.Waiting, item.StudyID)
	}
	return v
}

func (r *flowRun) stageText() string {
	if r.phase == runStops {
		return panels.StageStopping
	}
	return r.stage
}
