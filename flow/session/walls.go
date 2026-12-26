// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"time"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/hostlink"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

const (
	failedWall         = "the wall condition cannot be added"
	failedWallUI       = "the panel of the wall condition cannot be shown"
	sayPickWall        = "Click one or more wall faces of the body, then click OK. Press Escape to cancel."
	sayIsOpening       = "This face is an opening. Click a wall face of the body."
	sayNoWallCondition = "Select a wall condition in the tree."
)

// wallTool holds the task panel and multi-face pick while adding a wall condition.
type wallTool struct {
	book    *openBook
	study   string                 // ID
	faces   []string               // picked CAD face keys in pick order
	axes    map[string]domain.Axis // CAD cylinder/cone axes read for picked faces
	queried map[string]bool        // face keys already queried for axes
	refusal string                 // refusal from the last click, or ""
	draft   panels.WallDraft
	shown   bool
	picking bool
	pause   *time.Timer
	sent    wire.TaskPanelSpec
}

func (s *studio) addWallCondition() error {
	b, entry, err := s.chosen()
	if entry == nil || err != nil {
		return err
	}
	endErr := errors.Join(s.endOpening(), s.endWallTool(), s.endStreamTool(), s.endProbeTool(), s.endForceTool())
	t := &wallTool{
		book: b, study: entry.Study.ID, draft: panels.NewWallDraft(),
		axes: map[string]domain.Axis{}, queried: map[string]bool{},
	}
	s.wall = t
	if err := errors.Join(endErr, s.show(), s.beginFacePick(&t.picking, panels.WallTaskPanel, sayPickWall)); err != nil {
		return errors.Join(err, s.endWallTool())
	}
	return nil
}

func (s *studio) endWallTool() error {
	t := s.wall
	if t == nil {
		return nil
	}
	s.wall = nil
	t.stopPause()
	s.endGraphicPick(&t.picking, panels.WallTaskPanel, "the pick of wall faces did not end")
	if !t.shown {
		return nil
	}
	_, err := s.bench.link.Client().TaskPanels().Close(panels.WallTaskPanel)
	return err
}

func (t *wallTool) stopPause() {
	if t.pause != nil {
		t.pause.Stop()
		t.pause = nil
	}
}

func (s *studio) showWallTool() error {
	t := s.wall
	if t == nil {
		return nil
	}
	if s.writableStudy(t.book, t.study) == nil {
		return s.endWallTool()
	}
	t.draft.Problem = cmp.Or(t.refusal, panels.WallProblem(t.draft))
	if t.pause != nil {
		return nil
	}
	return s.sendTaskPanel(&t.shown, &t.sent, panels.WallPanel(t.draft))
}

func (s *studio) wallDraftEdited(control, text string) error {
	t := s.wall
	if t == nil {
		return nil
	}
	t.refusal = ""
	t.draft, t.sent = panels.EditWallDraft(t.draft, control, text), wire.TaskPanelSpec{}
	if control == panels.ControlWallDraftValue {
		s.restart(&t.pause, typingPause, failedWallUI, s.show)
		return nil
	}
	return s.show()
}

func (s *studio) wallPicked(e wire.ViewportPickedEvent) error {
	if e.Cancelled && s.takeCancel(panels.WallTaskPanel) {
		return nil
	}
	t := s.wall
	if e.Cancelled && t != nil {
		t.picking = false
		return errors.Join(s.endWallTool(), s.show())
	}
	s.clearCancels(panels.WallTaskPanel)
	if t == nil {
		return nil
	}
	return s.wallClicked(t, e.BodyKey, e.FaceKey)
}

func (s *studio) wallClicked(t *wallTool, bodyKey, faceKey string) error {
	entry := s.writableStudy(t.book, t.study)
	if entry == nil {
		return s.show()
	}
	key, refusal := checkWallFaceClick(*entry, bodyKey, faceKey)
	if refusal != "" {
		t.refusal = refusal
		return errors.Join(s.bench.say(refusal), s.show())
	}
	t.refusal = ""
	if !slices.Contains(t.faces, key) {
		t.addFace(*entry, key)
		s.readWallFaceAxis(t, entry.BodyKey, key)
	}
	return s.show()
}

func checkWallFaceClick(entry studybook.Entry, bodyKey, faceKey string) (key, refusal string) {
	key, isFace := hostlink.FaceKey(faceKey)
	switch {
	case bodyKey != entry.BodyKey:
		return "", sayOtherBody
	case !isFace:
		return "", sayUnread
	case isWholeFaceOpening(entry.Study, key):
		return "", sayIsOpening
	}
	return key, ""
}

func isWholeFaceOpening(s study.Study, faceKey string) bool {
	return slices.ContainsFunc(s.Openings, func(o study.Opening) bool {
		return o.FaceKey == faceKey && s.IsWholeFace(o)
	})
}

func (t *wallTool) addFace(entry studybook.Entry, key string) {
	t.faces = append(t.faces, key)
	face := panels.WallFaceDraft{Label: faceDraftLabel(entry.Study, key, len(t.faces))}
	if r, ok := t.book.readingFor(entry); ok {
		if ax, has := r.faceAxes[key]; has {
			t.axes[key], t.queried[key] = ax, true
			face.Axis = &ax
		}
	}
	t.draft.Faces = append(t.draft.Faces, face)
	t.draft = panels.SyncWallDraftAxis(t.draft)
}

func (s *studio) readWallFaceAxis(t *wallTool, bodyKey, key string) {
	if t.queried[key] {
		return
	}
	t.queried[key] = true
	link, document := s.bench.link, t.book.document.ID
	s.aside("the axis of a wall face", func() func() {
		axes, err := readWallAxis(link, document, bodyKey, key)
		return s.request(failedPick, func() error {
			if s.wall != t || err != nil {
				return err
			}
			t.applyAxis(key, axes[key], len(axes) > 0)
			return s.show()
		})
	})
}

func readWallAxis(link hostlink.Link, document uint64, bodyKey, key string) (map[string]domain.Axis, error) {
	axes, err := link.ReadFaceAxes(bodyKey, []string{key})
	if err != nil {
		return nil, err
	}
	if inFront, frontErr := isInFront(link, document); frontErr != nil || !inFront {
		return nil, frontErr
	}
	return axes, nil
}

func (t *wallTool) applyAxis(key string, ax domain.Axis, has bool) {
	if !has {
		return
	}
	t.axes[key] = ax
	if i := slices.Index(t.faces, key); i >= 0 && i < len(t.draft.Faces) {
		copyAxis := ax
		t.draft.Faces[i].Axis = &copyAxis
		t.draft = panels.SyncWallDraftAxis(t.draft)
	}
}

func (s *studio) wallPanelClosed(accepted bool) error {
	t := s.wall
	if t == nil {
		return nil
	}
	t.stopPause()
	t.shown = false
	if accepted {
		return s.acceptWall(t)
	}
	return errors.Join(s.endWallTool(), s.show())
}

func (s *studio) acceptWall(t *wallTool) error {
	if err := errors.Join(s.flush(), s.readAgain(t.book)); err != nil {
		return errors.Join(err, s.show())
	}
	entry := s.writableStudy(t.book, t.study)
	if entry == nil {
		return errors.Join(s.endWallTool(), s.show())
	}
	t.draft.Problem = cmp.Or(t.refusal, panels.WallProblem(t.draft))
	if t.draft.Problem != "" {
		return s.show()
	}
	lastPatch := t.applyTo(entry)
	t.book.forgetTexts(entry.Study)
	t.book.row = panels.WallRow(t.study, lastPatch)
	return errors.Join(s.endWallTool(), s.saveAndShow(t.book))
}

func (t *wallTool) applyTo(entry *studybook.Entry) study.PatchID {
	var lastPatch study.PatchID
	for _, key := range t.faces {
		patch := entry.Study.BindFace(key)
		setWallCondition(&entry.Study, patch, t.draft)
		lastPatch = patch
	}
	t.seedReadingAxes()
	return lastPatch
}

func (t *wallTool) seedReadingAxes() {
	if len(t.axes) == 0 {
		return
	}
	r, ok := t.book.readings[t.study]
	if !ok {
		return
	}
	if r.faceAxes == nil {
		r.faceAxes = map[string]domain.Axis{}
	}
	for key, ax := range t.axes {
		r.faceAxes[key] = ax
	}
	t.book.readings[t.study] = r
}

func setWallCondition(s *study.Study, patch study.PatchID, draft panels.WallDraft) {
	cond := wallConditionFromDraft(patch, draft)
	i := slices.IndexFunc(s.Conditions, func(c study.Condition) bool { return c.Patch == patch && c.Kind.IsWall() })
	if i >= 0 {
		cond.ID = s.Conditions[i].ID
		s.Conditions[i] = cond
		return
	}
	cond.ID = freeWallConditionID(*s)
	s.Conditions = append(s.Conditions, cond)
}

func wallConditionFromDraft(patch study.PatchID, draft panels.WallDraft) study.Condition {
	c := study.Condition{Kind: draft.Kind, Patch: patch}
	if draft.Kind == study.ConditionSlipWall {
		return c
	}
	c.Value, c.Direction = draft.Value, draft.Direction
	if draft.Kind == study.ConditionRotatingWall {
		c.Origin = draft.Origin
	}
	return c
}

func freeWallConditionID(s study.Study) string {
	for n := 1; ; n++ {
		id := fmt.Sprintf("W%d", n)
		if !slices.ContainsFunc(s.Conditions, func(c study.Condition) bool { return c.ID == id }) {
			return id
		}
	}
}

func (s *studio) removeCondition() error {
	if s.front != nil {
		if _, _, isWall := panels.ParseWallRow(s.front.row); isWall {
			return s.removeWallCondition()
		}
	}
	return s.removeOpening()
}

func (s *studio) removeWallCondition() error {
	b, entry, err := s.chosen()
	if entry == nil || err != nil {
		return err
	}
	id, patch, isWall := panels.ParseWallRow(b.row)
	if !isWall || id != b.selected {
		return s.bench.say(sayNoWallCondition)
	}
	entry.Study.Conditions = slices.DeleteFunc(entry.Study.Conditions, func(c study.Condition) bool {
		return c.Patch == patch && c.Kind.IsWall()
	})
	b.forgetTexts(entry.Study)
	b.repairSelection()
	return s.saveAndShow(b)
}
