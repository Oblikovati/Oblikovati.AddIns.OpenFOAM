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
	key           runKey
	study         study.Study // deep copy of the study of the run
	run           studybook.RunSummary
	views         studybook.Views
	targets       []viewTarget
	toSample      []viewTarget
	carry         map[sampleKey]cachedSample
	missing       map[string]string
	program       foamrun.Runtime
	asked         bool
	drag          *dragMove      // non-nil while sampling a provisional section drag
	pendingStream *pendingStream // non-nil while sampling a newly added streamline set
	cancel        context.CancelFunc
}

type jobResult struct {
	cache   map[sampleKey]cachedSample
	missing map[string]string
	picture *resultPicture
}

// take runs outside the mailbox goroutine and samples every needed view sequentially.
func (j *viewJob) take(ctx context.Context, deps Deps) (jobResult, error) {
	store, err := openStore(deps.StoreRoot)
	if err != nil {
		return jobResult{}, err
	}
	engine := pipeline.Engine{Runtime: j.program, Window: deps.Window, Runner: deps.Runner, Store: store}
	cache := maps.Clone(j.carry)
	if cache == nil {
		cache = map[sampleKey]cachedSample{}
	}
	missing := maps.Clone(j.missing)
	if missing == nil {
		missing = map[string]string{}
	}
	if err := j.sampleAll(ctx, engine, deps.StoreRoot, cache, missing); err != nil {
		return jobResult{}, err
	}
	present := keepPresent(j.targets, cache)
	pic, err := buildPicture(j.run, j.study, j.views.EffectiveQuantity(), present, cache)
	return jobResult{cache: cache, missing: missing, picture: pic}, err
}

func (j *viewJob) sampleAll(ctx context.Context, engine pipeline.Engine, storeRoot func() (string, error), cache map[sampleKey]cachedSample, missing map[string]string) error {
	for _, target := range j.toSample {
		sample, err := j.sampleOne(ctx, engine, storeRoot, target)
		if err == nil {
			cache[target.key()] = sample
			continue
		}
		if target.kind == viewWalls || ctx.Err() != nil {
			return err
		}
		if runErr := j.isOfThisRun(storeRoot); runErr != nil {
			return runErr
		}
		if refusal := j.provisionalRefusal(target.id, err); refusal != nil {
			return refusal
		}
		missing[target.id] = err.Error()
	}
	return nil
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

func (j *viewJob) sampleOne(ctx context.Context, engine pipeline.Engine, storeRoot func() (string, error), target viewTarget) (cachedSample, error) {
	samples, err := engine.TakeSamples(ctx, j.study, target.request())
	if err == nil {
		err = j.isOfThisRun(storeRoot)
	}
	if err != nil {
		return cachedSample{}, err
	}
	j.run.Outcome = samples.Outcome
	return cachedSample{target: target, shape: samples.Shapes[target.id], warnings: samples.Warnings}, nil
}

// isOfThisRun compares the part. The engine compares the study, but a copy of a document has a
// study with the same ID, and the two have one case folder.
func (j *viewJob) isOfThisRun(storeRoot func() (string, error)) error {
	root, err := storeRoot()
	if err != nil {
		return err
	}
	report, found, err := pipeline.LastReport(root, j.study.ID)
	if err != nil || !found || report.Fingerprint != j.run.Fingerprint {
		return pipeline.NotReadyError{Cause: errors.Join(errors.New("the case is not that of the last run, expected a case of the same part"), err)}
	}
	return nil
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
