// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"errors"
	"maps"
	"slices"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/hostlink"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

const (
	// selectionOutline is the highlight set with the faces of the selected row.
	selectionOutline = "flow.selection"
	outlineColor     = "#38bdf8" // the blue of a selection in the design system
)

// drawings is what Flow has in the view of the desktop. The layers belong to a document, and the
// outline belongs to the window.
type drawings struct {
	marks       layer
	result      layer
	mesh        layer
	leak        layer
	preview     layer
	gizmo       gizmo
	insideGizmo gizmo
	outlined    []string // the references of the faces
	outline     bool     // the set can be in the window
}

func newDrawings() drawings {
	return drawings{
		marks:       layer{group: picture.MarksClient},
		result:      layer{group: picture.ResultClient, legend: picture.ResultLegend},
		mesh:        layer{group: picture.MeshClient},
		leak:        layer{group: picture.LeakClient},
		preview:     layer{group: picture.PreviewClient},
		gizmo:       gizmo{group: sectionGizmo},
		insideGizmo: gizmo{group: insideGizmo},
	}
}

// showDrawings makes the view agree with the selected study and the selected row.
func (s *studio) showDrawings() error {
	if !s.bench.inside {
		return nil
	}
	outlineErr := s.bench.showOutline(s.selectedFaces())
	if s.front == nil {
		return outlineErr
	}
	return errors.Join(
		outlineErr,
		s.bench.marks.show(s.bench.link, s.front.document.ID, drawing{graphics: s.marks()}),
		s.showPicture(),
		s.showMeshPicture(),
		s.showLeakPicture(),
		s.showPreviewPicture(),
		s.showSectionHandle(),
		s.showInsideHandle(),
	)
}

func (s *studio) marks() wire.SetClientGraphicsArgs {
	var arrows []picture.Arrow
	var lids []domain.Face
	if entry, found := s.front.book.Find(s.front.selected); found {
		arrows, lids = s.front.marksOf(*entry)
	}
	if lid, arrow, found := s.draftMark(); found {
		arrows, lids = append(arrows, arrow), append(lids, lid)
	}
	return picture.Marks(arrows, lids)
}

// marksOf leaves out an opening whose lid is not known, or not there any more.
func (b *openBook) marksOf(e studybook.Entry) (arrows []picture.Arrow, lids []domain.Face) {
	r, known := b.readingFor(e)
	if !known {
		return nil, nil
	}
	for _, o := range e.Study.Openings {
		lid, measured := r.lids[o.Patch]
		if !measured {
			continue
		}
		lids = append(lids, lid)
		if c, found := e.Study.ConditionOn(o.Patch); found {
			arrows = append(arrows, picture.ArrowAt(lid, c.Kind.IsInlet(), panels.ValueText(c.Value)))
		}
	}
	return arrows, lids
}

// draftMark shows the place that the user selects now, but not one that cannot be an opening.
// An opening with a condition has its own mark already. There is no label before the value is
// correct.
func (s *studio) draftMark() (lid domain.Face, arrow picture.Arrow, found bool) {
	t := s.opening
	if t == nil || t.draft.Selected >= len(t.draft.Loops) || t.draft.Loops[t.draft.Selected].Fault != "" {
		return domain.Face{}, picture.Arrow{}, false
	}
	label := ""
	if panels.OpeningProblem(t.draft) == "" {
		label = panels.ValueText(t.draft.Value)
	}
	lid = t.found[t.draft.Selected].Lid
	return lid, picture.ArrowAt(lid, t.draft.Inlet, label), true
}

// selectedFaces gives the faces of the selected row as references.
func (s *studio) selectedFaces() []string {
	if s.front == nil {
		return nil
	}
	if picked := s.pickingFaces(); len(picked) > 0 {
		return faceReferences(picked)
	}
	entry, found := s.front.book.Find(s.front.selected)
	if !found {
		return nil
	}
	r, known := s.front.readingFor(*entry)
	if !known {
		return nil
	}
	return faceReferences(r.facesOfRow(s.front.row, *entry))
}

type pickedFaceSet struct {
	book  *openBook
	study string
	faces []string
}

func (s *studio) pickingFaces() []string {
	var sets []pickedFaceSet
	if s.force != nil {
		sets = append(sets, pickedFaceSet{s.force.book, s.force.study, s.force.faces})
	}
	if s.wall != nil {
		sets = append(sets, pickedFaceSet{s.wall.book, s.wall.study, s.wall.faces})
	}
	if s.localMesh != nil {
		sets = append(sets, pickedFaceSet{s.localMesh.book, s.localMesh.study, s.localMesh.faces})
	}
	for _, set := range sets {
		if set.book == s.front && set.study == s.front.selected && len(set.faces) > 0 {
			return set.faces
		}
	}
	return nil
}

func faceReferences(keys []string) []string {
	if len(keys) == 0 {
		return nil
	}
	refs := make([]string, len(keys))
	for i, key := range keys {
		refs[i] = hostlink.FaceReference(key)
	}
	return refs
}

// facesOfRow gives the face of an opening, the faces of a force group or local mesh size,
// or all walls without a condition. The other rows have no face.
func (r reading) facesOfRow(row string, e studybook.Entry) []string {
	s := e.Study
	if row == panels.WallsRow(s.ID) {
		return r.defaultWalls(s)
	}
	for _, o := range s.Openings {
		if row == panels.OpeningRow(s.ID, o.Patch) && r.faces[o.FaceKey] {
			return []string{o.FaceKey}
		}
	}
	return r.subRowFaces(row, e)
}

func (r reading) subRowFaces(row string, e studybook.Entry) []string {
	s := e.Study
	if studyID, patch, isWall := panels.ParseWallRow(row); isWall && studyID == s.ID {
		return r.forceFaces(s, []study.PatchID{patch})
	}
	if studyID, localID, isLocal := panels.ParseMeshSizeRow(row); isLocal && studyID == s.ID {
		if ls, ok := findLocalMeshSize(s, localID); ok {
			return r.patchFaces(s, ls.Patches)
		}
	}
	if studyID, viewID, isView := panels.ParseViewRow(row); isView && studyID == s.ID {
		if fg, ok := e.Views.FindForce(viewID); ok {
			return r.forceFaces(s, fg.Walls)
		}
	}
	return nil
}

func (r reading) forceFaces(s study.Study, walls []study.PatchID) []string {
	var keys []string
	for _, f := range s.Faces {
		if slices.Contains(walls, f.Patch) && r.faces[f.FaceKey] {
			keys = append(keys, f.FaceKey)
		}
	}
	return keys
}

func (r reading) patchFaces(s study.Study, patches []study.PatchID) []string {
	keys := r.forceFaces(s, patches)
	for _, o := range s.Openings {
		if slices.Contains(patches, o.Patch) && r.faces[o.FaceKey] && !slices.Contains(keys, o.FaceKey) {
			keys = append(keys, o.FaceKey)
		}
	}
	return keys
}

// defaultWalls are the faces without a condition that are not an opening as a whole.
func (r reading) defaultWalls(s study.Study) []string {
	walls := maps.Clone(r.faces)
	for _, o := range s.Openings {
		if s.IsWholeFace(o) {
			delete(walls, o.FaceKey)
		}
	}
	for _, f := range s.Faces {
		if _, found := s.ConditionOn(f.Patch); found {
			delete(walls, f.FaceKey)
		}
	}
	return slices.Sorted(maps.Keys(walls))
}

func (w *workbench) showOutline(faces []string) error {
	if slices.Equal(faces, w.outlined) {
		return nil
	}
	if err := w.dropOutline(); err != nil || len(faces) == 0 {
		return err
	}
	model := w.link.Client().Model()
	_, err := model.CreateHighlightSet(selectionOutline, outlineColor)
	w.outline = wasSent(err)
	if err != nil {
		return err
	}
	if _, err := model.AddHighlightItems(selectionOutline, faces); err != nil {
		return err
	}
	w.outlined = faces
	return nil
}

// dropOutline reads the list first, because the host refuses the end of an unknown set. A set
// of an earlier session can be there, and the host would refuse a second one with its name.
func (w *workbench) dropOutline() error {
	w.outlined = nil
	model := w.link.Client().Model()
	listed, err := model.HighlightSets()
	if err != nil {
		return err
	}
	if slices.ContainsFunc(listed.Sets, func(h wire.HighlightSetInfo) bool { return h.Name == selectionOutline }) {
		_, err = model.DeleteHighlightSet(selectionOutline)
	}
	w.outline = w.outline && err != nil
	return err
}

// hideLayers is for a document that was behind a different one at the end of the workbench.
func (w *workbench) hideLayers() error {
	return errors.Join(w.marks.hide(w.link), w.result.hide(w.link), w.mesh.hide(w.link), w.leak.hide(w.link), w.preview.hide(w.link), w.gizmo.hide(w.link), w.insideGizmo.hide(w.link))
}

// forgetLayers is for a closed document.
func (w *workbench) forgetLayers(document uint64) {
	delete(w.marks.drawn, document)
	delete(w.result.drawn, document)
	delete(w.mesh.drawn, document)
	delete(w.leak.drawn, document)
	delete(w.preview.drawn, document)
	w.gizmo.forget(document)
	w.insideGizmo.forget(document)
}

// clearDrawings is for the end of the workbench.
func (w *workbench) clearDrawings() error {
	var outlineErr error
	if w.outline {
		outlineErr = w.dropOutline()
	}
	return errors.Join(outlineErr, w.marks.hide(w.link), w.result.wipe(w.link), w.mesh.wipe(w.link), w.leak.wipe(w.link), w.preview.wipe(w.link), w.gizmo.hide(w.link), w.insideGizmo.hide(w.link))
}
