// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

type cachedForce struct {
	walls []study.PatchID
	force pipeline.Force
}

type runForceCache struct {
	run    studybook.RunSummary
	study  study.Study
	forces map[string]cachedForce
}

func sortedWalls(walls []study.PatchID) []study.PatchID {
	return slices.Compact(slices.Sorted(slices.Values(walls)))
}

func uncachedForces(groups []studybook.ForceGroup, cache map[string]cachedForce) []studybook.ForceGroup {
	var needed []studybook.ForceGroup
	for _, fg := range groups {
		cached, ok := cache[fg.ID]
		if !ok || !slices.Equal(cached.walls, sortedWalls(fg.Walls)) {
			needed = append(needed, fg)
		}
	}
	return needed
}

func (j *viewJob) sampleForces(ctx context.Context, engine pipeline.Engine, storeRoot func() (string, error), forces map[string]cachedForce, missing map[string]string) error {
	if len(j.forcesToSample) == 0 {
		return nil
	}
	if err := j.sampleForceBatch(ctx, engine, storeRoot, j.forcesToSample, forces); err == nil || ctx.Err() != nil {
		return err
	}
	if _, runErr := j.readRunReport(storeRoot); runErr != nil {
		return runErr
	}
	for _, fg := range j.forcesToSample {
		if err := j.sampleForceBatch(ctx, engine, storeRoot, []studybook.ForceGroup{fg}, forces); err != nil {
			if ctx.Err() != nil {
				return err
			}
			missing[fg.ID] = panels.EngineText(err.Error(), j.study)
		}
	}
	return nil
}

func (j *viewJob) sampleForceBatch(ctx context.Context, engine pipeline.Engine, storeRoot func() (string, error), groups []studybook.ForceGroup, forces map[string]cachedForce) error {
	samples := make([]casegen.ForceSample, len(groups))
	for i, fg := range groups {
		samples[i] = casegen.ForceSample{Name: fg.ID, Walls: fg.Walls}
	}
	got, err := engine.Forces(ctx, j.study, samples)
	if err == nil {
		_, err = j.readRunReport(storeRoot)
	}
	if err != nil {
		return err
	}
	for i, fg := range groups {
		j.run.Outcome = got[i].Outcome
		forces[fg.ID] = cachedForce{walls: sortedWalls(fg.Walls), force: got[i]}
	}
	return nil
}

func evaluateForces(groups []studybook.ForceGroup, run studybook.RunSummary, of study.Study, cache map[string]cachedForce) []pipeline.ReportedValue {
	if len(groups) == 0 || len(cache) == 0 {
		return nil
	}
	refPa, err := casegen.ReferencePressurePa(of)
	if err != nil {
		return nil
	}
	refText := panels.FormatPressure(refPa, probePressureUnit(run, of))
	var values []pipeline.ReportedValue
	for _, fg := range groups {
		cached, ok := cache[fg.ID]
		if !ok || !slices.Equal(cached.walls, sortedWalls(fg.Walls)) {
			continue
		}
		values = append(values, forceValuesFor(fg, cached.force, refText)...)
	}
	return values
}

func forceValuesFor(fg studybook.ForceGroup, raw pipeline.Force, refText string) []pipeline.ReportedValue {
	axis := domain.Axis{Origin: domain.Point(fg.AtM), Direction: domain.Point(fg.Axis)}
	faces, axisText := forceFacesDesc(fg.Walls), forceAxisDesc(fg)
	ft, mt := raw.Total.Along(axis)
	fp, mp := raw.Pressure.Along(axis)
	fv, mv := raw.Viscous.Along(axis)
	makeVal := func(suffix, unit, kind, prep, part string, val float64) pipeline.ReportedValue {
		def := fmt.Sprintf("%s %s of the fluid on %s %s %s; the pressure part uses pressures relative to the reference pressure of %s",
			part, kind, faces, prep, axisText, refText)
		return pipeline.ReportedValue{
			Name: "force." + fg.ID + "." + suffix, Unit: unit, Definition: def, Value: val, Outcome: raw.Outcome,
		}
	}
	return []pipeline.ReportedValue{
		makeVal("force.total", "N", "force", "along", "total", ft),
		makeVal("force.pressure", "N", "force", "along", "pressure", fp),
		makeVal("force.viscous", "N", "force", "along", "viscous", fv),
		makeVal("moment.total", "N*m", "moment", "about", "total", mt),
		makeVal("moment.pressure", "N*m", "moment", "about", "pressure", mp),
		makeVal("moment.viscous", "N*m", "moment", "about", "viscous", mv),
	}
}

func forceFacesDesc(walls []study.PatchID) string {
	if len(walls) == 0 {
		return "all walls"
	}
	names := make([]string, len(walls))
	for i, w := range walls {
		names[i] = panels.FaceLabel(w)
	}
	return strings.Join(names, ", ")
}

func forceAxisDesc(fg studybook.ForceGroup) string {
	n, ok := unitDirection(fg.Axis)
	if !ok {
		return "unspecified axis"
	}
	if fg.AtM == ([3]float64{}) {
		if label := cardinalAxisName(n); label != "" {
			return label
		}
	}
	return fmt.Sprintf("axis through (%s, %s, %s) mm along (%s, %s, %s)",
		formatMM(fg.AtM[0]), formatMM(fg.AtM[1]), formatMM(fg.AtM[2]),
		formatAxisComponent(n[0]), formatAxisComponent(n[1]), formatAxisComponent(n[2]))
}

func cardinalAxisName(n [3]float64) string {
	cardinals := []struct {
		name string
		dir  [3]float64
	}{
		{"X", [3]float64{1, 0, 0}}, {"Y", [3]float64{0, 1, 0}}, {"Z", [3]float64{0, 0, 1}},
		{"-X", [3]float64{-1, 0, 0}}, {"-Y", [3]float64{0, -1, 0}}, {"-Z", [3]float64{0, 0, -1}},
	}
	for _, c := range cardinals {
		if n[0]*c.dir[0]+n[1]*c.dir[1]+n[2]*c.dir[2] > 1-1e-6 {
			return c.name
		}
	}
	return ""
}

func formatAxisComponent(v float64) string {
	if math.Abs(v) < 1e-9 {
		return "0"
	}
	return fmt.Sprintf("%.3g", v)
}

func axisFaceKeys(e studybook.Entry) []string {
	patchToKey := make(map[study.PatchID]string, len(e.Study.Faces))
	for _, f := range e.Study.Faces {
		patchToKey[f.Patch] = f.FaceKey
	}
	var keys []string
	for _, fg := range e.Views.Forces {
		for _, w := range fg.Walls {
			if key := patchToKey[w]; key != "" {
				keys = append(keys, key)
			}
		}
	}
	for _, c := range e.Study.Conditions {
		if c.Kind == study.ConditionRotatingWall && patchToKey[c.Patch] != "" {
			keys = append(keys, patchToKey[c.Patch])
		}
	}
	return slices.Compact(slices.Sorted(slices.Values(keys)))
}

func (s *studio) forceCarryFor(key runKey, run studybook.RunSummary) map[string]cachedForce {
	if d := s.display; d != nil && d.key == key && d.forces != nil && sameRun(d.cacheRun, run) {
		return maps.Clone(d.forces)
	}
	if b, open := s.books[key.document]; open {
		if fc, ok := b.forceCache[key.study]; ok && sameRun(fc.run, run) {
			return maps.Clone(fc.forces)
		}
	}
	return nil
}

func (s *studio) keepForceCache(key runKey, run studybook.RunSummary, of study.Study, forces map[string]cachedForce) {
	if b, open := s.books[key.document]; open && len(forces) > 0 {
		b.forceCache[key.study] = runForceCache{run: run, study: of, forces: maps.Clone(forces)}
	}
}

func (s *studio) reprojectCachedForces(b *openBook, entry *studybook.Entry) {
	if entry.Run == nil {
		return
	}
	forces, of := s.cachedForcesAndStudy(b, *entry)
	if len(forces) == 0 {
		return
	}
	vals := evaluateForces(entry.Views.Forces, *entry.Run, of, forces)
	entry.Run.ViewValues = replacePrefixValues(entry.Run.ViewValues, "force.", vals)
}

func (s *studio) cachedForcesAndStudy(b *openBook, entry studybook.Entry) (map[string]cachedForce, study.Study) {
	key := b.keyOf(entry.Study.ID)
	if d := s.display; d != nil && d.key == key && len(d.forces) > 0 && sameRun(d.cacheRun, *entry.Run) {
		return d.forces, d.studyFor(entry)
	}
	if fc, ok := b.forceCache[entry.Study.ID]; ok && sameRun(fc.run, *entry.Run) {
		return fc.forces, fc.study
	}
	return nil, study.Study{}
}

func replacePrefixValues(existing []pipeline.ReportedValue, prefix string, updated []pipeline.ReportedValue) []pipeline.ReportedValue {
	kept := make([]pipeline.ReportedValue, 0, len(existing)+len(updated))
	for _, v := range existing {
		if !strings.HasPrefix(v.Name, prefix) {
			kept = append(kept, v)
		}
	}
	return append(kept, updated...)
}

func (s *studio) storeViewValues(key runKey, run studybook.RunSummary, probeValues, forceValues []pipeline.ReportedValue) error {
	b, open := s.books[key.document]
	if !open {
		return nil
	}
	if res, waiting := b.results[key.study]; waiting && sameRun(res.summary, run) {
		res.summary.ViewValues = mergeViewValues(res.summary.ViewValues, probeValues, forceValues)
		b.results[key.study] = res
	}
	entry, found := b.book.Find(key.study)
	if !found || entry.Run == nil || !sameRun(*entry.Run, run) {
		return nil
	}
	merged := mergeViewValues(entry.Run.ViewValues, probeValues, forceValues)
	if slices.Equal(entry.Run.ViewValues, merged) {
		return nil
	}
	entry.Run.ViewValues = merged
	return s.persistProbeValues(b, key.study, merged)
}

func mergeViewValues(existing, probeValues, forceValues []pipeline.ReportedValue) []pipeline.ReportedValue {
	merged := replacePrefixValues(existing, "probe.", probeValues)
	return replacePrefixValues(merged, "force.", forceValues)
}

func (s *studio) removeViewValues(b *openBook, entry *studybook.Entry, viewID string) {
	removeProbeValues(b, entry, viewID)
	stripViewPrefix(b, entry, "force."+viewID+".")
	if fc, ok := b.forceCache[entry.Study.ID]; ok {
		delete(fc.forces, viewID)
	}
	if s.display != nil && s.display.key == b.keyOf(entry.Study.ID) {
		delete(s.display.forces, viewID)
	}
}
