// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/foamlog"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/guard"
	"oblikovati.org/flow/flow/study"
)

// progressPause is less than the 2 s that feature F07.2 permits between updates.
const progressPause = time.Second

func (r *caseRun) solve(ctx context.Context) StageReport {
	if err := os.Remove(r.stopFile()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return faulted("an old stop file cannot be removed", err)
	}
	end := r.runSolver(ctx)
	ev, evidenceErr := r.solveEvidence(end.logPath)
	report := r.judgeSolver(end, ev, evidenceErr)
	if report.Outcome != Failed && report.Outcome != Diverged {
		report = r.collectFields(ctx, report)
	}
	r.report.Values = reportedValues(r.study, r.made.ReferencePressurePa, ev, report.Outcome)
	return report
}

func (r *caseRun) stopFile() string { return filepath.Join(r.folder, casegen.StopFile) }

// runSolver returns after the last progress call. A panic of the watcher stops the solver
// and goes on in this goroutine.
func (r *caseRun) runSolver(ctx context.Context) programEnd {
	watched, stop := context.WithCancel(ctx)
	defer stop()
	ended := make(chan struct{})
	wait := guard.Relay(stop, func() { r.watchIterations(ended) })
	end := r.solveUntil(watched, ended)
	wait()
	return end
}

// solveUntil closes ended after the end of the solver, also after a panic.
func (r *caseRun) solveUntil(ctx context.Context, ended chan<- struct{}) programEnd {
	defer close(ended)
	ladder := foamrun.StopLadder{
		Trigger: func() error { return os.WriteFile(r.stopFile(), nil, 0o600) },
		Grace:   triggerGrace, KillAfter: killAfter,
	}
	request := foamrun.Request{Program: casegen.SimpleFoam.Program, Args: casegen.SimpleFoam.Args, Ranks: r.ranks}
	return r.start(ctx, request, r.logPath(casegen.SimpleFoam), ladder)
}

func (r *caseRun) watchIterations(ended <-chan struct{}) {
	residual := casegen.ResidualFileAt(cmp.Or(r.continueFrom, "0"))
	tail := foamlog.NewTail(filepath.Join(r.folder, filepath.FromSlash(residual)))
	ticker := time.NewTicker(progressPause)
	defer ticker.Stop()
	for running := true; running; {
		select {
		case <-ended:
			running = false
		case <-ticker.C:
		}
		// The rows before a bad line are correct, and a wrong file changes only the
		// progress: the outcome comes from the monitors of the openings.
		if rows, _ := tail.Next(); len(rows) > 0 {
			r.progress(StageSolve, int(rows[len(rows)-1].Time), r.study.Stop.MaxIterations)
		}
	}
}

// solveEvidence reads the files of the solver across all start-time monitor folders.
// On an error the evidence has what was read before it.
func (r *caseRun) solveEvidence(logPath string) (SolveEvidence, error) {
	ev := SolveEvidence{Pressures: map[string][]foamlog.Row{}, Flows: map[string][]foamlog.Row{}, GrossFlows: map[string][]foamlog.Row{},
		AreasM2: map[string]float64{}, PressureScale: r.scale}
	var faults []error
	for _, o := range r.study.Openings {
		var pressureErr, flowErr, grossErr error
		id := string(o.Patch)
		ev.AreasM2[id] = r.made.Openings.AreaM2[o.Patch]
		ev.Pressures[id], pressureErr = MonitorRows(r.folder, casegen.PressureMonitor(o.Patch), casegen.SurfaceValueFile)
		ev.Flows[id], flowErr = MonitorRows(r.folder, casegen.FlowMonitor(o.Patch), casegen.SurfaceValueFile)
		ev.GrossFlows[id], grossErr = MonitorRows(r.folder, casegen.GrossFlowMonitor(o.Patch), casegen.SurfaceValueFile)
		faults = append(faults, pressureErr, flowErr, grossErr)
	}
	faults = append(faults, readFile(logPath, func(log io.Reader) (err error) {
		ev.Converged, ev.Iterations, err = foamlog.ReadConvergence(log)
		return err
	}))
	return ev, errors.Join(faults...)
}

// judgeSolver uses the evidence of a log with an end. Without one, the monitors can
// still show that the values were not bounded, and this is then the nearer reason.
func (r *caseRun) judgeSolver(end programEnd, ev SolveEvidence, evidenceErr error) StageReport {
	report := r.judge(end)
	if report.Outcome != Complete {
		return addDivergence(report, end, ev)
	}
	if evidenceErr != nil {
		return faulted("the monitors of the solver cannot be read", evidenceErr)
	}
	report.Outcome, report.Reason = JudgeSolve(ev, r.study.Stop)
	return r.checkFlow(report, ev)
}

// addDivergence changes a crash with values out of bounds to Diverged. A cancel stays
// Stopped, because the values of the first iterations can be out of bounds in a
// correct run.
func addDivergence(report StageReport, end programEnd, ev SolveEvidence) StageReport {
	if missingRows(ev) != "" {
		return report
	}
	reason := unboundedValue(ev)
	if reason == "" || (report.Outcome == Failed && end.exit.Code == 0) {
		return report
	}
	if report.Outcome == Failed {
		report.Outcome = Diverged
	}
	report.Reason = reason + "; " + report.Reason
	return report
}

// regimeFault is the first opening whose flow is not laminar.
func (r *caseRun) regimeFault(ev SolveEvidence) flowFault {
	findings := r.regimeFindings(ev)
	if len(findings) == 0 {
		return flowFault{}
	}
	first := findings[0]
	source := r.study.RegimeSource(first)
	return flowFault{source, fmt.Sprintf("%s: opening %s: %s", first.Code, r.patchOf(source), first.Message)}
}

// regimeFindings compares the flow of each opening with the limit for laminar flow.
// The flow counts without the permitted error, so that a study at the limit that
// passed the check before the run also passes this one.
func (r *caseRun) regimeFindings(ev SolveEvidence) []study.Finding {
	measured := study.Study{Fluid: r.study.Fluid}
	for _, o := range r.study.Openings {
		flow := lastValue(ev.Flows[string(o.Patch)]) * (1 - massLimit)
		c, _ := r.study.ConditionOn(o.Patch)
		measured.Conditions = append(measured.Conditions, study.Condition{
			ID: c.ID, Kind: study.ConditionFlowRateInlet, Patch: o.Patch,
			Value: study.Quantity{Value: flow, Unit: "m3/s"},
		})
	}
	return study.CheckRegime(measured, r.made.Openings.DiameterM, r.made.Openings.AreaM2)
}

// patchOf gives the patch of a source, which can be a condition or a patch, and ""
// without a source.
func (r *caseRun) patchOf(source *study.Source) string {
	if source == nil {
		return ""
	}
	i := slices.IndexFunc(r.study.Conditions, func(c study.Condition) bool { return c.ID == source.ID })
	if source.Kind != study.SourceCondition || i < 0 {
		return source.ID
	}
	return string(r.study.Conditions[i].Patch)
}
