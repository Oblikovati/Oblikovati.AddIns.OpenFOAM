// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"errors"
	"fmt"
	"slices"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

const (
	defaultOpeningStreams = 40
	defaultLineStreams    = 20

	failedStream     = "the streamlines cannot be added"
	sayPickSection   = "Click a section for a start point, and a second point for a line. Press Escape to cancel."
	sayClickSection  = "Click a section, not the walls or another graphic."
	saySamePoint     = "Click a different point for the second end of the line."
	sayNeedResults   = "Show results with a section first."
	sayStreamOnShear = "Wall shear stress is only on walls. Switch to Pressure or Velocity to add streamlines."
)

// streamTool holds the task panel and graphic pick while placing streamlines from a point or line.
type streamTool struct {
	book    *openBook
	study   string // ID
	draft   panels.StreamDraft
	shown   bool
	picking bool
	sent    wire.TaskPanelSpec
}

// pendingStream records a new streamline set that is added to the book only if sampling finds tracks.
type pendingStream struct {
	book    *openBook
	studyID string
	stream  studybook.Stream
	next    int
}

type streamRefusedError struct{ reason string }

func (e streamRefusedError) Error() string { return e.reason }

func (s *studio) addStreamlines() error {
	b, entry, err := s.chosen()
	if entry == nil || err != nil {
		return err
	}
	studyID, patch := panels.ParseRow(b.row)
	if studyID != b.selected || patch == "" || !hasOpening(entry.Study, patch) {
		return s.bench.say(sayNoOpening)
	}
	name := freeStreamName(entry.Views.Streams, "From "+openingLabel(b.openingViews(*entry), patch))
	candidate := studybook.Stream{Name: name, Opening: patch, Count: defaultOpeningStreams}
	return s.addNewStream(b, entry, candidate)
}

func (s *studio) addStreamPoint() error {
	b, entry, err := s.chosen()
	if entry == nil || err != nil {
		return err
	}
	if s.display == nil || s.display.key != b.keyOf(entry.Study.ID) {
		return s.bench.say(sayNeedResults)
	}
	if entry.Views.EffectiveQuantity() == studybook.Shear {
		return s.bench.say(sayStreamOnShear)
	}
	endErr := errors.Join(s.endOpening(), s.endStreamTool())
	t := &streamTool{book: b, study: entry.Study.ID}
	s.stream = t
	if err := errors.Join(endErr, s.show(), s.beginStreamPick(t)); err != nil {
		return errors.Join(err, s.endStreamTool())
	}
	return nil
}

func (s *studio) beginStreamPick(t *streamTool) error {
	if t.picking {
		return nil
	}
	_, err := s.bench.link.Client().Interaction().BeginPick(wire.BeginPickArgs{
		PickID: panels.StreamTaskPanel, Prompt: sayPickSection, Accepts: []string{"clientGraphics"}, Multi: true,
	})
	t.picking = wasSent(err)
	if err == nil {
		s.bench.said = sayPickSection
	}
	return err
}

func (s *studio) endStreamPick(t *streamTool) {
	if !t.picking {
		return
	}
	t.picking = false
	if _, err := s.bench.link.Client().Interaction().CancelPick(panels.StreamTaskPanel); err != nil {
		s.deps.Log.Warn("the pick of a section point did not end", "error", err)
		return
	}
	s.noteCancel(panels.StreamTaskPanel)
}

func (s *studio) endStreamTool() error {
	t := s.stream
	if t == nil {
		return nil
	}
	s.stream = nil
	s.endStreamPick(t)
	if !t.shown {
		return nil
	}
	_, err := s.bench.link.Client().TaskPanels().Close(panels.StreamTaskPanel)
	return err
}

func (s *studio) studyOfStream(t *streamTool) (*studybook.Entry, bool) {
	b := t.book
	if !s.bench.inside || s.front != b || b.locked != "" || b.selected != t.study {
		return nil, false
	}
	if s.display == nil || s.display.key != b.keyOf(t.study) {
		return nil, false
	}
	return b.book.Find(t.study)
}

func (s *studio) showStreamTool() error {
	t := s.stream
	if t == nil {
		return nil
	}
	entry, open := s.studyOfStream(t)
	if !open || entry.Views.EffectiveQuantity() == studybook.Shear {
		return s.endStreamTool()
	}
	return s.sendTaskPanel(&t.shown, &t.sent, panels.StreamPanel(t.draft))
}

func (s *studio) streamPicked(e wire.ViewportPickedEvent) error {
	if e.Cancelled && s.takeCancel(panels.StreamTaskPanel) {
		return nil
	}
	t := s.stream
	if e.Cancelled && t != nil {
		t.picking = false
		return errors.Join(s.endStreamTool(), s.show())
	}
	s.clearCancels(panels.StreamTaskPanel)
	if t == nil {
		return nil
	}
	return s.streamClicked(t, e)
}

func (s *studio) streamClicked(t *streamTool, e wire.ViewportPickedEvent) error {
	entry, open := s.studyOfStream(t)
	if !open {
		return s.show()
	}
	if _, isSection := entry.Views.FindSection(e.NodeID); e.ClientGraphicsID != picture.ResultClient || !isSection {
		t.draft.Problem = sayClickSection
		return errors.Join(s.bench.say(sayClickSection), s.show())
	}
	ptM := [3]float64{e.Point[0] / cmPerMetre, e.Point[1] / cmPerMetre, e.Point[2] / cmPerMetre}
	if len(t.draft.PointsM) >= 1 && ptM == t.draft.PointsM[0] {
		t.draft.Problem = saySamePoint
		return errors.Join(s.bench.say(saySamePoint), s.show())
	}
	t.draft.Problem = ""
	if len(t.draft.PointsM) < 2 {
		t.draft.PointsM = append(t.draft.PointsM, ptM)
	} else {
		t.draft.PointsM[1] = ptM
	}
	return s.show()
}

func (s *studio) streamPanelClosed(accepted bool) error {
	t := s.stream
	if t == nil {
		return nil
	}
	t.shown = false
	book, studyID, points := t.book, t.study, slices.Clone(t.draft.PointsM)
	endErr := s.endStreamTool()
	if !accepted || len(points) == 0 {
		return errors.Join(endErr, s.show())
	}
	return errors.Join(endErr, s.acceptStreamPoints(book, studyID, points))
}

func (s *studio) acceptStreamPoints(b *openBook, studyID string, points [][3]float64) error {
	if err := errors.Join(s.flush(), s.readAgain(b)); err != nil {
		return errors.Join(err, s.show())
	}
	if !s.bench.inside || s.front != b || b.locked != "" || b.selected != studyID {
		return s.show()
	}
	entry, found := b.book.Find(studyID)
	if !found {
		return s.show()
	}
	count := 1
	if len(points) == 2 {
		count = defaultLineStreams
	}
	candidate := studybook.Stream{
		Name:    freeStreamName(entry.Views.Streams, "Streamlines"),
		PointsM: points,
		Count:   count,
	}
	return s.addNewStream(b, entry, candidate)
}

func (s *studio) addNewStream(b *openBook, entry *studybook.Entry, candidate studybook.Stream) error {
	if program, ok := s.streamRuntime(b, *entry); ok {
		return s.launchStreamSample(b, *entry, candidate, program)
	}
	candidate.ID = entry.Views.NewID()
	entry.Views.Streams = append(entry.Views.Streams, candidate)
	b.row = panels.ViewRow(entry.Study.ID, candidate.ID)
	return s.saveAndShow(b)
}

func (s *studio) streamRuntime(b *openBook, entry studybook.Entry) (foamrun.Runtime, bool) {
	if entry.Views.EffectiveQuantity() == studybook.Shear {
		return nil, false
	}
	if s.display != nil && s.display.key == b.keyOf(entry.Study.ID) && b.lastRun(entry) != nil {
		program, reason := s.programs.toRun()
		return program, reason == ""
	}
	program, reason := s.toSample(b, entry)
	return program, reason == ""
}

func (s *studio) launchStreamSample(b *openBook, entry studybook.Entry, candidate studybook.Stream, program foamrun.Runtime) error {
	key := b.keyOf(entry.Study.ID)
	if s.display == nil || s.display.key != key {
		s.endDisplay()
		s.display = &display{key: key}
	}
	d, last := s.display, b.lastRun(entry)
	of := d.studyFor(entry)
	trial := cloneViews(entry.Views)
	candidate.ID = trial.NewID()
	trial.Streams = append(trial.Streams, candidate)
	targets, missing := planTargets(trial, of)
	carry := d.carryFor(*last)
	job := &viewJob{
		key: key, run: *last, views: trial, targets: targets,
		toSample: uncachedTargets(targets, carry), carry: carry, missing: missing,
		program: program, asked: true,
		pendingStream: &pendingStream{book: b, studyID: entry.Study.ID, stream: candidate, next: trial.Next},
	}
	return errors.Join(s.startSample(job, of), s.show())
}

func (s *studio) applyPendingStream(j *viewJob, made jobResult) error {
	add := j.pendingStream
	if s.front != add.book || add.book.locked != "" {
		return nil
	}
	entry, found := add.book.book.Find(add.studyID)
	if !found {
		return nil
	}
	entry.Views.Next = max(entry.Views.Next, add.next)
	entry.Views.Streams = append(entry.Views.Streams, add.stream)
	add.book.row = panels.ViewRow(add.studyID, add.stream.ID)
	s.display.picture, s.display.cache = made.picture, made.cache
	s.display.cacheRun, s.display.runStudy = j.run, j.study
	s.display.views, s.display.missing = cloneViews(entry.Views), made.missing
	return s.save(add.book)
}

func freeStreamName(streams []studybook.Stream, base string) string {
	if base != "Streamlines" && !slices.ContainsFunc(streams, func(s studybook.Stream) bool { return s.Name == base }) {
		return base
	}
	for n := 1; ; n++ {
		name := fmt.Sprintf("%s %d", base, n)
		if !slices.ContainsFunc(streams, func(s studybook.Stream) bool { return s.Name == name }) {
			return name
		}
	}
}

func openingLabel(openings []panels.OpeningView, patch study.PatchID) string {
	counts := map[string]int{}
	for _, o := range openings {
		sort := openingSort(o.Condition.Kind)
		counts[sort]++
		if o.Patch == patch {
			return fmt.Sprintf("%s %d", sort, counts[sort])
		}
	}
	return "Opening"
}

func openingSort(kind study.ConditionKind) string {
	switch kind {
	case study.ConditionFlowRateInlet, study.ConditionVelocityInlet, study.ConditionTotalPressureInlet:
		return "Inlet"
	case study.ConditionPressureOutlet:
		return "Outlet"
	default:
		return "Opening"
	}
}
