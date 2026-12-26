// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

func probeTarget(p studybook.Probe) viewTarget {
	return viewTarget{id: p.ID, kind: viewProbe, probe: p}
}

func planProbeTargets(views studybook.Views) []viewTarget {
	if len(views.Probes) == 0 {
		return nil
	}
	var targets []viewTarget
	needWalls := false
	for _, p := range views.Probes {
		if p.OnWall {
			needWalls = true
			continue
		}
		targets = append(targets, probeTarget(p))
	}
	if needWalls {
		targets = append(targets,
			viewTarget{id: wallsSample, kind: viewWalls, shear: false},
			viewTarget{id: wallsSample, kind: viewWalls, shear: true},
		)
	}
	return targets
}

func probePlaneRequest(p studybook.Probe, surfaceCellM float64) casegen.SampleRequest {
	normal, ok := unitDirection(p.Normal)
	if !ok {
		normal = [3]float64{1, 0, 0}
	}
	return casegen.SampleRequest{
		Planes: []casegen.PlaneSample{{
			Name:   p.ID,
			Origin: domain.Point(p.AtM),
			Normal: domain.Point(normal),
			SizeM:  probePlaneCells * surfaceCellM,
		}},
		Fields: []string{casegen.FieldPressure, casegen.FieldVelocity},
	}
}

func evaluateProbes(probes []studybook.Probe, run studybook.RunSummary, of study.Study, cache map[sampleKey]cachedSample, surfaceCellM float64) ([]pipeline.ReportedValue, map[string]string) {
	if len(probes) == 0 {
		return nil, nil
	}
	maxDist := probeLimitCells * surfaceCellM
	var values []pipeline.ReportedValue
	var missing map[string]string
	for _, p := range probes {
		vals, ok := probeValuesFor(p, run.Outcome, of, cache, maxDist)
		if !ok {
			if missing == nil {
				missing = map[string]string{}
			}
			missing[p.ID] = sayProbeNotInFluid
			continue
		}
		values = append(values, vals...)
	}
	return values, missing
}

func probeValuesFor(p studybook.Probe, outcome pipeline.Outcome, of study.Study, cache map[sampleKey]cachedSample, maxDist float64) ([]pipeline.ReportedValue, bool) {
	baseKey := sampleKey{id: p.ID, shear: false}
	if p.OnWall {
		baseKey = sampleKey{id: wallsSample, shear: false}
	}
	base, ok := cache[baseKey]
	if !ok {
		return nil, false
	}
	vals, ok := readFluidProbeValues(p, base, outcome, of, maxDist)
	if !ok {
		return nil, false
	}
	if p.OnWall {
		vals = appendWallShearValue(vals, p, outcome, of, cache, maxDist)
	}
	return vals, true
}

func appendWallShearValue(vals []pipeline.ReportedValue, p studybook.Probe, outcome pipeline.Outcome, of study.Study, cache map[sampleKey]cachedSample, maxDist float64) []pipeline.ReportedValue {
	shear, hasShear := cache[sampleKey{id: wallsSample, shear: true}]
	if !hasShear {
		return vals
	}
	sv, ok := readShearProbeValue(p, shear, outcome, of, maxDist)
	if !ok {
		return vals
	}
	return append(vals, sv)
}

func readFluidProbeValues(p studybook.Probe, sample cachedSample, outcome pipeline.Outcome, of study.Study, maxDist float64) ([]pipeline.ReportedValue, bool) {
	at := domain.Point(p.AtM)
	pr, okP := readPressureAt(p.ID, sample, of, at)
	ur, okU := readSpeedAt(p.ID, sample, of, at)
	if !okP || !okU || (maxDist > 0 && pr.DistanceM > maxDist) {
		return nil, false
	}
	return []pipeline.ReportedValue{
		probeReported("probe."+p.ID+".pressure", "Pa", "Pressure", p.AtM, pr, outcome),
		probeReported("probe."+p.ID+".speed", "m/s", "Velocity", p.AtM, ur, outcome),
	}, true
}

func readShearProbeValue(p studybook.Probe, sample cachedSample, outcome pipeline.Outcome, of study.Study, maxDist float64) (pipeline.ReportedValue, bool) {
	tauVals, err := fieldValues(sample.shape, of, studybook.Shear, 1, 0)
	if err != nil {
		return pipeline.ReportedValue{}, false
	}
	r, ok := picture.ReadAt(picture.Layer{ID: wallsSample, Shape: sample.shape, Values: tauVals}, domain.Point(p.AtM))
	if !ok || (maxDist > 0 && r.DistanceM > maxDist) {
		return pipeline.ReportedValue{}, false
	}
	return probeReported("probe."+p.ID+".shear", "Pa", "Wall shear stress", p.AtM, r, outcome), true
}

func probeReported(name, unit, quantity string, atM [3]float64, r picture.Reading, outcome pipeline.Outcome) pipeline.ReportedValue {
	return pipeline.ReportedValue{
		Name:       name,
		Unit:       unit,
		Definition: probeDefinition(quantity, atM, r.DistanceM),
		Value:      r.Value,
		Outcome:    outcome,
	}
}

func probeDefinition(quantity string, atM [3]float64, distanceM float64) string {
	return fmt.Sprintf("%s at the sample point nearest to (%s, %s, %s) mm, %s mm away",
		quantity, formatMM(atM[0]), formatMM(atM[1]), formatMM(atM[2]), formatMM(distanceM))
}

func formatMM(metres float64) string {
	mm := metres * mmPerMetre
	if math.Abs(mm) < 1e-9 {
		mm = 0
	}
	rounded, err := strconv.ParseFloat(strconv.FormatFloat(mm, 'g', 3, 64), 64)
	if err != nil {
		return "0"
	}
	return strconv.FormatFloat(rounded, 'f', -1, 64)
}

func (s *studio) storeProbeValues(key runKey, run studybook.RunSummary, values []pipeline.ReportedValue) error {
	b, open := s.books[key.document]
	if !open {
		return nil
	}
	updatePendingProbeValues(b, key.study, run, values)
	entry, found := b.book.Find(key.study)
	if !found || entry.Run == nil || !sameRun(*entry.Run, run) {
		return nil
	}
	merged := replaceProbeValues(entry.Run.ViewValues, values)
	if slices.Equal(entry.Run.ViewValues, merged) {
		return nil
	}
	entry.Run.ViewValues = merged
	return s.persistProbeValues(b, key.study, merged)
}

func updatePendingProbeValues(b *openBook, studyID string, run studybook.RunSummary, values []pipeline.ReportedValue) {
	if res, waiting := b.results[studyID]; waiting && sameRun(res.summary, run) {
		res.summary.ViewValues = replaceProbeValues(res.summary.ViewValues, values)
		b.results[studyID] = res
	}
}

func (s *studio) persistProbeValues(b *openBook, studyID string, merged []pipeline.ReportedValue) error {
	if t := s.typing; t != nil && t.book == b && t.study == studyID && t.before.Run != nil {
		t.before.Run.ViewValues = slices.Clone(merged)
		return nil
	}
	if b.locked != "" {
		return nil
	}
	return s.save(b)
}

func replaceProbeValues(existing, probeValues []pipeline.ReportedValue) []pipeline.ReportedValue {
	kept := make([]pipeline.ReportedValue, 0, len(existing)+len(probeValues))
	for _, v := range existing {
		if !strings.HasPrefix(v.Name, "probe.") {
			kept = append(kept, v)
		}
	}
	return append(kept, probeValues...)
}

func removeProbeValues(b *openBook, entry *studybook.Entry, viewID string) {
	prefix := "probe." + viewID + "."
	strip := func(vals []pipeline.ReportedValue) []pipeline.ReportedValue {
		return slices.DeleteFunc(slices.Clone(vals), func(v pipeline.ReportedValue) bool {
			return strings.HasPrefix(v.Name, prefix)
		})
	}
	if entry.Run != nil {
		entry.Run.ViewValues = strip(entry.Run.ViewValues)
	}
	if res, waiting := b.results[entry.Study.ID]; waiting {
		res.summary.ViewValues = strip(res.summary.ViewValues)
		b.results[entry.Study.ID] = res
	}
}
