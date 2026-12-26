// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"errors"
	"math"
	"reflect"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/hostlink"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

const (
	insideGizmo   = "flow.insidePoint"
	insideHandle  = "inside"
	failedPreview = "the domain preview cannot be shown"
)

// previewView tracks the assembled fluid surface and automatic inside point
// currently previewed for one study.
type previewView struct {
	key      runKey
	tried    basis
	loading  bool
	ready    bool
	snap     domain.Snapshot
	surface  domain.Surface
	autoCell float64
	autoPt   *domain.Point
}

type previewGeometry struct {
	snap    domain.Snapshot
	surface domain.Surface
	ok      bool
}

func (s *studio) previewDomain() error {
	b, entry, err := s.selectedStudy()
	if entry == nil || err != nil {
		return err
	}
	s.endDisplay()
	s.endMeshView()
	key := b.keyOf(entry.Study.ID)
	if s.preview == nil || s.preview.key != key {
		s.preview = &previewView{key: key}
	}
	return s.show()
}

func (s *studio) hidePreview() error {
	s.endPreview()
	return s.show()
}

func (s *studio) resetInsidePoint() error {
	b, entry, err := s.chosen()
	if entry == nil || err != nil {
		return err
	}
	entry.Study.InsidePointM = nil
	forgetInsideTexts(b, entry.Study.ID)
	return s.saveAndShow(b)
}

func forgetInsideTexts(b *openBook, studyID string) {
	delete(b.texts[studyID], panels.ControlInsideX)
	delete(b.texts[studyID], panels.ControlInsideY)
	delete(b.texts[studyID], panels.ControlInsideZ)
}

func (s *studio) endPreview() { s.preview = nil }

func (s *studio) previewActive() bool {
	return s.preview != nil && s.front != nil && s.preview.key == s.front.keyOf(s.front.selected)
}

// reviewPreview clears preview when the user leaves the study/document, starts
// reading geometry when the study basis changed, and keeps the automatic inside point fresh.
func (s *studio) reviewPreview() {
	p := s.preview
	if p == nil {
		return
	}
	entry := s.entryInFront(p.key)
	if entry == nil {
		s.endPreview()
		return
	}
	of := s.front.basisOf(*entry)
	if !p.loading && !reflect.DeepEqual(p.tried, of) {
		s.startPreviewRead(s.front, entry.Study.ID, of)
	}
	if p.ready {
		p.refreshAuto(*entry)
	}
}

func (s *studio) startPreviewRead(b *openBook, id string, of basis) {
	p := s.preview
	p.loading, p.tried = true, of
	link, document := s.bench.link, b.document.ID
	s.aside("the preview of the domain", func() func() {
		got, inFront, err := readPreviewGeometry(link, document, of)
		return s.request(failedPreview, func() error {
			return s.applyPreviewRead(b, id, of, got, inFront, err)
		})
	})
}

func (s *studio) applyPreviewRead(b *openBook, id string, of basis, got previewGeometry, inFront bool, err error) error {
	p := s.preview
	if p == nil || p.key != b.keyOf(id) {
		return nil
	}
	p.loading = false
	if !inFront {
		p.tried = basis{}
		return nil
	}
	if !b.isFor(id, of) {
		return s.show()
	}
	p.ready, p.autoCell, p.autoPt = got.ok && err == nil, 0, nil
	if p.ready {
		p.snap, p.surface = got.snap, got.surface
	}
	return errors.Join(err, s.show())
}

func readPreviewGeometry(link hostlink.Link, document uint64, of basis) (previewGeometry, bool, error) {
	snap, readErr := readShape(link, of)
	inFront, err := isInFront(link, document)
	if err != nil || !inFront {
		return previewGeometry{}, false, err
	}
	if readErr != nil || len(snap.Faces) == 0 {
		return previewGeometry{}, true, readErr
	}
	surface, err := domain.Assemble(withFaces(of.shape, snap), snap)
	if err != nil {
		return previewGeometry{}, true, nil
	}
	return previewGeometry{snap: snap, surface: surface, ok: true}, true, nil
}

func (p *previewView) refreshAuto(entry studybook.Entry) {
	if entry.Study.InsidePointM != nil || len(entry.Study.Openings) == 0 {
		return
	}
	cellM := previewCellM(p.snap, p.surface, entry.Study)
	if p.autoCell == cellM {
		return
	}
	p.autoCell, p.autoPt = cellM, nil
	auto := withFaces(entry.Study, p.snap)
	auto.InsidePointM = nil
	if seeds, err := domain.FindSeeds(auto, p.snap, cellM); err == nil {
		pt := seeds.Inside
		p.autoPt = &pt
	}
}

func (s *studio) shownInsidePoint(b *openBook, e studybook.Entry) *[3]float64 {
	if e.Study.InsidePointM != nil {
		pt := *e.Study.InsidePointM
		return &pt
	}
	if p := s.preview; p != nil && p.ready && p.key == b.keyOf(e.Study.ID) && p.autoPt != nil {
		pt := [3]float64(*p.autoPt)
		return &pt
	}
	return nil
}

func (s *studio) insidePointFindings(b *openBook, e studybook.Entry) []study.Finding {
	p := s.preview
	if e.Study.InsidePointM == nil || p == nil || !p.ready || p.key != b.keyOf(e.Study.ID) {
		return nil
	}
	cellM := previewCellM(p.snap, p.surface, e.Study)
	if err := domain.CheckInsidePoint(e.Study, p.snap, p.surface, cellM, domain.Point(*e.Study.InsidePointM)); err != nil {
		return []study.Finding{{Code: study.CodeInsidePoint, Target: "domain.insidePoint", Message: err.Error()}}
	}
	return nil
}

func (s *studio) showPreviewPicture() error {
	return s.bench.preview.show(s.bench.link, s.front.document.ID, s.previewDrawing())
}

func (s *studio) previewDrawing() drawing {
	p := s.preview
	if p == nil || !p.ready || s.front == nil || p.key != s.front.keyOf(s.front.selected) {
		return drawing{}
	}
	entry, found := s.front.book.Find(s.front.selected)
	if !found {
		return drawing{}
	}
	return drawing{graphics: picture.DomainPreview(p.surface, s.previewInsidePoint(s.front, *entry))}
}

func (s *studio) previewInsidePoint(b *openBook, e studybook.Entry) *domain.Point {
	pt := s.shownInsidePoint(b, e)
	if pt == nil {
		return nil
	}
	dp := domain.Point(*pt)
	return &dp
}

func (s *studio) showInsideHandle() error {
	if s.front == nil {
		return nil
	}
	return s.bench.insideGizmo.show(s.bench.link, s.front.document.ID, s.insideHandleSpec())
}

func (s *studio) insideHandleSpec() *wire.ManipulatorHandleSpec {
	p := s.preview
	if !s.bench.inside || s.front == nil || p == nil || !p.ready || p.key != s.front.keyOf(s.front.selected) {
		return nil
	}
	entry, found := s.front.book.Find(s.front.selected)
	if !found {
		return nil
	}
	pt := s.shownInsidePoint(s.front, *entry)
	if pt == nil {
		return nil
	}
	return &wire.ManipulatorHandleSpec{
		ID:       insideHandle,
		Position: types.Point{X: pt[0] * cmPerMetre, Y: pt[1] * cmPerMetre, Z: pt[2] * cmPerMetre},
		RadiusPx: 12,
	}
}

func (s *studio) insidePointDragged(e wire.ManipulatorDragEvent) error {
	return s.finishGizmoDrag(&s.bench.insideGizmo, func(b *openBook) error {
		return s.applyInsideDrag(b, e.Position)
	})
}

func (s *studio) applyInsideDrag(b *openBook, posCm types.Point) error {
	p := s.preview
	entry, found := b.book.Find(b.selected)
	if !found || p == nil || !p.ready || p.key != b.keyOf(b.selected) {
		return s.show()
	}
	candidate := domain.Point{posCm.X / cmPerMetre, posCm.Y / cmPerMetre, posCm.Z / cmPerMetre}
	cellM := previewCellM(p.snap, p.surface, entry.Study)
	if err := domain.CheckInsidePoint(entry.Study, p.snap, p.surface, cellM, candidate); err != nil {
		return errors.Join(s.bench.say("Flow: "+singleLine(err.Error())), s.show())
	}
	pt := [3]float64(candidate)
	entry.Study.InsidePointM = &pt
	forgetInsideTexts(b, entry.Study.ID)
	return s.saveAndShow(b)
}

func previewCellM(snap domain.Snapshot, surface domain.Surface, s study.Study) float64 {
	smallest := math.Inf(1)
	for _, o := range s.Openings {
		if lid, err := domain.LidForOpening(snap, o, s.Domain); err == nil {
			if d := domain.HydraulicDiameter(lid); d > 0 {
				smallest = min(smallest, d)
			}
		}
	}
	if cellM := casegen.SurfaceCellM(s.Mesh, smallest); cellM > 0 && !math.IsInf(cellM, 0) {
		return cellM
	}
	dx, dy, dz := surface.Max[0]-surface.Min[0], surface.Max[1]-surface.Min[1], surface.Max[2]-surface.Min[2]
	if diag := math.Sqrt(dx*dx + dy*dy + dz*dz); diag > 0 {
		return diag / 100
	}
	return 1e-4
}
