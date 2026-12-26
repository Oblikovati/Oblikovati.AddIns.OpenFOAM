// SPDX-License-Identifier: GPL-3.0-or-later

// Package pipeline makes the case of a study, runs the OpenFOAM programs in order,
// and decides the outcome of each stage from evidence.
package pipeline

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/study"
)

// Progress gets the start of each stage, with the iteration 0, and the iterations of
// the solver. maximum is 0 for a stage without iterations. The calls of one run come
// one after the other, but not all from the same goroutine.
type Progress func(stage string, iteration, maximum int)

// Engine runs studies. It has no state of its own, so runs of different studies can
// go on at the same time. A second run of the same study waits for the first one.
// Progress can be nil.
type Engine struct {
	Runtime  foamrun.Runtime
	Window   foamrun.Window
	Runner   foamrun.Runner
	Store    Store
	Progress Progress
}

const (
	// triggerGrace is the time in which the solver ends its iteration and writes.
	triggerGrace = 30 * time.Second
	// killAfter is longer than the 10 s of "docker stop -t 10".
	killAfter = 15 * time.Second
)

// NotReadyError is the refusal of a study before its run: no case was written, and
// no program started.
type NotReadyError struct{ Cause error }

// Error is the reason of the refusal, which names the value and what the run expects.
//
//	fmt.Fprintln(os.Stderr, pipeline.NotReadyError{Cause: err}.Error())
func (e NotReadyError) Error() string { return e.Cause.Error() }

// Unwrap gives the reason of the refusal.
//
//	fault := errors.Unwrap(err)
func (e NotReadyError) Unwrap() error { return e.Cause }

// Run makes the case of a study from the facets of its body and executes it. A study
// that is not ready is a NotReadyError, and no program starts. The solver has the given
// number of ranks, also for a small mesh.
//
//	report, err := engine.Run(ctx, s, snap, 4)
func (e Engine) Run(ctx context.Context, s study.Study, snap domain.Snapshot, ranks int) (Report, error) {
	return e.prepareAndExecute(ctx, s, snap, ranks, exactly(ranks))
}

// RunOnCores is Run for a user who gives no number of ranks. DefaultRanks decides it from
// the counted cells after the mesh stage, which always has 1 rank.
//
//	report, err := engine.RunOnCores(ctx, s, snap, pipeline.PhysicalCores())
func (e Engine) RunOnCores(ctx context.Context, s study.Study, snap domain.Snapshot, physicalCores int) (Report, error) {
	return e.prepareAndExecute(ctx, s, snap, 1, upToCores(physicalCores))
}

// prepareAndExecute makes the case for a first number of ranks, which the rule can change.
func (e Engine) prepareAndExecute(ctx context.Context, s study.Study, snap domain.Snapshot, ranks int, rule rankRule) (Report, error) {
	report := e.newReport(s)
	made, scale, err := prepare(s, snap, ranks)
	if err != nil {
		return report, NotReadyError{err}
	}
	report.Fingerprint = snap.Fingerprint()
	return e.execute(ctx, made, s, scale, rule, report)
}

// prepare makes the case and its pressure scale.
func prepare(s study.Study, snap domain.Snapshot, ranks int) (casegen.Case, float64, error) {
	in, err := casegen.NewInput(s, snap, ranks)
	if err != nil {
		return casegen.Case{}, 0, err
	}
	made, err := casegen.Generate(in)
	if err != nil {
		return casegen.Case{}, 0, err
	}
	scale, err := studyScale(s, made.Openings, in.Surface)
	return made, scale, err
}

// Execute writes a case into the store and runs its programs. The scale comes from
// PressureScale and is the size of the kinematic pressure differences in m²/s². The
// error is for a run that did not start. The faults of a run, and also a cancel, are
// in the report. The report is also a file in the case folder, for Sample.
//
//	report, err := engine.Execute(ctx, made, s, 1.3e-4, 4)
func (e Engine) Execute(ctx context.Context, c casegen.Case, s study.Study, scale float64, ranks int) (Report, error) {
	if ranks < 1 {
		return e.newReport(s), fmt.Errorf("the run is for %d ranks, expected 1 or more", ranks)
	}
	return e.execute(ctx, c, s, scale, exactly(ranks), e.newReport(s))
}

// execute continues a report that has the sources of the run.
func (e Engine) execute(ctx context.Context, c casegen.Case, s study.Study, scale float64, rule rankRule, report Report) (Report, error) {
	if err := e.checkStart(scale); err != nil {
		return report, err
	}
	lock, err := e.Store.lock(ctx, s.ID)
	if err == nil {
		defer lock.release()
	}
	if ctx.Err() != nil { // the case of the last run stays
		report.Outcome = Stopped
		return report, nil
	}
	if err != nil {
		return report, err
	}
	folder, err := e.Store.replaceCase(s.ID, c.Files)
	if err != nil {
		return report, err
	}
	report.SurfaceCellM, report.Warnings, report.MeshKey = c.SurfaceCellM, noticeTexts(c.Notices), casegen.MeshKey(c, e.Runtime.Version().API)
	run := &caseRun{engine: e, lock: lock, folder: folder, made: c, study: s, scale: scale, rule: rule, report: report}
	return keepReport(folder, run.stages(ctx)), nil
}

func noticeTexts(notices []study.Finding) []string {
	var texts []string
	for _, n := range notices {
		texts = append(texts, n.Code+": "+n.Message)
	}
	return texts
}

func (e Engine) newReport(s study.Study) Report {
	return Report{Format: ReportFormat, StudyDigest: s.Digest(), RuntimeLabel: e.Runtime.Label(), Version: e.Runtime.Version(), Outcome: Failed}
}

func (e Engine) checkStart(scale float64) error {
	if err := e.Window.Accept(e.Runtime.Version()); err != nil {
		return err
	}
	if !(scale > 0) || !isFinite(scale) {
		return fmt.Errorf("the pressure scale is %g m2/s2, expected a finite number above 0", scale)
	}
	return nil
}

// caseRun is one run in one case folder. ranks is 0 until fitRanks.
type caseRun struct {
	engine       Engine
	lock         *caseLock
	folder       string
	made         casegen.Case
	study        study.Study
	scale        float64
	rule         rankRule
	ranks        int
	continueFrom string // non-empty start time folder when continuing without re-meshing
	report       Report
}

// stages goes on only after a stage that is Complete. The mesh decides which stages follow it.
func (r *caseRun) stages(ctx context.Context) Report {
	r.perform(ctx, stage{StageMesh, 0, r.mesh})
	return r.runSolverStages(ctx)
}

func (r *caseRun) runSolverStages(ctx context.Context) Report {
	for _, next := range r.stagesOfSolver() {
		if r.report.Outcome != Complete {
			break
		}
		r.perform(ctx, next)
	}
	return r.report
}

func (r *caseRun) perform(ctx context.Context, s stage) {
	r.progress(s.name, 0, s.maximum)
	report := s.run(ctx)
	report.Stage = s.name
	r.report.Stages = append(r.report.Stages, report)
	r.report.Outcome = report.Outcome
}

func (r *caseRun) progress(stage string, iteration, maximum int) {
	if r.engine.Progress != nil {
		r.engine.Progress(stage, iteration, maximum)
	}
}

// program runs one program with the usual stop and its log in the case folder.
func (r *caseRun) program(ctx context.Context, step casegen.Step) programEnd {
	return r.programWithLog(ctx, step, r.logPath(step))
}

// programWithLog has the usual stop: the end signal at once.
func (r *caseRun) programWithLog(ctx context.Context, step casegen.Step, logPath string) programEnd {
	request := foamrun.Request{Program: step.Program, Args: step.Args, Ranks: 1}
	return r.start(ctx, request, logPath, foamrun.StopLadder{KillAfter: killAfter})
}

// LogFile is the log of a program, relative to the case folder.
//
//	name := pipeline.LogFile(casegen.SimpleFoam) // "log.simpleFoam"
func LogFile(step casegen.Step) string { return "log." + step.Program }

func (r *caseRun) logPath(step casegen.Step) string { return filepath.Join(r.folder, LogFile(step)) }

func (r *caseRun) start(ctx context.Context, request foamrun.Request, logPath string, ladder foamrun.StopLadder) programEnd {
	request.RunName, request.CaseDir = "flow-"+r.study.ID+"-"+request.Program, r.folder
	end := programEnd{program: request.Program, logPath: logPath}
	if r.lock.kept {
		end.err = fmt.Errorf("not started: an earlier program of this run: %w", foamrun.ErrStillRuns)
		return end
	}
	spec, err := r.engine.Runtime.Process(request)
	if err != nil {
		end.err = err
		return end
	}
	spec.OnStart = r.lock.recordProgram
	end.exit, end.err = r.engine.Runner.Run(ctx, spec, end.logPath, ladder)
	if cancelledBeforeStart(ctx, end) {
		end.exit.StoppedBy, end.err = "before the start", nil
	}
	if errors.Is(end.err, foamrun.ErrStillRuns) {
		end.err = r.keepLock(end.err)
	}
	return end
}

// keepLock tells the user why the lock file is there after the run.
func (r *caseRun) keepLock(fault error) error {
	stays := fmt.Errorf("%w; the lock file %s stays, and the next start of this study ends the program first", fault, r.lock.path)
	return errors.Join(stays, r.lock.keep())
}

// cancelledBeforeStart is false for each fault of the runner itself. Such a fault,
// for example a container that can still run, must stay in the report, also when a
// cancel comes at the same time.
func cancelledBeforeStart(ctx context.Context, end programEnd) bool {
	return ctx.Err() != nil && end.exit.Code == -1 && end.exit.StoppedBy == "" && errors.Is(end.err, ctx.Err())
}

func (r *caseRun) judge(end programEnd) StageReport {
	return judgeProgram(end, r.folder, r.made)
}
