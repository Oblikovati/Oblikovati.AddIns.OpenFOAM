// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/foamlog"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/study"
)

// progressPause is less than the 2 s that feature F07.2 permits between updates.
const progressPause = time.Second

func (r *caseRun) solve(ctx context.Context) StageReport {
	if err := os.Remove(r.stopFile()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return failure(withFault("an old stop file cannot be removed", err))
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

// runSolver returns after the last progress call.
func (r *caseRun) runSolver(ctx context.Context) programEnd {
	ended, watched := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(watched)
		r.watchIterations(ended)
	}()
	ladder := foamrun.StopLadder{
		Trigger: func() error { return os.WriteFile(r.stopFile(), nil, 0o600) },
		Grace:   triggerGrace, KillAfter: killAfter,
	}
	request := foamrun.Request{Program: casegen.SimpleFoam.Program, Args: casegen.SimpleFoam.Args, Ranks: r.ranks}
	end := r.start(ctx, request, r.logPath(casegen.SimpleFoam), ladder)
	close(ended)
	<-watched
	return end
}

func (r *caseRun) watchIterations(ended <-chan struct{}) {
	tail := foamlog.NewTail(filepath.Join(r.folder, filepath.FromSlash(casegen.ResidualFile)))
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

// solveEvidence reads the files of the solver. On an error the evidence has what
// was read before it.
func (r *caseRun) solveEvidence(logPath string) (SolveEvidence, error) {
	ev := SolveEvidence{Pressures: map[string][]foamlog.Row{}, Flows: map[string][]foamlog.Row{}, AreasM2: map[string]float64{}, PressureScale: r.scale}
	var faults []error
	for _, o := range r.study.Openings {
		var err error
		id := string(o.Patch)
		ev.AreasM2[id] = r.made.Openings.AreaM2[o.Patch]
		ev.Pressures[id], err = r.monitorRows(casegen.PressureFile(o.Patch))
		faults = append(faults, err)
		ev.Flows[id], err = r.monitorRows(casegen.FlowFile(o.Patch))
		faults = append(faults, err)
	}
	faults = append(faults, readFile(logPath, func(log io.Reader) (err error) {
		ev.Converged, ev.Iterations, err = foamlog.ReadConvergence(log)
		return err
	}))
	return ev, errors.Join(faults...)
}

func (r *caseRun) monitorRows(name string) ([]foamlog.Row, error) {
	return foamlog.NewTail(filepath.Join(r.folder, filepath.FromSlash(name))).Next()
}

// judgeSolver uses the evidence of a log with an end. Without one, the monitors can
// still show that the values were not bounded, and this is then the nearer reason.
func (r *caseRun) judgeSolver(end programEnd, ev SolveEvidence, evidenceErr error) StageReport {
	report := r.judge(end)
	if report.Outcome != Complete {
		return addDivergence(report, end, ev)
	}
	if evidenceErr != nil {
		return failure(withFault("the monitors of the solver cannot be read", evidenceErr))
	}
	report.Outcome, report.Reason = JudgeSolve(ev, r.study.Stop)
	return r.checkRegime(report, ev)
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

// checkRegime uses the measured flow, because before the run nobody knows the flow of
// a total pressure inlet. Only a flow that is Complete is evidence for the regime.
// The flow of a run that did not converge can be wrong, so it gives a warning, and the
// outcome keeps its true reason.
func (r *caseRun) checkRegime(report StageReport, ev SolveEvidence) StageReport {
	if report.Outcome != Complete && report.Outcome != NotConverged {
		return report
	}
	findings := r.regimeFindings(ev)
	if len(findings) == 0 {
		return report
	}
	first := findings[0]
	reason := fmt.Sprintf("%s: opening %s: %s", first.Code, r.patchOf(first.Target), first.Message)
	if report.Outcome == NotConverged {
		r.report.Warnings = append(r.report.Warnings, reason+", with a flow that did not converge")
		return report
	}
	return StageReport{Outcome: Failed, SourceID: first.Target, Reason: reason}
}

// regimeFindings compares the flow of each opening with the limit for laminar flow.
// The flow counts without the permitted error, so that a study at the limit that
// passed the check before the run also passes this one.
func (r *caseRun) regimeFindings(ev SolveEvidence) []study.Finding {
	measured := study.Study{Fluid: r.study.Fluid}
	for _, o := range r.study.Openings {
		flow := lastValue(ev.Flows[string(o.Patch)]) * (1 - massLimit)
		measured.Conditions = append(measured.Conditions, study.Condition{
			ID: conditionOn(r.study, o.Patch).ID, Kind: study.ConditionFlowRateInlet, Patch: o.Patch,
			Value: study.Quantity{Value: flow, Unit: "m3/s"},
		})
	}
	return study.CheckRegime(measured, r.made.Openings.DiameterM, r.made.Openings.AreaM2)
}

// patchOf changes the target of a finding, which can be a condition or a patch.
func (r *caseRun) patchOf(target string) string {
	for _, c := range r.study.Conditions {
		if c.ID == target {
			return string(c.Patch)
		}
	}
	return target
}
