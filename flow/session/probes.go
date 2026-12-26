// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"errors"
	"fmt"
	"slices"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

const (
	failedProbe            = "the value cannot be read"
	sayPickProbe           = "Click a wall, section, or streamline in the result to read its value. Press Escape to cancel."
	sayClickResult         = "Click a wall, section, or streamline in the result, not the part."
	sayNeedResultsForProbe = "Show results first to read a value."
	sayProbeNotInFluid     = "not in the fluid"

	probePlaneCells = 4
	probeLimitCells = 2
)

// probeTool holds the task panel and graphic pick while reading values on a result layer.
type probeTool struct {
	book    *openBook
	study   string // ID
	draft   panels.ProbeDraft
	nodeID  string
	atM     [3]float64
	normal  [3]float64
	onWall  bool
	shown   bool
	picking bool
	sent    wire.TaskPanelSpec
}

func (s *studio) addProbe() error {
	b, entry, err := s.chosen()
	if entry == nil || err != nil {
		return err
	}
	if s.display == nil || s.display.key != b.keyOf(entry.Study.ID) || s.display.cache == nil {
		return s.bench.say(sayNeedResultsForProbe)
	}
	endErr := errors.Join(s.endOpening(), s.endWallTool(), s.endStreamTool(), s.endProbeTool(), s.endForceTool())
	t := &probeTool{book: b, study: entry.Study.ID}
	s.probe = t
	if err := errors.Join(endErr, s.show(), s.beginProbePick(t)); err != nil {
		return errors.Join(err, s.endProbeTool())
	}
	return nil
}

func (s *studio) beginProbePick(t *probeTool) error {
	return s.beginGraphicPick(&t.picking, panels.ProbeTaskPanel, sayPickProbe)
}

func (s *studio) endProbeTool() error {
	t := s.probe
	if t == nil {
		return nil
	}
	s.probe = nil
	s.endGraphicPick(&t.picking, panels.ProbeTaskPanel, "the pick of a probe point did not end")
	if !t.shown {
		return nil
	}
	_, err := s.bench.link.Client().TaskPanels().Close(panels.ProbeTaskPanel)
	return err
}

func (s *studio) studyOfProbe(t *probeTool) (*studybook.Entry, bool) {
	b := t.book
	if !s.bench.inside || s.front != b || b.locked != "" || b.selected != t.study {
		return nil, false
	}
	if s.display == nil || s.display.key != b.keyOf(t.study) || s.display.cache == nil {
		return nil, false
	}
	return b.book.Find(t.study)
}

func (s *studio) showProbeTool() error {
	t := s.probe
	if t == nil {
		return nil
	}
	if _, open := s.studyOfProbe(t); !open {
		return s.endProbeTool()
	}
	return s.sendTaskPanel(&t.shown, &t.sent, panels.ProbePanel(t.draft))
}

func (s *studio) probePicked(e wire.ViewportPickedEvent) error {
	if e.Cancelled && s.takeCancel(panels.ProbeTaskPanel) {
		return nil
	}
	t := s.probe
	if e.Cancelled && t != nil {
		t.picking = false
		return errors.Join(s.endProbeTool(), s.show())
	}
	s.clearCancels(panels.ProbeTaskPanel)
	if t == nil {
		return nil
	}
	return s.probeClicked(t, e)
}

func (s *studio) probeClicked(t *probeTool, e wire.ViewportPickedEvent) error {
	entry, open := s.studyOfProbe(t)
	if !open {
		return s.show()
	}
	if e.FaceKey != "" || e.ClientGraphicsID != picture.ResultClient || e.NodeID == "" {
		return s.refuseProbeClick(t, sayClickResult)
	}
	atM := [3]float64{e.Point[0] / cmPerMetre, e.Point[1] / cmPerMetre, e.Point[2] / cmPerMetre}
	draft, ok := s.readDraftAt(entry, e.NodeID, atM)
	if !ok {
		return s.refuseProbeClick(t, sayClickResult)
	}
	t.draft, t.nodeID, t.atM = draft, e.NodeID, atM
	t.onWall = e.NodeID == wallsSample
	t.normal = probeNormalForNode(*entry, e.NodeID)
	return s.show()
}

func (s *studio) refuseProbeClick(t *probeTool, reason string) error {
	t.draft.Problem = reason
	return errors.Join(s.bench.say(reason), s.show())
}

func (s *studio) readDraftAt(entry *studybook.Entry, nodeID string, atM [3]float64) (panels.ProbeDraft, bool) {
	d := s.display
	of := d.studyFor(*entry)
	draft := panels.ProbeDraft{
		AtM:          atM,
		OnWall:       nodeID == wallsSample,
		PressureUnit: probePressureUnit(d.cacheRun, of),
	}
	if base, ok := d.cache[sampleKey{id: nodeID, shear: false}]; ok {
		fillBaseDraft(&draft, nodeID, base, of, domain.Point(atM))
	}
	if nodeID == wallsSample {
		if shear, ok := d.cache[sampleKey{id: wallsSample, shear: true}]; ok {
			fillShearDraft(&draft, shear, of, domain.Point(atM))
		}
	}
	return draft, draft.HasPoint
}

func probePressureUnit(run studybook.RunSummary, of study.Study) string {
	if run.PressureUnit != "" {
		return run.PressureUnit
	}
	return of.PressureUnit()
}

func fillBaseDraft(draft *panels.ProbeDraft, nodeID string, sample cachedSample, of study.Study, at domain.Point) {
	if r, ok := readPressureAt(nodeID, sample, of, at); ok {
		draft.HasPoint, draft.HasPressure, draft.PressurePa, draft.DistanceM = true, true, r.Value, r.DistanceM
	}
	if r, ok := readSpeedAt(nodeID, sample, of, at); ok {
		draft.HasPoint, draft.HasSpeed, draft.SpeedMS, draft.DistanceM = true, true, r.Value, r.DistanceM
	}
}

func readPressureAt(id string, sample cachedSample, of study.Study, at domain.Point) (picture.Reading, bool) {
	refPa, err := casegen.ReferencePressurePa(of)
	if err != nil {
		return picture.Reading{}, false
	}
	vals, err := fieldValues(sample.shape, of, studybook.Pressure, 1, refPa)
	if err != nil {
		return picture.Reading{}, false
	}
	return picture.ReadAt(picture.Layer{ID: id, Shape: sample.shape, Values: vals}, at)
}

func readSpeedAt(id string, sample cachedSample, of study.Study, at domain.Point) (picture.Reading, bool) {
	vals, err := fieldValues(sample.shape, of, studybook.Speed, 1, 0)
	if err != nil {
		return picture.Reading{}, false
	}
	return picture.ReadAt(picture.Layer{ID: id, Shape: sample.shape, Values: vals}, at)
}

func fillShearDraft(draft *panels.ProbeDraft, sample cachedSample, of study.Study, at domain.Point) {
	tauVals, err := fieldValues(sample.shape, of, studybook.Shear, 1, 0)
	if err != nil {
		return
	}
	if r, ok := picture.ReadAt(picture.Layer{ID: wallsSample, Shape: sample.shape, Values: tauVals}, at); ok {
		draft.HasPoint, draft.HasShear, draft.ShearPa, draft.DistanceM = true, true, r.Value, r.DistanceM
	}
}

func probeNormalForNode(entry studybook.Entry, nodeID string) [3]float64 {
	if nodeID == wallsSample {
		return [3]float64{}
	}
	if sec, found := entry.Views.FindSection(nodeID); found {
		if n, ok := unitDirection(sec.Normal); ok {
			return n
		}
	}
	return [3]float64{1, 0, 0}
}

type probePick struct {
	book    *openBook
	studyID string
	nodeID  string
	atM     [3]float64
	normal  [3]float64
	onWall  bool
}

func (s *studio) probePanelClosed(accepted bool) error {
	t := s.probe
	if t == nil {
		return nil
	}
	t.shown = false
	keep := accepted && t.draft.HasPoint
	picked := probePick{t.book, t.study, t.nodeID, t.atM, t.normal, t.onWall}
	endErr := s.endProbeTool()
	if !keep {
		return errors.Join(endErr, s.show())
	}
	return errors.Join(endErr, s.acceptProbe(picked))
}

func (s *studio) acceptProbe(picked probePick) error {
	if err := errors.Join(s.flush(), s.readAgain(picked.book)); err != nil {
		return errors.Join(err, s.show())
	}
	entry := s.writableStudy(picked.book, picked.studyID)
	if entry == nil {
		return s.show()
	}
	probe := studybook.Probe{
		ID: entry.Views.NewID(), Name: freeProbeName(entry.Views.Probes),
		AtM: picked.atM, Normal: picked.normal, OnWall: picked.onWall,
	}
	entry.Views.Probes = append(entry.Views.Probes, probe)
	picked.book.row = panels.ViewRow(picked.studyID, probe.ID)
	s.seedProbeCache(picked.book.keyOf(picked.studyID), picked.nodeID, probe)
	s.fillCachedProbeValues(picked.book, entry)
	return s.saveAndShow(picked.book)
}

func (s *studio) fillCachedProbeValues(b *openBook, entry *studybook.Entry) {
	d := s.display
	if d == nil || d.key != b.keyOf(entry.Study.ID) || d.cache == nil || entry.Run == nil || !sameRun(*entry.Run, d.cacheRun) {
		return
	}
	vals, _ := evaluateProbes(entry.Views.Probes, *entry.Run, d.studyFor(*entry), d.cache, d.surfaceCellM)
	if len(vals) > 0 {
		entry.Run.ViewValues = replacePrefixValues(entry.Run.ViewValues, "probe.", vals)
	}
}

func (s *studio) writableStudy(b *openBook, studyID string) *studybook.Entry {
	if !s.bench.inside || s.front != b || b.locked != "" || b.selected != studyID {
		return nil
	}
	entry, _ := b.book.Find(studyID)
	return entry
}

// seedProbeCache keeps the complete sample of the clicked section or streamline for the new
// fluid probe during this run, so keeping it starts no extra OpenFOAM program.
func (s *studio) seedProbeCache(key runKey, nodeID string, probe studybook.Probe) {
	if probe.OnWall || s.display == nil || s.display.key != key || s.display.cache == nil {
		return
	}
	src, ok := s.display.cache[sampleKey{id: nodeID, shear: false}]
	if !ok {
		return
	}
	target := probeTarget(probe)
	s.display.cache[target.key()] = cachedSample{target: target, shape: src.shape}
}

func freeProbeName(probes []studybook.Probe) string {
	for n := 1; ; n++ {
		name := fmt.Sprintf("Probe %d", n)
		if !slices.ContainsFunc(probes, func(p studybook.Probe) bool { return p.Name == name }) {
			return name
		}
	}
}
