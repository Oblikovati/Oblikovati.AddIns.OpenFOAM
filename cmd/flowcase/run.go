// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/pipeline"
)

const noRuntime = "no OpenFOAM installation was found: expected WM_PROJECT_DIR, " +
	"a package in /usr/lib/openfoam, or a local docker or podman image"

// runtimes lists each installation, also outside the version window.
func (t tool) runtimes(ctx context.Context, _ arguments) verdict {
	list := []runtimeResult{}
	for _, r := range foamrun.Discover(ctx, t.probe, "") {
		list = append(list, runtimeResult{Label: r.Label(), Version: r.Version().API, Tested: t.window.Accept(r.Version()) == nil})
	}
	if ctx.Err() != nil {
		return refused(exitStopped, errors.New("the search for OpenFOAM was stopped"))
	}
	if len(list) == 0 {
		fmt.Fprintln(t.stderr, noRuntime)
	}
	return verdict{code: exitComplete, body: runtimesResult{list}}
}

// run makes the case in the store and runs it.
func (t tool) run(ctx context.Context, args arguments) verdict {
	s, snap, refusal := t.ready(args)
	if refusal != nil {
		return *refusal
	}
	engine, _, refusal := t.engineFor(ctx, args, s.ID)
	if refusal != nil {
		return *refusal
	}
	report, err := engine.Run(ctx, s, snap, args.ranks)
	return runVerdict(report, err)
}

// engineFor gives the engine for the flags of a command, and the folder of the case
// of the study.
func (t tool) engineFor(ctx context.Context, args arguments, studyID string) (engine pipeline.Engine, folder string, refusal *verdict) {
	store, folder, err := t.openStore(args.store, studyID)
	if err != nil {
		v := refused(exitRefused, err)
		return pipeline.Engine{}, "", &v
	}
	chosen, refusal := t.selectRuntime(ctx, args.runtime)
	if refusal != nil {
		return pipeline.Engine{}, "", refusal
	}
	fmt.Fprintf(t.stderr, "runtime: %s\ncase folder: %s\n", chosen.Label(), folder)
	return pipeline.Engine{Runtime: chosen, Window: t.window, Runner: t.runner, Store: store, Progress: t.progress}, folder, nil
}

// openStore gives the store and the folder of the case of the study in it.
func (t tool) openStore(root, studyID string) (pipeline.Store, string, error) {
	if root == "" {
		return t.defaultStore(studyID)
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return pipeline.Store{}, "", err
	}
	return storeAt(root, studyID)
}

// defaultStore tells how to select a different folder, when the one of the user
// cannot be used, for example below a home folder with a space.
func (t tool) defaultStore(studyID string) (pipeline.Store, string, error) {
	store, folder, err := t.userStore(studyID)
	if err != nil {
		err = fmt.Errorf("the default case store: %w; select a different folder with -store", err)
	}
	return store, folder, err
}

func (t tool) userStore(studyID string) (pipeline.Store, string, error) {
	root, err := t.storeRoot()
	if err != nil {
		return pipeline.Store{}, "", err
	}
	return storeAt(root, studyID)
}

func storeAt(root, studyID string) (pipeline.Store, string, error) {
	store, err := pipeline.OpenStore(root)
	if err != nil {
		return pipeline.Store{}, "", err
	}
	folder, err := store.CaseFolder(studyID)
	return store, folder, err
}

// selectRuntime takes the runtime with the label. Without a label it takes the
// first one of the search that is in the version window.
func (t tool) selectRuntime(ctx context.Context, label string) (foamrun.Runtime, *verdict) {
	found := foamrun.Discover(ctx, t.probe, "")
	if ctx.Err() != nil {
		v := refused(exitStopped, errors.New("stopped before the run started"))
		return nil, &v
	}
	if len(found) == 0 {
		return nil, refusedRuntime(errors.New(noRuntime), found)
	}
	i := slices.IndexFunc(found, func(r foamrun.Runtime) bool { return r.Label() == label })
	if label == "" {
		i = max(0, slices.IndexFunc(found, func(r foamrun.Runtime) bool { return t.window.Accept(r.Version()) == nil }))
	}
	if i < 0 {
		return nil, refusedRuntime(fmt.Errorf("no runtime has the label %q, expected one of: %s", label, strings.Join(labelsOf(found), "; ")), found)
	}
	if err := t.window.Accept(found[i].Version()); err != nil {
		return nil, refusedRuntime(fmt.Errorf("runtime %q: %w", found[i].Label(), err), found)
	}
	return found[i], nil
}

func refusedRuntime(err error, found []foamrun.Runtime) *verdict {
	return &verdict{code: exitRefused, body: errorResult{Error: err.Error(), Runtimes: labelsOf(found)}, err: err}
}

func labelsOf(found []foamrun.Runtime) []string {
	var labels []string
	for _, r := range found {
		labels = append(labels, r.Label())
	}
	return labels
}

func (t tool) progress(stage string, iteration, maximum int) {
	if maximum == 0 || iteration == 0 {
		fmt.Fprintln(t.stderr, stage)
		return
	}
	fmt.Fprintf(t.stderr, "%s: iteration %d of %d\n", stage, iteration, maximum)
}

var outcomeCodes = map[pipeline.Outcome]int{
	pipeline.Complete:     exitComplete,
	pipeline.NotConverged: exitNotConverged,
	pipeline.Diverged:     exitDiverged,
	pipeline.Stopped:      exitStopped,
	pipeline.Failed:       exitFailed,
}

func runVerdict(report pipeline.Report, err error) verdict {
	var notReady pipeline.NotReadyError
	if errors.As(err, &notReady) {
		return refused(exitRefused, err)
	}
	if err != nil {
		return refused(exitFailed, err)
	}
	for _, stage := range report.Stages {
		if text := stage.Text(); text != "" {
			err = fmt.Errorf("%s: %s: %s", stage.Stage, stage.Outcome, text)
		}
	}
	return verdict{code: outcomeCode(report.Outcome), body: reportResult{report}, err: err}
}

func outcomeCode(outcome pipeline.Outcome) int {
	code, known := outcomeCodes[outcome]
	if !known {
		return exitFailed
	}
	return code
}
