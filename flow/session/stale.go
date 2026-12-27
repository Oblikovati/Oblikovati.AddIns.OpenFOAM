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
	"oblikovati.org/flow/flow/pipeline"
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
	change    int // the number of the change of the part
	bodyKey   string
	shape     study.Study // only its domain, faces, and openings
	axisFaces []string    // sorted face keys whose CAD axes are needed by ForceGroups or wall conditions
}

// reading is what Flow knows about the geometry of one study. After a reading that failed, it
// has only its basis.
type reading struct {
	of          basis
	fingerprint string
	faces       map[string]bool // the keys of the body
	faceAxes    map[string]domain.Axis
	diameterM   map[study.PatchID]float64
	areaM2      map[study.PatchID]float64
	lids        map[study.PatchID]domain.Face
	frontRoomM  map[study.PatchID]float64 // see domain.RoomsInFront
	changed     []study.Finding           // the openings whose hole is a different one, or is not there
	surface     *domain.Surface           // nil when a face or a hole is not there
	snap        domain.Snapshot           // geometry snapshot for mesh-key comparison without re-reading
	meshKey     *meshKeyCache             // last computed mesh key for this reading
	found       *pipeline.Report          // the result on this computer for this geometry, or nil
}

func (b *openBook) basisOf(e studybook.Entry) basis {
	return basis{change: b.change, bodyKey: e.BodyKey, shape: study.Study{
		Domain: e.Study.Domain, Faces: slices.Clone(e.Study.Faces), NextFace: e.Study.NextFace,
		Openings: slices.Clone(e.Study.Openings), NextLid: e.Study.NextLid,
	}, axisFaces: axisFaceKeys(e)}
}

// partChanged starts the pause again.
func (s *studio) partChanged(b *openBook) {
	b.change++
	s.readLater()
}

func (s *studio) readLater() { s.restart(&s.partPause, changePause, failedReading, s.readPart) }

func (s *studio) readPart() error {
	if s.front == nil {
		return nil
	}
	err := s.readBodies(s.front)
	if err == nil && s.opening != nil {
		s.readFace(s.opening)
	}
	return errors.Join(err, s.show()) // also without the bodies, because show starts the readings
}

// measure reads the geometry of the next study when nobody did it for the present part. Only
// one reading goes on at a time. Its end calls show, and thus measure, again.
func (s *studio) measure() {
	b := s.front
	if b == nil || !s.bench.inside || s.reading || s.partPause != nil {
		return
	}
	for _, e := range b.toMeasure() {
		if _, isCurrent := b.currentReading(e); !isCurrent {
			s.startReading(b, e.Study.ID, b.basisOf(e))
			return
		}
	}
}

// toMeasure has the selected study first, because the user looks at it. Each other study with
// a run follows, because its row in the tree tells if the result is still for the part.
func (b *openBook) toMeasure() []studybook.Entry {
	var first, others []studybook.Entry
	for _, e := range b.book.Entries {
		if e.Study.ID == b.selected {
			first = append(first, e)
		} else if e.Run != nil {
			others = append(others, e)
		}
	}
	return append(first, others...)
}

// currentReading is false until a reading of the present part and study came to its end. After
// a reading that failed, it is true and has no fingerprint.
func (b *openBook) currentReading(e studybook.Entry) (reading, bool) {
	r, known := b.readings[e.Study.ID]
	return r, known && reflect.DeepEqual(r.of, b.basisOf(e))
}

func (s *studio) startReading(b *openBook, id string, of basis) {
	s.reading = true
	link, document, storeRoot, coresFn := s.bench.link, b.document.ID, s.deps.StoreRoot, s.deps.Cores
	s.aside("the geometry of a study", func() func() {
		got, inFront, err := readGeometry(link, document, of)
		cores := readCores(coresFn)
		if got.fingerprint != "" {
			got.found = resultOnDisk(storeRoot, id, got.fingerprint)
		}
		return s.request(failedReading, func() error {
			return s.finishReading(b, id, of, got, cores, inFront, err)
		})
	})
}

func (s *studio) finishReading(b *openBook, id string, of basis, got reading, cores int, inFront bool, err error) error {
	s.reading = false
	if cores > 0 {
		s.cores = cores
	}
	if !inFront && err == nil {
		s.readLater()
		return nil
	}
	if !b.isFor(id, of) { // the next reading tells an error that is still there
		return s.show()
	}
	b.readings[id] = got
	return errors.Join(err, s.show())
}

func readCores(fn func() int) int {
	if fn == nil {
		return 1
	}
	return max(fn(), 1)
}

// isFor is false for a reading that a change of the part or of the study made old, or whose
// study is deleted.
func (b *openBook) isFor(id string, of basis) bool {
	entry, found := b.book.Find(id)
	return found && reflect.DeepEqual(b.basisOf(*entry), of)
}

// readGeometry runs in a worker. The host reads the part in front, so a different document in
// front at the end makes the reading worthless.
func readGeometry(link hostlink.Link, document uint64, of basis) (got reading, inFront bool, err error) {
	snap, readErr := readShape(link, of)
	var axes map[string]domain.Axis
	if readErr == nil && len(snap.Faces) > 0 && len(of.axisFaces) > 0 {
		axes, readErr = link.ReadFaceAxes(of.bodyKey, of.axisFaces)
	}
	if inFront, err = isInFront(link, document); err != nil || !inFront {
		return reading{of: of}, false, err
	}
	if readErr != nil || len(snap.Faces) == 0 {
		return reading{of: of}, true, readErr
	}
	got = readingOf(of, snap)
	got.faceAxes = axes
	return got, true, nil
}

func isInFront(link hostlink.Link, document uint64) (bool, error) {
	front, found, err := link.ActiveDocument()
	return found && front.ID == document, err
}

// readShape gives a snapshot without a face when the part does not have the body.
func readShape(link hostlink.Link, of basis) (domain.Snapshot, error) {
	solids, err := link.SolidBodies()
	i := slices.IndexFunc(solids, func(b hostlink.Body) bool { return b.Key == of.bodyKey })
	if err != nil || i < 0 {
		return domain.Snapshot{}, err
	}
	return link.ReadShape(of.shape, solids[i])
}

func readingOf(of basis, snap domain.Snapshot) reading {
	got := reading{
		of: of, fingerprint: snap.Fingerprint(), changed: domain.CheckWitnesses(of.shape, snap), surface: surfaceOf(of.shape, snap),
		snap: snap, meshKey: &meshKeyCache{},
		faces: map[string]bool{}, diameterM: map[study.PatchID]float64{}, areaM2: map[study.PatchID]float64{},
		lids: map[study.PatchID]domain.Face{}, frontRoomM: domain.RoomsInFront(of.shape, snap),
	}
	for _, f := range snap.Faces {
		got.faces[f.Key] = true
	}
	for _, o := range of.shape.Openings {
		got.addOpening(o, snap, of.shape.Domain)
	}
	return got
}

// addOpening has a finding for a hole that is not there. A witness gives the same finding, but
// a study can have none.
func (r *reading) addOpening(o study.Opening, snap domain.Snapshot, of study.DomainKind) {
	if !r.faces[o.FaceKey] {
		return
	}
	lid, err := domain.LidForOpening(snap, o, of)
	if err == nil {
		r.diameterM[o.Patch], r.areaM2[o.Patch] = domain.HydraulicDiameter(lid), domain.Area(lid)
		r.lids[o.Patch] = lid
		return
	}
	if !slices.ContainsFunc(r.changed, func(f study.Finding) bool { return f.Target == string(o.Patch) }) {
		r.changed = append(r.changed, study.Finding{Code: domain.CodeLoopChanged, Target: string(o.Patch), Message: err.Error()})
	}
}

// withFaces gives the study a patch ID for each face that it does not know yet, and removes
// those that are not in the part any more. The user selects only openings, so nothing before a
// run names the walls. It does not change the study of the caller.
func withFaces(s study.Study, snap domain.Snapshot) study.Study {
	isThere := func(key string) bool {
		return slices.ContainsFunc(snap.Faces, func(f domain.Face) bool { return f.Key == key })
	}
	s.Faces = slices.DeleteFunc(slices.Clone(s.Faces), func(b study.PatchBinding) bool { return !isThere(b.FaceKey) })
	for _, f := range snap.Faces {
		s.BindFace(f.Key)
	}
	return s
}

// surfaceOf is only for the number of the cells, so it keeps no triangles.
func surfaceOf(shape study.Study, snap domain.Snapshot) *domain.Surface {
	surface, err := domain.Assemble(withFaces(shape, snap), snap)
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

// freshness calls a result fresh only after a reading of the present part. A changed study or a
// lost body makes it stale without one.
func (b *openBook) freshness(e studybook.Entry) studybook.Freshness {
	if e.Run == nil {
		return studybook.NoRun
	}
	if b.bodyLost(e) || e.Freshness(e.Run.Fingerprint) == studybook.Stale {
		return studybook.Stale
	}
	r, isCurrent := b.currentReading(e)
	if !isCurrent {
		return studybook.Checking
	}
	if r.fingerprint == "" {
		return studybook.Unknown
	}
	return e.Freshness(r.fingerprint)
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

// lostFaces names the opening, wall condition, or local mesh size whose face disappeared.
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
		addBoundFace(s, c.Patch, c.ID, add)
	}
	for _, ls := range s.Mesh.LocalSizes {
		for _, patch := range ls.Patches {
			addBoundFace(s, patch, "mesh.local."+ls.ID, add)
		}
	}
	return lost
}

func addBoundFace(s study.Study, patch study.PatchID, target string, add func(faceKey, target string)) {
	if i := slices.IndexFunc(s.Faces, func(b study.PatchBinding) bool { return b.Patch == patch }); i >= 0 {
		add(s.Faces[i].FaceKey, target)
	}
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
	size, ok := r.sizing(s)
	if !ok {
		return 0
	}
	return size.EstimatedCells
}

func (r reading) sizing(s study.Study) (casegen.Sizing, bool) {
	if r.surface == nil {
		return casegen.Sizing{}, false
	}
	size, err := casegen.Size(s, *r.surface, r.smallestM())
	if err != nil {
		return casegen.Sizing{}, false
	}
	return size, true
}

func (r reading) backgroundCellM(s study.Study) float64 {
	smallest := r.smallestM()
	if !(smallest > 0) || math.IsInf(smallest, 0) {
		return 0
	}
	return casegen.LocalCellM(s.Mesh, smallest, 0)
}

// smallestM is infinite without an opening.
func (r reading) smallestM() float64 {
	smallest := math.Inf(1)
	for _, diameter := range r.diameterM {
		smallest = min(smallest, diameter)
	}
	return smallest
}

// notices leaves out an opening that is not in the study any more.
func (b *openBook) notices(e studybook.Entry) []study.Finding {
	r, known := b.readingFor(e)
	if !known {
		return nil
	}
	found := domain.CheckFronts(r.frontRoomM, casegen.SurfaceCellM(e.Study.Mesh, r.smallestM()))
	return slices.DeleteFunc(found, func(f study.Finding) bool {
		return !slices.ContainsFunc(e.Study.Openings, func(o study.Opening) bool { return string(o.Patch) == f.Target })
	})
}

func (b *openBook) openingViews(e studybook.Entry) []panels.OpeningView {
	views := make([]panels.OpeningView, 0, len(e.Study.Openings))
	for _, o := range e.Study.Openings {
		views = append(views, b.openingView(e, o.Patch))
	}
	return views
}

func (b *openBook) openingView(e studybook.Entry, patch study.PatchID) panels.OpeningView {
	shown := panels.OpeningView{Patch: patch}
	shown.Condition, _ = e.Study.ConditionOn(patch)
	r, known := b.readingFor(e)
	if !known {
		return shown
	}
	if lid, hasLid := r.lids[patch]; hasLid {
		center, outward := domain.LidAxis(lid)
		shown.Origin, shown.Normal = center, outward
	}
	if r.diameterM[patch] == 0 {
		return shown
	}
	shown.DiameterM = r.diameterM[patch]
	shown.Reynolds, shown.Known = e.Study.OpeningReynolds(patch, shown.DiameterM, r.areaM2[patch])
	shown.SpeedMS = shown.Reynolds * e.Study.Fluid.KinematicViscosityM2S / shown.DiameterM
	return shown
}

func (b *openBook) faceAxesFor(e studybook.Entry) map[study.PatchID]domain.Axis {
	r, known := b.readingFor(e)
	if !known || len(r.faceAxes) == 0 {
		return nil
	}
	var axes map[study.PatchID]domain.Axis
	for _, f := range e.Study.Faces {
		ax, ok := r.faceAxes[f.FaceKey]
		if !ok {
			continue
		}
		if axes == nil {
			axes = map[study.PatchID]domain.Axis{}
		}
		axes[f.Patch] = ax
	}
	return axes
}
