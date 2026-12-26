// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/hostlink"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

const (
	sectionGizmo  = "flow.section"
	sectionHandle = "position"
	cmPerMetre    = 100

	failedSection    = "the section cannot be changed"
	failedRemoveView = "the view cannot be removed"
	sayNoView        = "Select a view in the tree."
)

// dragMove records a provisional section move until its sample succeeds.
type dragMove struct {
	book    *openBook
	studyID string
	viewID  string
	before  [3]float64
	after   [3]float64
}

type dragRefusedError struct{ reason string }

func (e dragRefusedError) Error() string { return e.reason }

// gizmo tracks one manipulator handle group per document so Remove is never sent for a
// group that is not set on the active document.
type gizmo struct {
	group string
	shown map[uint64]wire.ManipulatorHandleSpec // empty ID means set with unknown position
}

func (g *gizmo) show(link hostlink.Link, document uint64, handle *wire.ManipulatorHandleSpec) error {
	before, isShown := g.shown[document]
	if handle == nil {
		if !isShown {
			return nil
		}
		return g.hide(link)
	}
	if isShown && before.ID != "" && reflect.DeepEqual(before, *handle) {
		return nil
	}
	return g.send(link, document, *handle)
}

func (g *gizmo) send(link hostlink.Link, document uint64, handle wire.ManipulatorHandleSpec) error {
	g.note(document, wire.ManipulatorHandleSpec{})
	_, err := link.Client().Manipulators().Set(g.group, []wire.ManipulatorHandleSpec{handle})
	front, found, frontErr := link.ActiveDocument()
	if found {
		g.note(front.ID, wire.ManipulatorHandleSpec{})
	}
	if err = errors.Join(err, frontErr); err != nil {
		return err
	}
	if front.ID != document {
		return g.hide(link)
	}
	g.note(document, handle)
	return nil
}

func (g *gizmo) note(document uint64, handle wire.ManipulatorHandleSpec) {
	if g.shown == nil {
		g.shown = map[uint64]wire.ManipulatorHandleSpec{}
	}
	g.shown[document] = handle
}

// invalidate marks the handle position stale after the host settles a drag.
func (g *gizmo) invalidate(document uint64) {
	if _, isShown := g.shown[document]; isShown {
		g.shown[document] = wire.ManipulatorHandleSpec{}
	}
}

func (g *gizmo) hide(link hostlink.Link) error {
	if len(g.shown) == 0 {
		return nil
	}
	front, found, err := link.ActiveDocument()
	if err != nil || !found {
		return err
	}
	if _, isShown := g.shown[front.ID]; !isShown {
		return nil
	}
	_, err = link.Client().Manipulators().Remove(g.group)
	if err == nil {
		delete(g.shown, front.ID)
	}
	return err
}

func (g *gizmo) forget(document uint64) { delete(g.shown, document) }

// addSection places a section in the middle of the fluid walls (or body box), turns Walls
// off so the section is visible, selects the new row, and starts showing results if solved.
func (s *studio) addSection() error {
	b, entry, err := s.chosen()
	if entry == nil || err != nil {
		return err
	}
	atM, normal := s.newSectionPlacement(b, *entry)
	id := entry.Views.NewID()
	entry.Views.NoWalls = true
	entry.Views.Sections = append(entry.Views.Sections, studybook.Section{
		ID: id, Name: freeSectionName(entry.Views.Sections), AtM: atM, Normal: normal,
	})
	b.row = panels.ViewRow(entry.Study.ID, id)
	saveErr := s.save(b)
	startErr := s.startDisplayIfSolved(b, *entry)
	return errors.Join(saveErr, startErr, s.show())
}

func (s *studio) startDisplayIfSolved(b *openBook, entry studybook.Entry) error {
	key := b.keyOf(entry.Study.ID)
	if s.display != nil && s.display.key == key {
		return nil
	}
	program, reason := s.toSample(b, entry)
	if reason != "" {
		return nil
	}
	s.endMeshView()
	s.endPreview()
	return s.planAndStart(key, *b.lastRun(entry), entry.Study, entry.Views, program, true)
}

func (s *studio) newSectionPlacement(b *openBook, entry studybook.Entry) (atM, normal [3]float64) {
	low, high, ok := s.sectionBox(b, entry)
	if !ok {
		return [3]float64{}, [3]float64{1, 0, 0}
	}
	atM = [3]float64{(low[0] + high[0]) / 2, (low[1] + high[1]) / 2, (low[2] + high[2]) / 2}
	return atM, longestAxis(low, high)
}

func (s *studio) sectionBox(b *openBook, entry studybook.Entry) (low, high domain.Point, ok bool) {
	if low, high, ok := s.wallsSampleBox(b.keyOf(entry.Study.ID)); ok {
		return low, high, true
	}
	if r, known := b.readingFor(entry); known && r.surface != nil {
		return r.surface.Min, r.surface.Max, true
	}
	return s.bodyRangeBoxM(entry.BodyKey)
}

func (s *studio) wallsSampleBox(key runKey) (low, high domain.Point, ok bool) {
	if s.display == nil || s.display.key != key || s.display.cache == nil {
		return domain.Point{}, domain.Point{}, false
	}
	for _, shear := range []bool{false, true} {
		sample, found := s.display.cache[sampleKey{id: wallsSample, shear: shear}]
		if found && len(sample.shape.Points) > 0 {
			return pointsBox(sample.shape.Points)
		}
	}
	return domain.Point{}, domain.Point{}, false
}

func pointsBox(points [][3]float64) (low, high domain.Point, ok bool) {
	low, high = domain.Point(points[0]), domain.Point(points[0])
	for _, p := range points[1:] {
		for axis := range 3 {
			low[axis], high[axis] = min(low[axis], p[axis]), max(high[axis], p[axis])
		}
	}
	return low, high, true
}

func (s *studio) bodyRangeBoxM(bodyKey string) (low, high domain.Point, ok bool) {
	if bodyKey == "" {
		return domain.Point{}, domain.Point{}, false
	}
	box, err := s.bench.link.Client().Body().RangeBox(wire.BodyRangeBoxArgs{BodyKey: bodyKey})
	if err != nil || len(box.Min) != 3 || len(box.Max) != 3 {
		return domain.Point{}, domain.Point{}, false
	}
	for axis := range 3 {
		low[axis], high[axis] = box.Min[axis]/cmPerMetre, box.Max[axis]/cmPerMetre
	}
	return low, high, true
}

func longestAxis(low, high domain.Point) [3]float64 {
	dx, dy, dz := high[0]-low[0], high[1]-low[1], high[2]-low[2]
	if dy > dx && dy >= dz {
		return [3]float64{0, 1, 0}
	}
	if dz > dx && dz > dy {
		return [3]float64{0, 0, 1}
	}
	return [3]float64{1, 0, 0}
}

func freeSectionName(sections []studybook.Section) string {
	for n := 1; ; n++ {
		name := fmt.Sprintf("Section %d", n)
		if !slices.ContainsFunc(sections, func(s studybook.Section) bool { return s.Name == name }) {
			return name
		}
	}
}

func (s *studio) removeRow() error {
	if s.front == nil {
		return s.removeOpening()
	}
	if _, _, isView := panels.ParseViewRow(s.front.row); isView {
		return s.removeView()
	}
	if _, _, isWall := panels.ParseWallRow(s.front.row); isWall {
		return s.removeWallCondition()
	}
	if _, _, isLocal := panels.ParseMeshSizeRow(s.front.row); isLocal {
		return s.removeLocalMesh()
	}
	return s.removeOpening()
}

func (s *studio) removeView() error {
	b, entry, err := s.chosen()
	if entry == nil || err != nil {
		return err
	}
	studyID, viewID, isView := panels.ParseViewRow(b.row)
	if !isView || studyID != b.selected || !entry.Views.Remove(viewID) {
		return s.bench.say(sayNoView)
	}
	b.forgetViewTexts(entry.Study.ID, viewID)
	s.removeViewValues(b, entry, viewID)
	b.repairSelection()
	return s.saveAndShow(b)
}

func (s *studio) sectionDragged(e wire.ManipulatorDragEvent) error {
	return s.finishGizmoDrag(&s.bench.gizmo, func(b *openBook) error {
		return s.startSectionDrag(b, e.Position)
	})
}

func (s *studio) finishGizmoDrag(g *gizmo, apply func(*openBook) error) error {
	b := s.front
	if !s.bench.inside || b == nil {
		return nil
	}
	g.invalidate(b.document.ID)
	if err := s.flush(); err != nil {
		return errors.Join(err, s.show())
	}
	if b.locked != "" {
		return errors.Join(s.bench.say(b.locked), s.show())
	}
	return apply(b)
}

func (s *studio) startSectionDrag(b *openBook, posCm types.Point) error {
	entry, sec, ok := s.activeSection()
	if !ok {
		return s.show()
	}
	n, valid := unitDirection(sec.Normal)
	if !valid {
		return s.show()
	}
	posM := [3]float64{posCm.X / cmPerMetre, posCm.Y / cmPerMetre, posCm.Z / cmPerMetre}
	after := projectAlong(sec.AtM, n, posM)
	if after == sec.AtM {
		return s.show()
	}
	return s.launchDragSample(b, *entry, *sec, after)
}

func (s *studio) launchDragSample(b *openBook, entry studybook.Entry, sec studybook.Section, after [3]float64) error {
	d, last := s.display, b.lastRun(entry)
	if d == nil || last == nil {
		return s.show()
	}
	program, reason := s.programs.toRun()
	if reason != "" {
		return errors.Join(s.bench.say(reason), s.show())
	}
	of := d.studyFor(entry)
	job := d.dragJob(b, entry, sec, after, *last, of, program)
	return errors.Join(s.startSample(job, of), s.show())
}

func (d *display) dragJob(b *openBook, entry studybook.Entry, sec studybook.Section, after [3]float64, last studybook.RunSummary, of study.Study, program foamrun.Runtime) *viewJob {
	trial := cloneViews(entry.Views)
	if moved, found := trial.FindSection(sec.ID); found {
		moved.AtM = after
	}
	targets, missing := planTargets(trial, of)
	carry := d.carryFor(last)
	return &viewJob{
		key: d.key, run: last, views: trial, targets: targets,
		toSample: uncachedTargets(targets, carry), carry: carry, missing: missing,
		program: program, asked: true,
		drag: &dragMove{book: b, studyID: entry.Study.ID, viewID: sec.ID, before: sec.AtM, after: after},
	}
}

func (s *studio) applyDragResult(j *viewJob, made jobResult) error {
	move := j.drag
	if s.front != move.book || move.book.locked != "" {
		return nil
	}
	entry, found := move.book.book.Find(move.studyID)
	if !found {
		return nil
	}
	sec, exists := entry.Views.FindSection(move.viewID)
	if !exists || sec.AtM != move.before {
		return nil
	}
	sec.AtM = move.after
	delete(move.book.texts[move.studyID], panels.SectionPositionControl(move.viewID))
	s.display.picture, s.display.cache = made.picture, made.cache
	s.display.cacheRun, s.display.runStudy = j.run, j.study
	s.display.views, s.display.missing = cloneViews(entry.Views), made.missing
	return s.save(move.book)
}

func (s *studio) showSectionHandle() error {
	if s.front == nil {
		return nil
	}
	return s.bench.gizmo.show(s.bench.link, s.front.document.ID, s.sectionHandleSpec())
}

func (s *studio) sectionHandleSpec() *wire.ManipulatorHandleSpec {
	_, sec, ok := s.activeSection()
	if !ok {
		return nil
	}
	n, valid := unitDirection(sec.Normal)
	if !valid {
		return nil
	}
	return &wire.ManipulatorHandleSpec{
		ID: sectionHandle,
		Position: types.Point{
			X: sec.AtM[0] * cmPerMetre,
			Y: sec.AtM[1] * cmPerMetre,
			Z: sec.AtM[2] * cmPerMetre,
		},
		Direction: &types.UnitVector{X: n[0], Y: n[1], Z: n[2]},
		Label:     cmp.Or(sec.Name, sec.ID),
		RadiusPx:  12,
	}
}

// activeSection returns the selected section when its handle may be shown in the viewport.
func (s *studio) activeSection() (*studybook.Entry, *studybook.Section, bool) {
	b := s.front
	if !s.bench.inside || b == nil || s.display == nil {
		return nil, nil, false
	}
	studyID, viewID, isView := panels.ParseViewRow(b.row)
	if !isView || studyID != b.selected || s.display.key != b.keyOf(studyID) {
		return nil, nil, false
	}
	entry, found := b.book.Find(studyID)
	if !found || entry.Views.EffectiveQuantity() == studybook.Shear {
		return nil, nil, false
	}
	sec, exists := entry.Views.FindSection(viewID)
	return entry, sec, exists
}

func unitDirection(v [3]float64) ([3]float64, bool) {
	length := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if !(length > 0) || math.IsInf(length, 0) {
		return [3]float64{}, false
	}
	return [3]float64{v[0] / length, v[1] / length, v[2] / length}, true
}

func projectAlong(origin, unitNormal, target [3]float64) [3]float64 {
	delta := (target[0]-origin[0])*unitNormal[0] +
		(target[1]-origin[1])*unitNormal[1] +
		(target[2]-origin[2])*unitNormal[2]
	return [3]float64{
		origin[0] + delta*unitNormal[0],
		origin[1] + delta*unitNormal[1],
		origin[2] + delta*unitNormal[2],
	}
}

func singleLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return line
}
