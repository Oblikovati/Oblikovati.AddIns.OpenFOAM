// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"errors"
	"fmt"
	"slices"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/hostlink"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

const (
	failedForce  = "the force group cannot be added"
	sayPickForce = "Click one or more faces of the body, then click OK. Press Escape to cancel."
)

// forceTool holds the task panel and multi-face pick while creating a force group.
type forceTool struct {
	book    *openBook
	study   string   // ID
	faces   []string // picked CAD face keys in pick order
	draft   panels.ForceDraft
	shown   bool
	picking bool
	sent    wire.TaskPanelSpec
}

func (s *studio) addForce() error {
	b, entry, err := s.chosen()
	if entry == nil || err != nil {
		return err
	}
	endErr := errors.Join(s.endOpening(), s.endStreamTool(), s.endProbeTool(), s.endForceTool())
	t := &forceTool{book: b, study: entry.Study.ID}
	s.force = t
	if err := errors.Join(endErr, s.show(), s.beginForcePick(t)); err != nil {
		return errors.Join(err, s.endForceTool())
	}
	return nil
}

func (s *studio) beginForcePick(t *forceTool) error {
	if t.picking {
		return nil
	}
	_, err := s.bench.link.Client().Interaction().BeginPick(wire.BeginPickArgs{
		PickID: panels.ForceTaskPanel, Prompt: sayPickForce, Accepts: []string{"face"}, Multi: true,
	})
	t.picking = wasSent(err)
	if err == nil {
		s.bench.said = sayPickForce
	}
	return err
}

func (s *studio) endForceTool() error {
	t := s.force
	if t == nil {
		return nil
	}
	s.force = nil
	s.endGraphicPick(&t.picking, panels.ForceTaskPanel, "the pick of faces for a force group did not end")
	if !t.shown {
		return nil
	}
	_, err := s.bench.link.Client().TaskPanels().Close(panels.ForceTaskPanel)
	return err
}

func (s *studio) studyOfForce(t *forceTool) (*studybook.Entry, bool) {
	b := t.book
	if !s.bench.inside || s.front != b || b.locked != "" || b.selected != t.study {
		return nil, false
	}
	return b.book.Find(t.study)
}

func (s *studio) showForceTool() error {
	t := s.force
	if t == nil {
		return nil
	}
	if _, open := s.studyOfForce(t); !open {
		return s.endForceTool()
	}
	return s.sendTaskPanel(&t.shown, &t.sent, panels.ForcePanel(t.draft))
}

func (s *studio) forcePicked(e wire.ViewportPickedEvent) error {
	if e.Cancelled && s.takeCancel(panels.ForceTaskPanel) {
		return nil
	}
	t := s.force
	if e.Cancelled && t != nil {
		t.picking = false
		return errors.Join(s.endForceTool(), s.show())
	}
	s.clearCancels(panels.ForceTaskPanel)
	if t == nil {
		return nil
	}
	return s.forceClicked(t, e.BodyKey, e.FaceKey)
}

func (s *studio) forceClicked(t *forceTool, bodyKey, faceKey string) error {
	entry, open := s.studyOfForce(t)
	if !open {
		return s.show()
	}
	key, isFace := hostlink.FaceKey(faceKey)
	switch {
	case bodyKey != entry.BodyKey:
		t.draft.Problem = sayOtherBody
		return errors.Join(s.bench.say(sayOtherBody), s.show())
	case !isFace:
		t.draft.Problem = sayUnread
		return errors.Join(s.bench.say(sayUnread), s.show())
	}
	t.draft.Problem = ""
	if !slices.Contains(t.faces, key) {
		t.faces = append(t.faces, key)
		t.draft.Faces = append(t.draft.Faces, faceDraftLabel(entry.Study, key, len(t.faces)))
	}
	return s.show()
}

func faceDraftLabel(s study.Study, faceKey string, index int) string {
	for _, f := range s.Faces {
		if f.FaceKey == faceKey {
			return panels.FaceLabel(f.Patch)
		}
	}
	return fmt.Sprintf("Face %d", index)
}

type forcePick struct {
	book    *openBook
	studyID string
	faces   []string
}

func (s *studio) forcePanelClosed(accepted bool) error {
	t := s.force
	if t == nil {
		return nil
	}
	t.shown = false
	picked := forcePick{t.book, t.study, slices.Clone(t.faces)}
	endErr := s.endForceTool()
	if !accepted || len(picked.faces) == 0 {
		return errors.Join(endErr, s.show())
	}
	return errors.Join(endErr, s.acceptForce(picked))
}

func (s *studio) acceptForce(picked forcePick) error {
	if err := errors.Join(s.flush(), s.readAgain(picked.book)); err != nil {
		return errors.Join(err, s.show())
	}
	entry := s.writableStudy(picked.book, picked.studyID)
	if entry == nil {
		return s.show()
	}
	walls := make([]study.PatchID, 0, len(picked.faces))
	for _, key := range picked.faces {
		walls = append(walls, entry.Study.BindFace(key))
	}
	fg := studybook.ForceGroup{
		ID: entry.Views.NewID(), Name: freeForceName(entry.Views.Forces),
		Walls: walls, Axis: [3]float64{1, 0, 0},
	}
	entry.Views.Forces = append(entry.Views.Forces, fg)
	picked.book.row = panels.ViewRow(picked.studyID, fg.ID)
	saveErr := s.save(picked.book)
	startErr := s.startDisplayIfSolved(picked.book, *entry)
	return errors.Join(saveErr, startErr, s.show())
}

func freeForceName(forces []studybook.ForceGroup) string {
	for n := 1; ; n++ {
		name := fmt.Sprintf("Force %d", n)
		if !slices.ContainsFunc(forces, func(f studybook.ForceGroup) bool { return f.Name == name }) {
			return name
		}
	}
}
