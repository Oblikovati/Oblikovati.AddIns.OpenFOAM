// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"context"
	"errors"
	"fmt"
	"reflect"

	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

const (
	failedPressure = "the pressure cannot be shown"

	sayNoResult     = "This study has no result. Solve it first."
	sayAfterRun     = "Flow shows the pressure after the end of the run."
	sayOtherStudy   = "The study changed after its last run. Solve it again to see the pressure."
	sayNoFields     = "The fields of the last run are not on this computer. Solve again to see the pressure."
	sayNothingToSee = "The last run has no pressure to show, because its state is %s. Solve again."
)

// display is the picture of the pressure that the user wants to see. It belongs to one study,
// and it ends when the user looks at something else. A new result replaces an old picture only
// when its own picture is there (ADR-0010).
type display struct {
	key     runKey
	sample  *wallSample  // goes on, or nil
	picture *wallPicture // is in the view, or nil
}

// showPressure is the command of the user. A picture that is on its way comes only one time.
func (s *studio) showPressure() error {
	b, entry, err := s.chosen()
	if entry == nil || err != nil {
		return err
	}
	program, reason := s.toSample(b, *entry)
	if reason != "" {
		return s.bench.say(reason)
	}
	key := b.keyOf(entry.Study.ID)
	if d := s.display; d != nil && d.key == key && d.sample != nil {
		d.sample.asked = true // the user waits for an answer now, also when a run started it
		return nil
	}
	w := &wallSample{key: key, run: *b.lastRun(*entry), program: program, asked: true}
	return errors.Join(s.startSample(w, entry.Study), s.show())
}

// toSample gives the program for the picture, or the reason why there can be none.
func (s *studio) toSample(b *openBook, e studybook.Entry) (program foamrun.Runtime, reason string) {
	if s.runs.busy(b.keyOf(e.Study.ID)) != nil { // the run has the lock of the case, possibly for hours
		return nil, sayAfterRun
	}
	if reason := noPressure(e, b.lastRun(e)); reason != "" {
		return nil, reason
	}
	return s.programs.toRun()
}

// noPressure is the reason why a study cannot have a picture, or "". The engine refuses a
// changed study too, but only after the wait for the case.
func noPressure(e studybook.Entry, last *studybook.RunSummary) string {
	switch {
	case last == nil:
		return sayNoResult
	case !last.Outcome.CanSample():
		return fmt.Sprintf(sayNothingToSee, panels.OutcomeText(last.Outcome))
	case last.StudyDigest != e.Study.Digest():
		return sayOtherStudy
	}
	return ""
}

// lastRun also knows a result that waits for its way into the document.
func (b *openBook) lastRun(e studybook.Entry) *studybook.RunSummary {
	if waiting, found := b.results[e.Study.ID]; found {
		return &waiting.summary
	}
	return e.Run
}

// openPressure shows the result of a run that ended, when the user looks at its study. It uses
// the study of the run, because the user can have changed the one of the document.
func (s *studio) openPressure(r *flowRun, report pipeline.Report) error {
	if s.entryInFront(r.key) == nil || !report.Outcome.CanSample() {
		return nil
	}
	return s.startSample(&wallSample{key: r.key, run: studybook.Summarize(report, r.entry.Study), program: r.program}, r.entry.Study)
}

// entryInFront gives the entry of a study that the user looks at, or nil.
func (s *studio) entryInFront(key runKey) *studybook.Entry {
	b := s.front
	if !s.bench.inside || b == nil || b.document.ID != key.document || b.selected != key.study {
		return nil
	}
	entry, _ := b.book.Find(key.study)
	return entry
}

// startSample returns at once. The sample ends also when the session ends, and the shutdown
// waits for it. The worker gets a copy of the study: the book also has the faces of the study of
// a run.
func (s *studio) startSample(w *wallSample, of study.Study) (err error) {
	if w.study, err = ownCopy(of); err != nil {
		return err
	}
	if s.display == nil || s.display.key != w.key {
		s.endDisplay()
		s.display = &display{key: w.key}
	}
	s.display.endSample()
	ctx, cancel := context.WithCancel(s.running)
	w.cancel, s.display.sample = cancel, w
	deps := s.deps
	s.guard.Go("the pressure on the walls", func() {
		defer cancel()
		made, err := w.take(ctx, deps)
		s.mail.post(s.request(failedPressure, func() error { return s.sampled(w, made, err) }))
	})
	return nil
}

// sampled drops the answer of a sample that nobody waits for any more.
func (s *studio) sampled(w *wallSample, made *wallPicture, err error) error {
	if s.display == nil || s.display.sample != w {
		return nil
	}
	s.display.sample = nil
	if err == nil {
		s.display.picture = made
	}
	s.request(failedShow, s.show)() // its fault is not one of the pressure
	refusal, refused := errors.AsType[pipeline.NotReadyError](err)
	if !refused {
		return err
	}
	if !w.asked && w.run.Outcome == pipeline.Stopped { // stopped early, it has no fields, and that is no news
		return nil
	}
	s.deps.Log.Info("the last run has no pressure to show", "error", refusal)
	return s.bench.say(sayNoFields)
}

// endSample is also for a new run of the study, which needs the case folder.
func (d *display) endSample() {
	if d.sample != nil {
		d.sample.cancel()
		d.sample = nil
	}
}

func (s *studio) endSampleOf(key runKey) {
	if s.display != nil && s.display.key == key {
		s.display.endSample()
	}
}

// endDisplay is the end of the wish. The next show takes the picture out of the view.
func (s *studio) endDisplay() {
	if s.display != nil {
		s.display.endSample()
		s.display = nil
	}
}

func (s *studio) hideResult() error {
	s.endDisplay()
	return s.show()
}

// reviewDisplay ends a display that is not about the thing that the user looks at. A picture of
// an earlier run stays only while the picture of the last one is on its way.
func (s *studio) reviewDisplay() {
	d := s.display
	if d == nil {
		return
	}
	entry := s.entryInFront(d.key)
	if entry == nil || d.sample == nil && (d.picture == nil || !d.picture.isOf(s.front.lastRun(*entry))) {
		s.endDisplay()
	}
}

func (p *wallPicture) isOf(run *studybook.RunSummary) bool {
	return run != nil && reflect.DeepEqual(p.run, *run)
}

func (s *studio) pressureState() panels.PressureState {
	switch {
	case s.display == nil:
		return panels.PressureHidden
	case s.display.sample != nil:
		return panels.PressureComes
	}
	return panels.PressureShown
}

// showPicture is for the document in front.
func (s *studio) showPicture() error {
	var content drawing
	if s.display != nil && s.display.picture != nil {
		p, entry := s.display.picture, s.entryInFront(s.display.key)
		freshness := s.front.freshness(*entry)
		if !p.isOf(s.front.lastRun(*entry)) {
			freshness = studybook.Stale // the picture of the last run is on its way
		}
		p.rename(entry.Study.Name, freshness)
		content = p.content
	}
	return s.bench.result.show(s.bench.link, s.front.document.ID, content)
}
