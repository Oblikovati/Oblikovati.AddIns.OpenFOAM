// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"context"
	"errors"
	"maps"

	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

// viewJob samples the views that are missing from the cache for one run. Only its worker
// accesses it after start. The studio compares, cancels, and inspects asked.
type viewJob struct {
	key            runKey
	study          study.Study // deep copy of the study of the run
	run            studybook.RunSummary
	views          studybook.Views
	targets        []viewTarget
	toSample       []viewTarget
	carry          map[sampleKey]cachedSample
	forcesToSample []studybook.ForceGroup
	forceCarry     map[string]cachedForce
	missing        map[string]string
	program        foamrun.Runtime
	asked          bool
	drag           *dragMove      // non-nil while sampling a provisional section drag
	pendingStream  *pendingStream // non-nil while sampling a newly added streamline set
	cancel         context.CancelFunc
}

type jobResult struct {
	cache        map[sampleKey]cachedSample
	forces       map[string]cachedForce
	missing      map[string]string
	picture      *resultPicture
	surfaceCellM float64
	probeValues  []pipeline.ReportedValue
	forceValues  []pipeline.ReportedValue
}

// take runs outside the mailbox goroutine and samples every needed view sequentially.
func (j *viewJob) take(ctx context.Context, deps Deps) (jobResult, error) {
	store, err := openStore(deps.StoreRoot)
	if err != nil {
		return jobResult{}, err
	}
	report, err := j.readRunReport(deps.StoreRoot)
	if err != nil {
		return jobResult{}, err
	}
	engine := pipeline.Engine{Runtime: j.program, Window: deps.Window, Runner: deps.Runner, Store: store}
	cache, forces, missing := cloneJobState(j.carry, j.forceCarry, j.missing)
	if err := j.sampleAll(ctx, engine, deps.StoreRoot, report.SurfaceCellM, cache, missing); err != nil {
		return jobResult{}, err
	}
	if err := j.sampleForces(ctx, engine, deps.StoreRoot, forces, missing); err != nil {
		return jobResult{}, err
	}
	return j.finishResult(report.SurfaceCellM, cache, forces, missing)
}

func (j *viewJob) finishResult(surfaceCellM float64, cache map[sampleKey]cachedSample, forces map[string]cachedForce, missing map[string]string) (jobResult, error) {
	probeValues, probeMissing := evaluateProbes(j.views.Probes, j.run, j.study, cache, surfaceCellM)
	maps.Copy(missing, probeMissing)
	forceValues := evaluateForces(j.views.Forces, j.run, j.study, forces)
	pic, err := buildPicture(j.run, j.study, j.views.EffectiveQuantity(), keepPresent(j.targets, cache), cache)
	return jobResult{
		cache: cache, forces: forces, missing: missing, picture: pic,
		surfaceCellM: surfaceCellM, probeValues: probeValues, forceValues: forceValues,
	}, err
}

func cloneJobState(carry map[sampleKey]cachedSample, forceCarry map[string]cachedForce, missing map[string]string) (map[sampleKey]cachedSample, map[string]cachedForce, map[string]string) {
	c, f, m := maps.Clone(carry), maps.Clone(forceCarry), maps.Clone(missing)
	if c == nil {
		c = map[sampleKey]cachedSample{}
	}
	if f == nil {
		f = map[string]cachedForce{}
	}
	if m == nil {
		m = map[string]string{}
	}
	return c, f, m
}

func (j *viewJob) sampleAll(ctx context.Context, engine pipeline.Engine, storeRoot func() (string, error), surfaceCellM float64, cache map[sampleKey]cachedSample, missing map[string]string) error {
	for _, target := range j.toSample {
		sample, err := j.sampleOne(ctx, engine, storeRoot, surfaceCellM, target)
		if err == nil {
			cache[target.key()] = sample
			continue
		}
		if target.kind == viewWalls || ctx.Err() != nil {
			return err
		}
		if _, runErr := j.readRunReport(storeRoot); runErr != nil {
			return runErr
		}
		if refusal := j.provisionalRefusal(target.id, err); refusal != nil {
			return refusal
		}
		missing[target.id] = missingMessage(target.kind, err)
	}
	return nil
}

func missingMessage(kind viewKind, err error) string {
	if kind == viewProbe {
		return sayProbeNotInFluid
	}
	return err.Error()
}

func (j *viewJob) provisionalRefusal(targetID string, err error) error {
	if j.drag != nil && targetID == j.drag.viewID {
		return dragRefusedError{reason: err.Error()}
	}
	if j.pendingStream != nil && targetID == j.pendingStream.stream.ID {
		return streamRefusedError{reason: err.Error()}
	}
	return nil
}

func (j *viewJob) sampleOne(ctx context.Context, engine pipeline.Engine, storeRoot func() (string, error), surfaceCellM float64, target viewTarget) (cachedSample, error) {
	samples, err := engine.TakeSamples(ctx, j.study, target.request(surfaceCellM))
	if err == nil {
		_, err = j.readRunReport(storeRoot)
	}
	if err != nil {
		return cachedSample{}, err
	}
	j.run.Outcome = samples.Outcome
	return cachedSample{target: target, shape: samples.Shapes[target.id], warnings: samples.Warnings}, nil
}

// readRunReport verifies the case matches the last run and returns its report (with SurfaceCellM).
func (j *viewJob) readRunReport(storeRoot func() (string, error)) (pipeline.Report, error) {
	root, err := storeRoot()
	if err != nil {
		return pipeline.Report{}, err
	}
	report, found, err := pipeline.LastReport(root, j.study.ID)
	if err != nil || !found || report.Fingerprint != j.run.Fingerprint {
		return pipeline.Report{}, pipeline.NotReadyError{Cause: errors.Join(errors.New("the case is not that of the last run, expected a case of the same part"), err)}
	}
	return report, nil
}

func keepPresent(targets []viewTarget, cache map[sampleKey]cachedSample) []viewTarget {
	present := make([]viewTarget, 0, len(targets))
	for _, t := range targets {
		if _, ok := cache[t.key()]; ok {
			present = append(present, t)
		}
	}
	return present
}
