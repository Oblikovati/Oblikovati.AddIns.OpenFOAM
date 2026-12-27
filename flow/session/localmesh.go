// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/hostlink"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

const (
	failedLocalMesh       = "the local mesh size cannot be added"
	failedLocalMeshUI     = "the panel of the local mesh size cannot be shown"
	failedRemoveLocalMesh = "the local mesh size cannot be removed"
	sayPickLocalMesh      = "Click one or more faces of the body, then click OK. Press Escape to cancel."
	sayNoLocalMesh        = "Select a local mesh size in the tree."
	answerStart           = "Start"
)

// localMeshTool holds the task panel and multi-face pick while adding a local mesh size.
type localMeshTool struct {
	book    *openBook
	study   string   // ID
	faces   []string // picked CAD face keys in pick order
	refusal string
	draft   panels.LocalMeshDraft
	shown   bool
	picking bool
	sent    wire.TaskPanelSpec
}

func (s *studio) addLocalMesh() error {
	b, entry, err := s.chosen()
	if entry == nil || err != nil {
		return err
	}
	endErr := s.endPickTools()
	t := &localMeshTool{
		book:  b,
		study: entry.Study.ID,
		draft: panels.NewLocalMeshDraft(entry.Study.Mesh.SurfaceLevel, backgroundCellMFor(b, *entry)),
	}
	s.localMesh = t
	if err := errors.Join(endErr, s.show(), s.beginFacePick(&t.picking, panels.LocalMeshTaskPanel, sayPickLocalMesh)); err != nil {
		return errors.Join(err, s.endLocalMeshTool())
	}
	return nil
}

func backgroundCellMFor(b *openBook, entry studybook.Entry) float64 {
	r, known := b.readingFor(entry)
	if !known {
		return 0
	}
	return r.backgroundCellM(entry.Study)
}

func (s *studio) endLocalMeshTool() error {
	t := s.localMesh
	if t == nil {
		return nil
	}
	s.localMesh = nil
	s.endGraphicPick(&t.picking, panels.LocalMeshTaskPanel, "the pick of faces for a local mesh size did not end")
	if !t.shown {
		return nil
	}
	_, err := s.bench.link.Client().TaskPanels().Close(panels.LocalMeshTaskPanel)
	return err
}

func (s *studio) showLocalMeshTool() error {
	t := s.localMesh
	if t == nil {
		return nil
	}
	entry := s.writableStudy(t.book, t.study)
	if entry == nil {
		return s.endLocalMeshTool()
	}
	t.draft.SurfaceLevel = entry.Study.Mesh.SurfaceLevel
	t.draft.BackgroundCellM = backgroundCellMFor(t.book, *entry)
	t.draft.Problem = cmp.Or(t.refusal, panels.LocalMeshProblem(t.draft))
	return s.sendTaskPanel(&t.shown, &t.sent, panels.LocalMeshPanel(t.draft))
}

func (s *studio) localMeshDraftEdited(control, text string) error {
	t := s.localMesh
	if t == nil {
		return nil
	}
	t.refusal = ""
	t.draft, t.sent = panels.EditLocalMeshDraft(t.draft, control, text), wire.TaskPanelSpec{}
	return s.show()
}

func (s *studio) localMeshPicked(e wire.ViewportPickedEvent) error {
	if e.Cancelled && s.takeCancel(panels.LocalMeshTaskPanel) {
		return nil
	}
	t := s.localMesh
	if e.Cancelled && t != nil {
		t.picking = false
		return errors.Join(s.endLocalMeshTool(), s.show())
	}
	s.clearCancels(panels.LocalMeshTaskPanel)
	if t == nil {
		return nil
	}
	return s.localMeshClicked(t, e.BodyKey, e.FaceKey)
}

func (s *studio) localMeshClicked(t *localMeshTool, bodyKey, faceKey string) error {
	entry := s.writableStudy(t.book, t.study)
	if entry == nil {
		return s.show()
	}
	key, isFace := hostlink.FaceKey(faceKey)
	switch {
	case bodyKey != entry.BodyKey:
		t.refusal = sayOtherBody
		return errors.Join(s.bench.say(sayOtherBody), s.show())
	case !isFace:
		t.refusal = sayUnread
		return errors.Join(s.bench.say(sayUnread), s.show())
	}
	t.refusal = ""
	if !slices.Contains(t.faces, key) {
		t.faces = append(t.faces, key)
		t.draft.Faces = append(t.draft.Faces, faceDraftLabel(entry.Study, key, len(t.faces)))
	}
	return s.show()
}

func (s *studio) localMeshPanelClosed(accepted bool) error {
	t := s.localMesh
	if t == nil {
		return nil
	}
	t.shown = false
	if accepted {
		return s.acceptLocalMesh(t)
	}
	return errors.Join(s.endLocalMeshTool(), s.show())
}

func (s *studio) acceptLocalMesh(t *localMeshTool) error {
	if err := errors.Join(s.flush(), s.readAgain(t.book)); err != nil {
		return errors.Join(err, s.show())
	}
	entry := s.writableStudy(t.book, t.study)
	if entry == nil {
		return errors.Join(s.endLocalMeshTool(), s.show())
	}
	t.draft.SurfaceLevel = entry.Study.Mesh.SurfaceLevel
	t.draft.Problem = cmp.Or(t.refusal, panels.LocalMeshProblem(t.draft))
	if t.draft.Problem != "" {
		return s.show()
	}
	id := t.applyTo(&entry.Study)
	t.book.row = panels.MeshSizeRow(t.study, id)
	return errors.Join(s.endLocalMeshTool(), s.saveAndShow(t.book))
}

func (t *localMeshTool) applyTo(s *study.Study) string {
	patches := make([]study.PatchID, 0, len(t.faces))
	for _, key := range t.faces {
		patches = append(patches, patchForLocalMeshFace(s, key))
	}
	ls := study.LocalMeshSize{
		ID:      freeLocalMeshID(*s),
		Name:    freeLocalMeshName(s.Mesh.LocalSizes),
		Patches: patches,
		Level:   t.draft.Level,
	}
	s.Mesh.LocalSizes = append(s.Mesh.LocalSizes, ls)
	return ls.ID
}

func patchForLocalMeshFace(s *study.Study, faceKey string) study.PatchID {
	for _, o := range s.Openings {
		if o.FaceKey == faceKey && s.IsWholeFace(o) {
			return o.Patch
		}
	}
	return s.BindFace(faceKey)
}

func freeLocalMeshID(s study.Study) string {
	for n := 1; ; n++ {
		id := fmt.Sprintf("M%d", n)
		if !hasLocalMeshSize(s, id) {
			return id
		}
	}
}

func freeLocalMeshName(sizes []study.LocalMeshSize) string {
	for n := 1; ; n++ {
		name := fmt.Sprintf("Local size %d", n)
		if !slices.ContainsFunc(sizes, func(ls study.LocalMeshSize) bool { return ls.Name == name }) {
			return name
		}
	}
}

func hasLocalMeshSize(s study.Study, id string) bool {
	_, found := findLocalMeshSize(s, id)
	return found
}

func findLocalMeshSize(s study.Study, id string) (study.LocalMeshSize, bool) {
	i := slices.IndexFunc(s.Mesh.LocalSizes, func(ls study.LocalMeshSize) bool { return ls.ID == id })
	if i < 0 {
		return study.LocalMeshSize{}, false
	}
	return s.Mesh.LocalSizes[i], true
}

func (s *studio) removeLocalMesh() error {
	b, entry, err := s.chosen()
	if entry == nil || err != nil {
		return err
	}
	id, localID, isLocal := panels.ParseMeshSizeRow(b.row)
	if !isLocal || id != b.selected {
		return s.bench.say(sayNoLocalMesh)
	}
	entry.Study.Mesh.LocalSizes = slices.DeleteFunc(entry.Study.Mesh.LocalSizes, func(ls study.LocalMeshSize) bool {
		return ls.ID == localID
	})
	b.repairSelection()
	return s.saveAndShow(b)
}

// checkMemoryAndEnqueue checks available memory on a worker before enqueueing when
// sizing is already known; otherwise facetsRead checks after reading the part.
func (s *studio) checkMemoryAndEnqueue(b *openBook, entry studybook.Entry, program foamrun.Runtime) error {
	r, known := b.readingFor(entry)
	if !known {
		return s.enqueue(b, entry, program, false)
	}
	size, ok := r.sizing(entry.Study)
	if !ok {
		return s.enqueue(b, entry, program, false)
	}
	docID, studyID := b.document.ID, entry.Study.ID
	coresFn, availFn := s.deps.Cores, s.deps.AvailableMemory
	s.aside("the memory for a run", func() func() {
		ranks := pipeline.DefaultRanks(readCores(coresFn), size.EstimatedCells)
		need := casegen.EstimateMemoryBytes(size, ranks)
		avail, hasAvail := availFn()
		return s.request(failedSolve, func() error {
			return s.afterMemoryCheck(docID, studyID, program, need, avail, hasAvail)
		})
	})
	return nil
}

func (s *studio) afterMemoryCheck(docID uint64, studyID string, program foamrun.Runtime, need, avail int64, hasAvail bool) error {
	b, entry := s.entryForMemorySolve(docID, studyID)
	if entry == nil {
		return nil
	}
	if hasAvail && avail > 0 && need > avail {
		return s.promptHighMemory(docID, studyID, need, avail)
	}
	return s.enqueue(b, *entry, program, true)
}

func (s *studio) entryForMemorySolve(docID uint64, studyID string) (*openBook, *studybook.Entry) {
	b := s.front
	if b == nil || b.document.ID != docID || b.locked != "" {
		return nil, nil
	}
	entry, found := b.book.Find(studyID)
	if !found || s.runs.busy(b.keyOf(studyID)) != nil {
		return nil, nil
	}
	return b, entry
}

func (s *studio) promptHighMemory(docID uint64, studyID string, need, avail int64) error {
	id := fmt.Sprintf("flow.highMemory/%d/%s", docID, studyID)
	s.questions[id] = promptAction{
		failure: failedSolve,
		handle: func(answer string) error {
			if answer != answerStart {
				return nil
			}
			return s.enqueueConfirmedMemory(docID, studyID)
		},
	}
	_, err := s.bench.link.Client().Messages().ShowPrompt(wire.ShowPromptArgs{
		ID: id, Message: highMemoryQuestion(need, avail), Buttons: []string{answerStart, answerCancel}, Default: 1,
	})
	return err
}

func highMemoryQuestion(need, avail int64) string {
	return fmt.Sprintf("This mesh needs approximately %s of memory, and %s is free. Start anyway?",
		panels.MemoryText(need), panels.MemoryText(avail))
}

func (s *studio) enqueueConfirmedMemory(docID uint64, studyID string) error {
	b, entry := s.entryForMemorySolve(docID, studyID)
	if entry == nil {
		return nil
	}
	program, reason := s.programs.toRun()
	if reason != "" {
		return s.bench.say(reason)
	}
	return s.enqueue(b, *entry, program, true)
}
