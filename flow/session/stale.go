// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"time"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/hostlink"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

const (
	// changePause is the time without a change of the part before Flow reads it. One edit of
	// the user can be many changes, and each reading makes work for the window.
	changePause   = 500 * time.Millisecond
	failedReading = "the part cannot be read"
)

// basis is all that a reading of the part depends on. A reading with an equal basis is still
// correct.
type basis struct {
	change  int // the number of the change of the part
	bodyKey string
	shape   study.Study // only its faces and openings
}

// reading is what Flow knows about the geometry of one study. After a reading that failed, it
// has only its basis.
type reading struct {
	of          basis
	fingerprint string
	faces       map[string]bool // the keys of the body
	diameterM   map[study.PatchID]float64
	areaM2      map[study.PatchID]float64
	changed     []study.Finding // the openings whose hole is a different one, or is not there
	surface     *domain.Surface // nil when a face or a hole is not there
}

func (b *openBook) basisOf(e studybook.Entry) basis {
	return basis{change: b.change, bodyKey: e.BodyKey, shape: study.Study{
		Faces: slices.Clone(e.Study.Faces), NextFace: e.Study.NextFace,
		Openings: slices.Clone(e.Study.Openings), NextLid: e.Study.NextLid,
	}}
}

// partChanged starts the pause again.
func (s *studio) partChanged(b *openBook) {
	b.change++
	s.readLater()
}

func (s *studio) readLater() {
	if s.partPause != nil {
		s.partPause.Stop()
	}
	var pause *time.Timer
	ended := s.request(failedReading, func() error {
		if s.partPause != pause {
			return nil // a different change came after the end of this pause
		}
		s.partPause = nil
		return s.readPart()
	})
	pause = s.guard.After(changePause, "the pause after a change", func() { s.mail.post(ended) })
	s.partPause = pause
}

func (s *studio) readPart() error {
	if s.front == nil {
		return nil
	}
	if err := s.readBodies(s.front); err != nil {
		return err
	}
	return s.show()
}

// measure reads the geometry of the selected study when nobody did it for the present part.
// Only one reading goes on at a time. Its end calls show, and thus measure, again.
func (s *studio) measure() {
	b := s.front
	if b == nil || !s.bench.inside || s.reading || s.partPause != nil {
		return
	}
	entry, found := b.book.Find(b.selected)
	if !found {
		return
	}
	if of := b.basisOf(*entry); !reflect.DeepEqual(b.readings[b.selected].of, of) {
		s.startReading(b, b.selected, of)
	}
}

func (s *studio) startReading(b *openBook, id string, of basis) {
	s.reading = true
	link, document := s.bench.link, b.document.ID
	s.aside("the geometry of a study", func() func() {
		got, inFront, err := readGeometry(link, document, of)
		return s.request(failedReading, func() error {
			s.reading = false
			if !inFront && err == nil {
				s.readLater()
				return nil
			}
			b.readings[id] = got
			return errors.Join(err, s.show())
		})
	})
}

// readGeometry runs in a worker. The host reads the part in front, so a different document in
// front at the end makes the reading worthless.
func readGeometry(link hostlink.Link, document uint64, of basis) (got reading, inFront bool, err error) {
	got, readErr := readBody(link, of)
	front, found, err := link.ActiveDocument()
	if err != nil {
		return reading{of: of}, false, err
	}
	if !found || front.ID != document {
		return reading{of: of}, false, nil
	}
	return got, true, readErr
}

func readBody(link hostlink.Link, of basis) (reading, error) {
	solids, err := link.SolidBodies()
	i := slices.IndexFunc(solids, func(b hostlink.Body) bool { return b.Key == of.bodyKey })
	if err != nil || i < 0 {
		return reading{of: of}, err
	}
	snap, err := link.ReadShape(of.shape, solids[i])
	if err != nil {
		return reading{of: of}, err
	}
	return readingOf(of, snap), nil
}

func readingOf(of basis, snap domain.Snapshot) reading {
	got := reading{
		of: of, fingerprint: snap.Fingerprint(), changed: domain.CheckWitnesses(of.shape, snap), surface: surfaceOf(of.shape, snap),
		faces: map[string]bool{}, diameterM: map[study.PatchID]float64{}, areaM2: map[study.PatchID]float64{},
	}
	for _, f := range snap.Faces {
		got.faces[f.Key] = true
	}
	for _, o := range of.shape.Openings {
		got.addOpening(o, snap)
	}
	return got
}

// addOpening has a finding for a hole that is not there. A witness gives the same finding, but
// a study can have none.
func (r *reading) addOpening(o study.Opening, snap domain.Snapshot) {
	i := slices.IndexFunc(snap.Faces, func(f domain.Face) bool { return f.Key == o.FaceKey })
	if i < 0 {
		return
	}
	lid, err := domain.LidForLoop(snap.Faces[i], o.Loop)
	if err == nil {
		r.diameterM[o.Patch], r.areaM2[o.Patch] = domain.HydraulicDiameter(lid), domain.Area(lid)
		return
	}
	if !slices.ContainsFunc(r.changed, func(f study.Finding) bool { return f.Target == string(o.Patch) }) {
		r.changed = append(r.changed, study.Finding{Code: domain.CodeLoopChanged, Target: string(o.Patch), Message: err.Error()})
	}
}

// surfaceOf is only for the number of the cells, so it keeps no triangles. The study gets a
// name for each face that it does not know yet, and loses those that are not there.
func surfaceOf(shape study.Study, snap domain.Snapshot) *domain.Surface {
	isThere := func(key string) bool {
		return slices.ContainsFunc(snap.Faces, func(f domain.Face) bool { return f.Key == key })
	}
	shape.Faces = slices.DeleteFunc(slices.Clone(shape.Faces), func(b study.PatchBinding) bool { return !isThere(b.FaceKey) })
	for _, f := range snap.Faces {
		shape.BindFace(f.Key)
	}
	surface, err := domain.Assemble(shape, snap)
	if err != nil {
		return nil
	}
	for i := range surface.Regions {
		surface.Regions[i].Triangles = nil
	}
	return &surface
}

// readingFor is false when nobody read the body of the study yet. A reading from before the
// last change stays until the next one, so the inspector does not flicker.
func (b *openBook) readingFor(e studybook.Entry) (reading, bool) {
	r, known := b.readings[e.Study.ID]
	return r, known && r.fingerprint != "" && r.of.bodyKey == e.BodyKey
}

// bodyLost is false while the bodies are not known.
func (b *openBook) bodyLost(e studybook.Entry) bool {
	return b.bodies != nil && !slices.ContainsFunc(b.bodies, func(c panels.BodyChoice) bool { return c.Key == e.BodyKey })
}

// freshness does not call a result stale while nobody knows the geometry of the part.
func (b *openBook) freshness(e studybook.Entry) studybook.Freshness {
	if e.Run == nil {
		return studybook.NoRun
	}
	fingerprint := e.Run.Fingerprint
	if r, known := b.readingFor(e); known {
		fingerprint = r.fingerprint
	}
	if b.bodyLost(e) {
		fingerprint = ""
	}
	return e.Freshness(fingerprint)
}

func (b *openBook) findings(e studybook.Entry) []study.Finding {
	found := study.Check(e.Study)
	if b.bodyLost(e) {
		return append(found, study.Finding{Code: panels.CodeBodyLost, Target: "domain", Message: "the body is not in the part"})
	}
	r, known := b.readingFor(e)
	if !known {
		return found
	}
	found = append(found, r.lostFaces(e.Study)...)
	for _, f := range r.changed {
		if slices.ContainsFunc(e.Study.Openings, func(o study.Opening) bool { return string(o.Patch) == f.Target }) {
			found = append(found, f)
		}
	}
	return append(found, r.flowFindings(e.Study)...)
}

// lostFaces names the opening, or the condition of a wall. A wall without a condition can go.
func (r reading) lostFaces(s study.Study) []study.Finding {
	var lost []study.Finding
	add := func(faceKey, target string) {
		if !r.faces[faceKey] {
			lost = append(lost, study.Finding{Code: panels.CodeFaceLost, Target: target, Message: "the face is not in the body"})
		}
	}
	for _, o := range s.Openings {
		add(o.FaceKey, string(o.Patch))
	}
	for _, c := range s.Conditions {
		i := slices.IndexFunc(s.Faces, func(b study.PatchBinding) bool { return b.Patch == c.Patch })
		if i >= 0 {
			add(s.Faces[i].FaceKey, c.ID)
		}
	}
	return lost
}

// flowFindings leaves out an opening without a size: it has a finding with the reason, or its
// reading goes on.
func (r reading) flowFindings(s study.Study) []study.Finding {
	found := slices.DeleteFunc(study.CheckRegime(s, r.diameterM, r.areaM2), func(f study.Finding) bool {
		return f.Code == study.CodeRegimeNoGeometry
	})
	if r.surface == nil || len(r.diameterM) == 0 || r.cells(s) != 0 {
		return found
	}
	if slices.ContainsFunc(study.Check(s), func(f study.Finding) bool { return f.Code == study.CodeMeshRange }) {
		return found
	}
	return append(found, study.Finding{Code: panels.CodeMeshTooLarge, Target: "mesh", Message: "the estimate is above the limit"})
}

// cells is the estimate, or 0 when it is not known or above the limit of the study.
func (r reading) cells(s study.Study) int {
	if r.surface == nil {
		return 0
	}
	smallest := math.Inf(1)
	for _, diameter := range r.diameterM {
		smallest = min(smallest, diameter)
	}
	size, err := casegen.Size(s, *r.surface, smallest)
	if err != nil {
		return 0
	}
	return size.EstimatedCells
}

func (b *openBook) openingView(e studybook.Entry, patch study.PatchID) panels.OpeningView {
	shown := panels.OpeningView{Patch: patch}
	if i := slices.IndexFunc(e.Study.Conditions, func(c study.Condition) bool { return c.Patch == patch }); i >= 0 {
		shown.Condition = e.Study.Conditions[i]
	}
	r, known := b.readingFor(e)
	if !known || r.diameterM[patch] == 0 {
		return shown
	}
	shown.DiameterM = r.diameterM[patch]
	shown.Reynolds, shown.Known = e.Study.OpeningReynolds(patch, shown.DiameterM, r.areaM2[patch])
	shown.SpeedMS = shown.Reynolds * e.Study.Fluid.KinematicViscosityM2S / shown.DiameterM
	return shown
}
