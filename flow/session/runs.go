// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"context"
	"errors"
	"reflect"

	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/guard"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

const (
	failedRun    = "the study cannot run"
	failedResult = "the result cannot be shown"

	// sayKept is also for a document that was never saved and thus cannot come back.
	sayKept    = "A run came to its end, and its document is closed. Flow keeps the result on this computer."
	sayNoCause = "The last run names no part of the study."
	sayNoFound = "This result is not there any more."
)

// errLockedBook is for a book that a different program changed during the run.
var errLockedBook = errors.New("the studies of this document cannot change. Flow keeps the result on this computer")

// refusedRun is the error of a run that gave no report. The user sees the text with the names of
// the openings. It can have a value of the user, so the log gets only the fact.
type refusedRun struct {
	error
	text string
}

// Error is for the user.
func (f refusedRun) Error() string { return f.text }

// LogText is for the log of the add-in.
func (refusedRun) LogText() string { return "the engine refused the study" }

// Unwrap gives the error of the engine.
func (f refusedRun) Unwrap() error { return f.error }

// runWorker executes one run outside the goroutine of the mailbox. It has no part that the
// studio changes.
type runWorker struct {
	deps        Deps
	mail        *mailbox
	running     context.Context // of the session
	run         studybook.Entry
	program     foamrun.Runtime
	facets      runFacets
	continueRun bool
	pulse       pulse
	seen        func(observation) // runs in the goroutine of the mailbox
}

// start returns at once. The run ends also when the session ends, and the shutdown waits for it.
func (s *studio) start(r *flowRun) {
	ctx, cancel := context.WithCancel(s.running)
	r.cancel = cancel
	w := &runWorker{
		deps: s.deps, mail: s.mail, running: s.running, run: r.entry, program: r.program, facets: *r.facets,
		continueRun: r.continueRun, seen: func(o observation) { s.observed(r, o) },
	}
	r.facets = nil // they can be large, and only the worker needs them
	s.guard.Go("a run", func() {
		defer cancel()
		report, err := w.execute(ctx, cancel)
		s.mail.post(s.request(failedRun, func() error { return s.ended(r, report, err) }))
	})
}

// execute returns after the last observation. A panic of the watcher stops the solver and goes
// on in this goroutine.
func (w *runWorker) execute(ctx context.Context, cancel context.CancelFunc) (pipeline.Report, error) {
	store, folder, err := w.openStore()
	if err != nil {
		return pipeline.Report{}, err
	}
	ended := make(chan struct{})
	wait := guard.Relay(cancel, func() { w.watch(folder, ended) })
	report, err := w.runEngine(ctx, store, ended)
	wait()
	return report, err
}

func (w *runWorker) openStore() (store pipeline.Store, folder string, err error) {
	if store, err = openStore(w.deps.StoreRoot); err != nil {
		return store, "", err
	}
	folder, err = store.CaseFolder(w.run.Study.ID)
	return store, folder, err
}

func openStore(storeRoot func() (string, error)) (pipeline.Store, error) {
	root, err := storeRoot()
	if err != nil {
		return pipeline.Store{}, err
	}
	return pipeline.OpenStore(root)
}

// runEngine closes ended after the end of the engine, also after a panic.
func (w *runWorker) runEngine(ctx context.Context, store pipeline.Store, ended chan<- struct{}) (pipeline.Report, error) {
	defer close(ended)
	engine := pipeline.Engine{Runtime: w.program, Window: w.deps.Window, Runner: w.deps.Runner, Store: store, Progress: w.pulse.beat}
	var report pipeline.Report
	var err error
	if w.continueRun {
		report, err = engine.ContinueOnCores(ctx, w.run.Study, w.facets.snapshot, w.deps.Cores())
	} else {
		report, err = engine.RunOnCores(ctx, w.run.Study, w.facets.snapshot, w.deps.Cores())
	}
	if _, refused := errors.AsType[pipeline.NotReadyError](err); refused {
		return report, refusedRun{err, panels.EngineText(err.Error(), w.run.Study)}
	}
	return report, err
}

// ended takes the report of a run. A cancel before the first program has no stage, and the
// result of the run before it stays.
func (s *studio) ended(r *flowRun, report pipeline.Report, err error) error {
	r.phase, r.live, s.runs.current = runEnded, nil, nil
	r.close(r.entry.Study, report, err)
	s.startNext()
	var told error
	if err == nil && len(report.Stages) != 0 {
		summary := studybook.Summarize(report, r.entry.Study)
		told = errors.Join(
			s.deliver(r.key, runResult{summary, r.entry.Study}),
			s.openPressure(r, report),
		)
		s.openLeak(r.key, summary)
	}
	s.request(failedShow, s.showRun)() // its fault is not one of the run
	return errors.Join(err, told)
}

// runResult is a result on its way to the document. The study is that of the run, with the
// patch IDs of all walls.
type runResult struct {
	summary studybook.RunSummary
	study   study.Study
}

// deliver gives a result to the study that it belongs to. The document is not always in front,
// or the user types. The result then waits in the memory, and show writes it later.
func (s *studio) deliver(key runKey, result runResult) error {
	if b, open := s.books[key.document]; open {
		b.results[key.study] = result
		return nil
	}
	for _, b := range s.books {
		if _, isThere := b.book.Find(key.study); isThere { // the user opened the document again
			s.partChanged(b) // the next reading also finds the report
		}
	}
	return s.bench.say(sayKept)
}

// showRun is for a change that does not come from the user. The monitor has no field for a
// text, so it also changes while the user types.
func (s *studio) showRun() error {
	if s.typing != nil {
		if s.bench.inside && s.front != nil {
			return errors.Join(s.showMonitor(), s.showPicture())
		}
		return s.showMonitor()
	}
	return s.show()
}

// heldResults is why results still wait, as Flow told the user after their last command.
type heldResults struct {
	book   *openBook
	reason string
}

// takeResults keeps the results that it cannot write, and the next show tries again. During a
// run that is each second, so Flow tells each reason only one time.
func (s *studio) takeResults() {
	b := s.front
	if b == nil || len(b.results) == 0 {
		return
	}
	err := s.writeResults(b)
	if err == nil {
		b.results, s.held = map[string]runResult{}, heldResults{}
		return
	}
	if now := (heldResults{b, err.Error()}); now != s.held {
		s.held = now
		s.request(failedResult, func() error { return err })()
	}
}

// writeResults can run again after an error. A study that the user deleted takes no result.
func (s *studio) writeResults(b *openBook) error {
	if err := s.readAgain(b); err != nil {
		return err
	}
	if b.locked != "" {
		return errLockedBook
	}
	for id, result := range b.results {
		if entry, found := b.book.Find(id); found {
			b.setRun(entry, result.summary)
			result.nameWalls(&entry.Study)
		}
	}
	return s.save(b)
}

// nameWalls keeps the patch IDs of the run in the document, so that the names in its log and in
// its case stay valid (ADR-0006). A study that changed during the run gets its IDs from the
// next run.
func (r runResult) nameWalls(s *study.Study) {
	if s.Digest() == r.summary.StudyDigest {
		s.Faces, s.NextFace = r.study.Faces, max(s.NextFace, r.study.NextFace)
	}
}

// setRun makes a result the last run of a study. Each other result on this computer is older.
func (b *openBook) setRun(entry *studybook.Entry, result studybook.RunSummary) {
	entry.Run = new(result)
	if r, known := b.readings[entry.Study.ID]; known {
		r.found = nil
		b.readings[entry.Study.ID] = r
	}
}

// resultOnDisk is the report of the last run of a study, for example of one whose document was
// closed before its end. It is nil when it is for a different part. A report that cannot be
// read is no result, and the next run replaces it.
func resultOnDisk(storeRoot func() (string, error), studyID, fingerprint string) *pipeline.Report {
	root, err := storeRoot()
	if err != nil {
		return nil
	}
	report, found, err := pipeline.LastReport(root, studyID)
	if err != nil || !found || report.Fingerprint != fingerprint {
		return nil
	}
	return &report
}

// offer gives the result on this computer that is for the present study and part, when the
// document does not have it. A part that is not read yet gives no offer.
func (b *openBook) offer(e studybook.Entry) *studybook.RunSummary {
	r, isCurrent := b.currentReading(e)
	if !isCurrent || r.found == nil || r.found.StudyDigest != e.Study.Digest() {
		return nil
	}
	found := studybook.Summarize(*r.found, e.Study)
	if isSaved(e.Run, found) {
		return nil
	}
	return &found
}

// isSaved tells if the document has the result. A run of an older book has no unit for the
// display, and ViewValues are added after the solve; neither makes it a different result.
func isSaved(saved *studybook.RunSummary, found studybook.RunSummary) bool {
	if saved == nil {
		return false
	}
	clean := *saved
	clean.ViewValues, found.ViewValues = nil, nil
	if clean.PressureUnit == "" {
		found.PressureUnit = ""
	}
	return reflect.DeepEqual(clean, found)
}

// useFound is the button below the offer.
func (s *studio) useFound() error {
	b, entry, err := s.chosen()
	if entry == nil || err != nil {
		return err
	}
	result := b.offer(*entry)
	if result == nil {
		return errors.Join(s.bench.say(sayNoFound), s.show())
	}
	b.setRun(entry, *result)
	delete(s.clearedLeaks, b.keyOf(entry.Study.ID))
	return s.saveAndShow(b)
}

// showCause selects the condition, the face, or the field that the last run names.
func (s *studio) showCause() error {
	_, entry, err := s.chosen()
	if entry == nil || err != nil {
		return err
	}
	row, found := panels.CauseRow(*entry)
	if !found {
		return s.bench.say(sayNoCause)
	}
	return s.selectRow(row)
}
