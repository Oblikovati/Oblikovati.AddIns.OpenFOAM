// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"errors"
	"reflect"
	"slices"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/hostlink"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
)

const (
	sayPick        = "Click the face around the opening. Press Escape to cancel."
	sayOtherBody   = "This face is on a different body. Click a face of the body of this study."
	sayReading     = "Flow reads this face."
	sayUnread      = "Flow cannot read this face. Click it again."
	sayFaceGone    = "This face is not in the part any more. Click a different face."
	sayNoOpeningIn = "There is no opening in this face. Click the face around the opening, or the wall in it. " +
		"Flow cannot close an opening when both of them have two or more parts. " +
		"If the body is the fluid, first select \"The body\" in the inspector."
	failedPick      = "the face cannot be read"
	failedOpeningUI = "the panel of the opening cannot be shown"
)

// beginPick asks the user for faces. The window has one pick for all add-ins, and it tells
// the end of a pick with an event.
func (s *studio) beginPick(t *openingTool) error {
	if t.picking {
		return nil
	}
	_, err := s.bench.link.Client().Interaction().BeginPick(wire.BeginPickArgs{
		PickID: panels.OpeningTaskPanel, Prompt: sayPick, Accepts: []string{"face"}, Multi: true,
	})
	t.picking = wasSent(err)
	if err == nil {
		s.bench.said = sayPick // the window shows the prompt in the status bar
	}
	return err
}

// endPick also makes an event. It can come after the start of the next tool, so picked must
// know that it is from Flow. A pick that a different add-in took is not there any more, and its
// event is on the way.
func (s *studio) endPick(t *openingTool) {
	if !t.picking {
		return
	}
	t.picking = false
	if _, err := s.bench.link.Client().Interaction().CancelPick(panels.OpeningTaskPanel); err != nil {
		s.deps.Log.Warn("the pick of a face did not end", "error", err)
		return
	}
	s.noteCancel(panels.OpeningTaskPanel)
}

func (s *studio) beginFacePick(picking *bool, pickID, prompt string) error {
	return s.beginPickKind(picking, pickID, prompt, "face")
}

func (s *studio) beginGraphicPick(picking *bool, pickID, prompt string) error {
	return s.beginPickKind(picking, pickID, prompt, "clientGraphics")
}

func (s *studio) beginPickKind(picking *bool, pickID, prompt, accepts string) error {
	if *picking {
		return nil
	}
	_, err := s.bench.link.Client().Interaction().BeginPick(wire.BeginPickArgs{
		PickID: pickID, Prompt: prompt, Accepts: []string{accepts}, Multi: true,
	})
	*picking = wasSent(err)
	if err == nil {
		s.bench.said = prompt
	}
	return err
}

func (s *studio) endGraphicPick(picking *bool, pickID, warn string) {
	if !*picking {
		return
	}
	*picking = false
	if _, err := s.bench.link.Client().Interaction().CancelPick(pickID); err != nil {
		s.deps.Log.Warn(warn, "error", err)
		return
	}
	s.noteCancel(pickID)
}

func (s *studio) noteCancel(pickID string) {
	if s.ownCancels == nil {
		s.ownCancels = map[string]int{}
	}
	s.ownCancels[pickID]++
}

func (s *studio) takeCancel(pickID string) bool {
	if s.ownCancels[pickID] <= 0 {
		return false
	}
	s.ownCancels[pickID]--
	return true
}

func (s *studio) clearCancels(pickID string) { delete(s.ownCancels, pickID) }

// sendTaskPanel shows or updates a task panel when it differs from the last sent spec.
func (s *studio) sendTaskPanel(shown *bool, sent *wire.TaskPanelSpec, panel wire.TaskPanelSpec) error {
	if *shown && reflect.DeepEqual(panel, *sent) {
		return nil
	}
	taskPanels := s.bench.link.Client().TaskPanels()
	send := taskPanels.Show
	if *shown {
		send = taskPanels.Update
	}
	_, err := send(panel)
	*shown, *sent = *shown || wasSent(err), wire.TaskPanelSpec{}
	if err == nil {
		*sent = panel
	}
	return err
}

// picked takes a click on a face, or the end of the pick: Escape, or a pick of a different
// add-in.
func (s *studio) picked(e wire.ViewportPickedEvent) error {
	if e.Cancelled && s.takeCancel(panels.OpeningTaskPanel) {
		return nil
	}
	t := s.opening
	if e.Cancelled && t != nil {
		t.picking = false
		return errors.Join(s.endOpening(), s.show())
	}
	s.clearCancels(panels.OpeningTaskPanel) // the events come in their order, so no earlier end is on the way
	if t == nil {
		return nil
	}
	return s.clicked(t, e.BodyKey, e.FaceKey)
}

func (s *studio) clicked(t *openingTool, bodyKey, faceKey string) error {
	entry, open := s.studyOf(t)
	if !open {
		return s.show()
	}
	t.reads++
	key, isFace := hostlink.FaceKey(faceKey)
	t.face, t.isNew = "", true
	switch {
	case bodyKey != entry.BodyKey:
		t.setPlaces(nil, sayOtherBody)
	case !isFace:
		t.setPlaces(nil, sayUnread)
	default:
		t.face = key
		t.setPlaces(nil, sayReading)
		s.readFace(t)
	}
	return s.show()
}

// readFace finds the openings of the clicked face in a worker. The result of an earlier click
// is worthless.
func (s *studio) readFace(t *openingTool) {
	entry, open := s.studyOf(t)
	if !open || t.face == "" {
		return
	}
	t.reads++
	number, face, link, document := t.reads, t.face, s.bench.link, t.book.document.ID
	of := t.book.basisOf(*entry)
	t.domain = of.shape.Domain
	s.aside("the openings of a face", func() func() {
		found, refusal, err := openingsOf(link, document, of, face)
		return s.request(failedPick, func() error {
			if s.opening != t || t.reads != number {
				return nil
			}
			t.setPlaces(found, refusal)
			return errors.Join(err, s.show())
		})
	})
}

// openingsOf runs in a worker. The refusal is for the user, and "" when the face has an
// opening. The second reading has facets that are fine enough for the openings of the first
// one, so that the diameter and the witness are correct.
func openingsOf(link hostlink.Link, document uint64, of basis, face string) (found []domain.Candidate, refusal string, err error) {
	for range 2 {
		snap, err := readShape(link, of)
		if err != nil {
			return nil, sayUnread, err
		}
		if !slices.ContainsFunc(snap.Faces, func(f domain.Face) bool { return f.Key == face }) {
			return nil, sayFaceGone, nil
		}
		if found, err = domain.OpeningsAt(snap, face, of.shape.Domain); err != nil {
			return nil, sayUnread, err
		}
		of.shape = withOpenings(of.shape, found)
	}
	if len(found) == 0 {
		return nil, sayNoOpeningIn, nil
	}
	if inFront, err := isInFront(link, document); err != nil || !inFront {
		return nil, sayUnread, err
	}
	return found, "", nil
}

func withOpenings(shape study.Study, found []domain.Candidate) study.Study {
	shape.Openings = slices.Clone(shape.Openings)
	for _, c := range found {
		if c.Fault == nil {
			shape.AddOpening(c.Opening.FaceKey, c.Opening.Loop)
		}
	}
	return shape
}
