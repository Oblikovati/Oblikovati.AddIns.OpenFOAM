// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/study"
)

// continueDictPaths are the solver dictionaries rewritten when continuing without re-meshing.
var continueDictPaths = []string{
	"system/controlDict",
	"system/fvSolution",
	"system/fvSchemes",
	"system/decomposeParDict",
}

// Continue resumes the solver from the last complete time folder of s without re-meshing,
// using an explicit number of ranks. It returns NotReadyError when no resumable case exists,
// when the mesh or part changed, or when MaxIterations is not above the last iteration.
//
//	report, err := engine.Continue(ctx, s, snap, 2)
func (e Engine) Continue(ctx context.Context, s study.Study, snap domain.Snapshot, ranks int) (Report, error) {
	return e.continueWithRule(ctx, s, snap, ranks, exactly(ranks))
}

// ContinueOnCores resumes the solver from the last complete time folder without re-meshing,
// choosing ranks from physicalCores and the existing mesh cell count.
//
//	report, err := engine.ContinueOnCores(ctx, s, snap, pipeline.PhysicalCores())
func (e Engine) ContinueOnCores(ctx context.Context, s study.Study, snap domain.Snapshot, physicalCores int) (Report, error) {
	return e.continueWithRule(ctx, s, snap, 1, upToCores(physicalCores))
}

func (e Engine) continueWithRule(ctx context.Context, s study.Study, snap domain.Snapshot, prepRanks int, rule rankRule) (Report, error) {
	report := e.newReport(s)
	made, scale, err := prepare(s, snap, prepRanks)
	if err != nil {
		return report, NotReadyError{err}
	}
	if err := e.checkStart(scale); err != nil {
		return report, err
	}
	return e.executeContinue(ctx, s, snap, made, scale, rule, report)
}

func (e Engine) executeContinue(ctx context.Context, s study.Study, snap domain.Snapshot, made casegen.Case, scale float64, rule rankRule, report Report) (Report, error) {
	lock, err := e.Store.lock(ctx, s.ID)
	if err == nil {
		defer lock.release()
	}
	if ctx.Err() != nil {
		report.Outcome = Stopped
		return report, nil
	}
	if err != nil {
		return report, err
	}
	return e.continueLocked(ctx, lock, s, snap, made, scale, rule, report)
}

func (e Engine) continueLocked(ctx context.Context, lock *caseLock, s study.Study, snap domain.Snapshot, made casegen.Case, scale float64, rule rankRule, report Report) (Report, error) {
	folder, err := e.Store.CaseFolder(s.ID)
	if err != nil {
		return report, err
	}
	meshKey := casegen.MeshKey(made, e.Runtime.Version().API)
	existing, startTime, err := validateContinue(folder, s, snap, meshKey)
	if err != nil {
		return report, NotReadyError{err}
	}
	return e.runContinue(ctx, lock, folder, s, snap, made, scale, rule, existing, startTime, meshKey, report)
}

func (e Engine) runContinue(ctx context.Context, lock *caseLock, folder string, s study.Study, snap domain.Snapshot,
	made casegen.Case, scale float64, rule rankRule, existing Report, startTime, meshKey string, report Report) (Report, error) {
	ranks := rule(existing.Mesh.Cells)
	if err := prepareContinueFolder(folder, made, ranks, startTime); err != nil {
		return report, err
	}
	report = carryMeshReport(report, existing, snap.Fingerprint(), meshKey, ranks, made.Notices)
	run := &caseRun{
		engine: e, lock: lock, folder: folder, made: made, study: s,
		scale: scale, rule: rule, ranks: ranks, continueFrom: startTime, report: report,
	}
	return keepReport(folder, run.runSolverStages(ctx)), nil
}

func validateContinue(folder string, s study.Study, snap domain.Snapshot, meshKey string) (Report, string, error) {
	existing, err := readReport(folder)
	if err != nil {
		return Report{}, "", err
	}
	if err := checkContinueReport(existing, snap, meshKey); err != nil {
		return Report{}, "", err
	}
	startTime, err := checkContinueFields(folder, s.Stop.MaxIterations)
	if err != nil {
		return Report{}, "", err
	}
	return existing, startTime, nil
}

func checkContinueReport(existing Report, snap domain.Snapshot, meshKey string) error {
	if !existing.Outcome.CanSample() {
		return fmt.Errorf("the last run ended as %s, expected Stopped, NotConverged, or Complete to continue", existing.Outcome)
	}
	if existing.MeshKey == "" || existing.MeshKey != meshKey {
		return fmt.Errorf("the mesh changed after the last run (was %q, now %q): expected an unchanged mesh; solve from the start", existing.MeshKey, meshKey)
	}
	if existing.Fingerprint != "" && existing.Fingerprint != snap.Fingerprint() {
		return fmt.Errorf("the part changed after the last run (was %q, now %q): expected an unchanged part; solve from the start", existing.Fingerprint, snap.Fingerprint())
	}
	return nil
}

func checkContinueFields(folder string, maxIterations int) (string, error) {
	if fields := checkFields(folder); fields.Outcome != Complete {
		return "", fmt.Errorf("cannot continue without complete fields: %s", fields.Text())
	}
	startTime, err := lastTime(folder)
	if err != nil {
		return "", fmt.Errorf("read last time folder in %q: %w", folder, err)
	}
	startIter, convErr := strconv.Atoi(startTime)
	if startTime == "" || convErr != nil || startIter <= 0 {
		return "", fmt.Errorf("last time folder is %q, expected a positive iteration number", startTime)
	}
	if maxIterations <= startIter {
		return "", fmt.Errorf("maxIterations is %d, expected more than the last completed iteration %d; increase iterations to continue", maxIterations, startIter)
	}
	return startTime, nil
}

func prepareContinueFolder(folder string, made casegen.Case, ranks int, startTime string) error {
	files, err := continueSolverFiles(made, ranks)
	if err != nil {
		return err
	}
	if err := writeCase(folder, files); err != nil {
		return err
	}
	if err := cleanRestartMonitors(folder, startTime); err != nil {
		return err
	}
	return removeSolverLogs(folder)
}

func continueSolverFiles(made casegen.Case, ranks int) ([]casegen.File, error) {
	var files []casegen.File
	for _, f := range made.Files {
		if slices.Contains(continueDictPaths, f.Path) {
			files = append(files, f)
		}
	}
	if ranks != made.Ranks {
		ranksFile, err := casegen.RanksFile(ranks)
		if err != nil {
			return nil, err
		}
		files = replaceCaseFile(files, ranksFile)
	}
	return files, nil
}

func replaceCaseFile(files []casegen.File, replacement casegen.File) []casegen.File {
	if i := slices.IndexFunc(files, func(f casegen.File) bool { return f.Path == replacement.Path }); i >= 0 {
		files[i] = replacement
		return files
	}
	return append(files, replacement)
}

func removeSolverLogs(folder string) error {
	var errs []error
	for _, step := range []casegen.Step{casegen.DecomposeLatest, casegen.SimpleFoam, casegen.ReconstructPar} {
		if err := os.Remove(filepath.Join(folder, LogFile(step))); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func carryMeshReport(report, existing Report, fingerprint, meshKey string, ranks int, notices []study.Finding) Report {
	report.Fingerprint = fingerprint
	report.Mesh = existing.Mesh
	report.DryPatches = existing.DryPatches
	report.SurfaceCellM = existing.SurfaceCellM
	report.MeshKey = meshKey
	report.Ranks = ranks
	report.Warnings = carryMeshWarnings(existing.Warnings, noticeTexts(notices))
	if i := slices.IndexFunc(existing.Stages, func(st StageReport) bool { return st.Stage == StageMesh }); i >= 0 {
		report.Stages = append(report.Stages, existing.Stages[i])
	}
	report.Outcome = Complete // mesh stage already complete; solver stages overwrite this
	return report
}

func carryMeshWarnings(existing, notices []string) []string {
	warnings := slices.Clone(notices)
	for _, w := range existing {
		if (strings.HasPrefix(w, "layers:") || w == permittedBadMeshWarning) && !slices.Contains(warnings, w) {
			warnings = append(warnings, w)
		}
	}
	return warnings
}
