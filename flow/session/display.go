// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"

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

// display is the result picture that the user wants to see. It belongs to one study,
// caches samples of one run by view ID, and ends when the user looks at something else.
// A new result replaces an old picture only when all its views are sampled (ADR-0010).
type display struct {
	key          runKey
	sample       *viewJob // goes on, or nil
	picture      *resultPicture
	cache        map[sampleKey]cachedSample
	forces       map[string]cachedForce
	cacheRun     studybook.RunSummary
	runStudy     study.Study
	surfaceCellM float64
	views        studybook.Views
	missing      map[string]string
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
	s.endMeshView()
	s.endPreview()
	if d := s.display; d != nil && d.key == key && d.sample != nil {
		d.sample.asked = true // the user waits for an answer now, also when a run started it
		return nil
	}
	return errors.Join(s.planAndStart(key, *b.lastRun(*entry), entry.Study, entry.Views, program, true), s.show())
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
	entry := s.entryInFront(r.key)
	if entry == nil || !report.Outcome.CanSample() {
		return nil
	}
	s.endMeshViewOf(r.key)
	s.endPreview()
	if s.display != nil && s.display.key == r.key {
		s.display.cache, s.display.forces = nil, nil // the new run replaced the case folder
	}
	if b, open := s.books[r.key.document]; open {
		delete(b.forceCache, r.key.study)
	}
	return s.planAndStart(r.key, studybook.Summarize(report, r.entry.Study), r.entry.Study, entry.Views, r.program, false)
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

// planAndStart reuses cached samples for the same run and samples only what is missing.
func (s *studio) planAndStart(key runKey, run studybook.RunSummary, of study.Study, views studybook.Views, program foamrun.Runtime, asked bool) error {
	if s.display == nil || s.display.key != key {
		s.endDisplay()
		s.display = &display{key: key}
	}
	d := s.display
	carry := d.carryFor(run)
	forceCarry := s.forceCarryFor(key, run)
	targets, missing := planTargets(views, of)
	toSample := uncachedTargets(combinedTargets(targets, planProbeTargets(views)), carry)
	forcesToSample := uncachedForces(views.Forces, forceCarry)
	if len(toSample) == 0 && len(forcesToSample) == 0 {
		return s.applyFromCache(d, run, of, views, targets, carry, forceCarry, missing)
	}
	job := &viewJob{
		key: key, run: run, views: cloneViews(views), targets: targets,
		toSample: toSample, carry: carry, forcesToSample: forcesToSample, forceCarry: forceCarry,
		missing: missing, program: program, asked: asked,
	}
	return s.startSample(job, of)
}

func (d *display) carryFor(run studybook.RunSummary) map[sampleKey]cachedSample {
	if d.cache == nil || !sameRun(d.cacheRun, run) {
		return nil
	}
	return maps.Clone(d.cache)
}

func uncachedTargets(targets []viewTarget, cache map[sampleKey]cachedSample) []viewTarget {
	var needed []viewTarget
	for _, t := range targets {
		if cached, ok := cache[t.key()]; !ok || !cached.target.sameRequest(t) {
			needed = append(needed, t)
		}
	}
	return needed
}

func (s *studio) applyFromCache(d *display, run studybook.RunSummary, of study.Study, views studybook.Views, targets []viewTarget, cache map[sampleKey]cachedSample, forces map[string]cachedForce, missing map[string]string) error {
	d.endSample()
	pic, err := buildPicture(run, of, views.EffectiveQuantity(), targets, cache)
	if err != nil {
		return err
	}
	probeValues, probeMissing := evaluateProbes(views.Probes, run, of, cache, d.surfaceCellM)
	forceValues := evaluateForces(views.Forces, run, of, forces)
	d.picture, d.views, d.missing = pic, cloneViews(views), mergeMissing(missing, probeMissing)
	if d.cache == nil {
		d.cache, d.cacheRun, d.runStudy = cache, run, of
	}
	if len(forces) > 0 {
		d.forces = forces
		s.keepForceCache(d.key, run, of, forces)
	}
	return s.storeViewValues(d.key, run, probeValues, forceValues)
}

func mergeMissing(base, extra map[string]string) map[string]string {
	if len(extra) == 0 {
		return base
	}
	if base == nil {
		base = map[string]string{}
	}
	maps.Copy(base, extra)
	return base
}

// startSample returns at once. The sample ends also when the session ends, and the shutdown
// waits for it. The worker gets a copy of the study.
func (s *studio) startSample(j *viewJob, of study.Study) (err error) {
	if j.study, err = ownCopy(of); err != nil {
		return err
	}
	s.display.endSample()
	ctx, cancel := context.WithCancel(s.running)
	j.cancel, s.display.sample = cancel, j
	deps := s.deps
	s.guard.Go("the results in the view", func() {
		defer cancel()
		made, err := j.take(ctx, deps)
		s.mail.post(s.request(failedPressure, func() error { return s.sampled(j, made, err) }))
	})
	return nil
}

// sampled drops the answer of a sample that nobody waits for any more.
func (s *studio) sampled(j *viewJob, made jobResult, err error) error {
	if s.display == nil || s.display.sample != j {
		return nil
	}
	s.display.sample = nil
	saveErr := s.acceptSample(j, made, err)
	s.request(failedShow, s.show)() // its fault is not one of the pressure
	if refused, isDrag := errors.AsType[dragRefusedError](err); isDrag {
		return s.bench.say(singleLine(refused.reason))
	}
	if refused, isStream := errors.AsType[streamRefusedError](err); isStream {
		return s.bench.say(singleLine(refused.reason))
	}
	refusal, refused := errors.AsType[pipeline.NotReadyError](err)
	if !refused {
		return errors.Join(saveErr, err)
	}
	if !j.asked && j.run.Outcome == pipeline.Stopped { // stopped early, it has no fields, and that is no news
		return nil
	}
	s.deps.Log.Info("the last run has no pressure to show", "error", refusal)
	return s.bench.say(sayNoFields)
}

func (s *studio) acceptSample(j *viewJob, made jobResult, err error) error {
	if err != nil {
		return nil
	}
	if j.drag != nil {
		return s.applyDragResult(j, made)
	}
	if j.pendingStream != nil {
		return s.applyPendingStream(j, made)
	}
	s.display.picture, s.display.cache, s.display.forces = made.picture, made.cache, made.forces
	s.display.cacheRun, s.display.runStudy = j.run, j.study
	s.display.surfaceCellM = made.surfaceCellM
	s.display.views, s.display.missing = j.views, made.missing
	s.keepForceCache(j.key, j.run, j.study, made.forces)
	return s.storeViewValues(j.key, j.run, made.probeValues, made.forceValues)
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

// reviewDisplay ends a display that is not about the thing that the user looks at, and
// refreshes it when the study's views changed.
func (s *studio) reviewDisplay() {
	d := s.display
	if d == nil {
		return
	}
	entry := s.entryInFront(d.key)
	if entry == nil || d.sample == nil && (d.picture == nil || !d.picture.isOf(s.front.lastRun(*entry))) {
		s.endDisplay()
		return
	}
	if d.sample == nil && d.picture != nil && !reflect.DeepEqual(d.views, entry.Views) {
		s.refreshDisplay(s.front, *entry)
		return
	}
	if d.sample != nil && !reflect.DeepEqual(d.sampleViews(), entry.Views) {
		s.refreshDisplay(s.front, *entry)
	}
}

func (d *display) sampleViews() studybook.Views {
	if d.sample.drag != nil || d.sample.pendingStream != nil {
		return d.views
	}
	return d.sample.views
}

func (s *studio) refreshDisplay(b *openBook, entry studybook.Entry) {
	if err := s.tryRefreshDisplay(b, entry); err != nil {
		s.request(failedPressure, func() error { return err })()
	}
}

func (s *studio) tryRefreshDisplay(b *openBook, entry studybook.Entry) error {
	d, last := s.display, b.lastRun(entry)
	if d == nil || last == nil {
		return nil
	}
	of := d.studyFor(entry)
	targets, missing := planTargets(entry.Views, of)
	carry := d.carryFor(*last)
	forceCarry := s.forceCarryFor(d.key, *last)
	if len(uncachedTargets(combinedTargets(targets, planProbeTargets(entry.Views)), carry)) == 0 &&
		len(uncachedForces(entry.Views.Forces, forceCarry)) == 0 {
		return s.applyFromCache(d, *last, of, entry.Views, targets, carry, forceCarry, missing)
	}
	program, reason := s.programs.toRun()
	if reason != "" {
		return s.bench.say(reason)
	}
	return s.planAndStart(d.key, *last, of, entry.Views, program, true)
}

func (d *display) studyFor(entry studybook.Entry) study.Study {
	if d.runStudy.ID != "" {
		return d.runStudy
	}
	return entry.Study
}

func (s *studio) missingViews(b *openBook, e studybook.Entry) map[string]string {
	missing := staticMissingViews(e.Views, e.Study)
	if s.display != nil && s.display.key == b.keyOf(e.Study.ID) && len(s.display.missing) > 0 {
		if missing == nil {
			missing = map[string]string{}
		}
		maps.Copy(missing, s.display.missing)
	}
	return missing
}

func (s *studio) viewWarnings(b *openBook, e studybook.Entry) map[string][]string {
	if s.display == nil || s.display.key != b.keyOf(e.Study.ID) || len(s.display.cache) == 0 {
		return nil
	}
	var warnings map[string][]string
	for key, sample := range s.display.cache {
		if len(sample.warnings) == 0 {
			continue
		}
		if warnings == nil {
			warnings = map[string][]string{}
		}
		warnings[key.id] = slices.Clone(sample.warnings)
	}
	return warnings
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
	content := s.liveDrawing()
	if len(content.graphics.Nodes) == 0 && s.display != nil && s.display.picture != nil {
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
