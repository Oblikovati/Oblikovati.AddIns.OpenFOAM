// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

func valueOf(t *testing.T, report pipeline.Report, name string) pipeline.ReportedValue {
	t.Helper()
	i := slices.IndexFunc(report.Values, func(v pipeline.ReportedValue) bool { return v.Name == name })
	if i < 0 {
		t.Fatalf("got the values %+v, want one with the name %s", report.Values, name)
	}
	return report.Values[i]
}

func TestReportedValues(t *testing.T) {
	report := newScriptedPipe(t, 4).run(t, context.Background(), 4)
	if len(report.Values) != 7 {
		t.Fatalf("got the values %+v, want 2 for each opening, the pressure drop, the mass balance, and the reference pressure", report.Values)
	}
	for name, want := range map[string]pipeline.ReportedValue{
		"meanPressure.L0001": {Unit: "Pa", Value: flowtest.PipeInletPressure * 998.2},
		"meanPressure.L0002": {Unit: "Pa", Value: 0},
		"volumeFlow.L0001":   {Unit: "m3/s", Value: -flowtest.PipeFlow},
		"volumeFlow.L0002":   {Unit: "m3/s", Value: flowtest.PipeFlow},
		"pressureDrop":       {Unit: "Pa", Value: flowtest.PipeInletPressure * 998.2},
		"massBalance":        {Unit: "%", Value: 0},
		"referencePressure":  {Unit: "Pa", Value: 0},
	} {
		got := valueOf(t, report, name)
		if got.Unit != want.Unit || math.Abs(got.Value-want.Value) > 1e-9*math.Abs(want.Value) || got.Definition == "" || got.Outcome != pipeline.Complete {
			t.Errorf("got %+v, want %g %s with a definition and the outcome Complete", got, want.Value, want.Unit)
		}
	}
}

// The files of the solver have pressures relative to the outlet, and the report has
// the pressures of the study.
func TestReportedPressuresHaveTheReference(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	pipe.study.Conditions[1].Value = study.Quantity{Value: 2, Unit: "bar"}
	report := pipe.run(t, context.Background(), 4)
	if report.Outcome != pipeline.Complete {
		t.Fatalf("got %+v, want Complete", report.Stages)
	}
	const drop = flowtest.PipeInletPressure * 998.2
	for name, want := range map[string]float64{
		"meanPressure.L0001": 2e5 + drop, "meanPressure.L0002": 2e5, "referencePressure": 2e5,
		"pressureDrop": drop, "volumeFlow.L0002": flowtest.PipeFlow,
	} {
		if got := valueOf(t, report, name); math.Abs(got.Value-want) > 1e-12*math.Abs(want) {
			t.Errorf("got %+v, want %v", got, want)
		}
	}
	if got := valueOf(t, report, "referencePressure"); !strings.Contains(got.Definition, "result files") {
		t.Errorf("got the definition %q, want one that tells to add it to the result files", got.Definition)
	}
}

func TestTwoOutletsHaveNoPressureDrop(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	pipe.study.Conditions[0].Kind, pipe.study.Conditions[0].Value.Unit = study.ConditionPressureOutlet, "Pa"
	report := pipe.run(t, context.Background(), 4)
	if len(report.Values) != 6 {
		t.Fatalf("got the values %+v, want 6 without a pressure drop", report.Values)
	}
}

func changeSolverFiles(pipe *scriptedPipe, files map[string]string) {
	pipe.change("simpleFoam", func(s *flowtest.Script) {
		for name, content := range files {
			s.Files[name] = content
		}
	})
}

func TestDivergenceWithExitCodeZeroIsReported(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	changeSolverFiles(pipe, flowtest.OpeningFiles("L0001", 1.8736688e+21, -flowtest.PipeFlow))
	report := pipe.run(t, context.Background(), 4)
	expectStage(t, report, pipeline.StageSolve, pipeline.Diverged, "1.8736688e+21")
	if got := valueOf(t, report, "meanPressure.L0001"); got.Outcome != pipeline.Diverged {
		t.Fatalf("got %+v, want the outcome Diverged on the value", got)
	}
	if got := pipe.runner.Commands(); slices.Contains(got, "reconstructPar -latestTime") {
		t.Fatalf("got the commands %q, want no reconstruction of a diverged field", got)
	}
}

// A solver that divides by 0 ends with an error and without a fatal block.
func TestCrashWithHugeValuesIsDiverged(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	changeSolverFiles(pipe, flowtest.OpeningFiles("L0001", math.Inf(1), math.NaN()))
	pipe.change("simpleFoam", func(s *flowtest.Script) { s.Exit.Code, s.Log = 136, "Time = 12\n\nFloating point exception\n" })
	report := pipe.run(t, context.Background(), 4)
	last := expectStage(t, report, pipeline.StageSolve, pipeline.Diverged, "L0001")
	if !strings.Contains(last.Detail, "Floating point exception") {
		t.Fatalf("got the detail %q, want the end of the log", last.Detail)
	}
	if _, err := json.Marshal(report); err != nil {
		t.Fatalf("the report cannot be written as JSON: %v", err)
	}
}

func TestCrashWithUsualValuesIsFailed(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	pipe.change("simpleFoam", func(s *flowtest.Script) { s.Exit.Code, s.Log = 1, "mpirun: lost a rank\n" })
	expectStage(t, pipe.run(t, context.Background(), 4), pipeline.StageSolve, pipeline.Failed, "lost a rank")
}

func TestCutSolverLogIsFailed(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	pipe.change("simpleFoam", func(s *flowtest.Script) { s.Log = "Time = 1\n\nSIMPLE solution converged in 87 iterations\n" })
	expectStage(t, pipe.run(t, context.Background(), 4), pipeline.StageSolve, pipeline.Failed, "before its end")
}

func TestNoConvergenceKeepsTheFields(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	pipe.change("simpleFoam", func(s *flowtest.Script) { s.Log = flowtest.SolverLog(false) })
	expectStage(t, pipe.run(t, context.Background(), 4), pipeline.StageSolve, pipeline.NotConverged, "87 of 2000")
	if _, err := os.Stat(filepath.Join(pipe.root, "S1", "87", "U")); err != nil {
		t.Fatal(err)
	}
}

func TestMissingMonitorFailsTheSolve(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	pipe.change("simpleFoam", func(s *flowtest.Script) { delete(s.Files, casegen.FlowFile("L0002")) })
	expectStage(t, pipe.run(t, context.Background(), 4), pipeline.StageSolve, pipeline.Failed, "L0002")
}

func TestUnreadableMonitorFailsTheSolve(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	changeSolverFiles(pipe, map[string]string{casegen.PressureFile("L0001"): "abc 1\n"})
	expectStage(t, pipe.run(t, context.Background(), 4), pipeline.StageSolve, pipeline.Failed, "abc")
}

func TestMissingFieldsFailTheSolve(t *testing.T) {
	for program, reason := range map[string]string{"simpleFoam": "no result", "reconstructPar": "no result"} {
		t.Run(program, func(t *testing.T) {
			pipe := newScriptedPipe(t, 4)
			pipe.change(program, func(s *flowtest.Script) {
				for _, name := range []string{"processor0/87/U", "processor0/87/p", "87/U", "87/p"} {
					delete(s.Files, name)
				}
			})
			expectStage(t, pipe.run(t, context.Background(), 4), pipeline.StageSolve, pipeline.Failed, reason)
		})
	}
	pipe := newScriptedPipe(t, 1)
	changeSolverFiles(pipe, map[string]string{"87/p": ""})
	expectStage(t, pipe.run(t, context.Background(), 1), pipeline.StageSolve, pipeline.Failed, "87/p")
}

func TestFailedReconstructionFailsTheSolve(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	pipe.change("reconstructPar", func(s *flowtest.Script) { s.Exit.Code, s.Log = 1, "disk full\n" })
	report := pipe.run(t, context.Background(), 4)
	expectStage(t, report, pipeline.StageSolve, pipeline.Failed, "disk full")
	if got := valueOf(t, report, "pressureDrop"); got.Outcome != pipeline.Failed {
		t.Fatalf("got %+v, want the outcome of the stage", got)
	}
}

// stopDuringTheSolver cancels the run after the solver has started.
func stopDuringTheSolver(pipe *scriptedPipe) context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	pipe.change("simpleFoam", func(s *flowtest.Script) {
		s.UntilCancel, s.Log = true, "USER REQUESTED ABORT (timeIndex=20): stop and write data\n\nEnd\n"
		s.AtStart = func(string) { cancel() }
	})
	return ctx
}

func TestStopKeepsTheFields(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	report := pipe.run(t, stopDuringTheSolver(pipe), 4)
	expectStage(t, report, pipeline.StageSolve, pipeline.Stopped, "trigger")
	if _, err := os.Stat(filepath.Join(pipe.root, "S1", "87", "U")); err != nil {
		t.Errorf("the fields of the stopped run are not there: %v", err)
	}
	if _, err := os.Stat(filepath.Join(pipe.root, "S1", casegen.StopFile)); err != nil {
		t.Errorf("the solver got no stop file: %v", err)
	}
	if got := valueOf(t, report, "volumeFlow.L0002"); got.Outcome != pipeline.Stopped {
		t.Errorf("got %+v, want the outcome Stopped on the value", got)
	}
}

func TestStopWithoutResultsStaysStopped(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	ctx := stopDuringTheSolver(pipe)
	pipe.change("simpleFoam", func(s *flowtest.Script) { s.Files = nil })
	report := pipe.run(t, ctx, 4)
	expectStage(t, report, pipeline.StageSolve, pipeline.Stopped, "no result")
	if len(report.Values) != 0 {
		t.Errorf("got the values %+v, want none", report.Values)
	}
}

func TestStopOfADivergedRunSaysSo(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	changeSolverFiles(pipe, flowtest.OpeningFiles("L0001", 1e21, -1))
	expectStage(t, pipe.run(t, stopDuringTheSolver(pipe), 4), pipeline.StageSolve, pipeline.Stopped, "1e+21")
}

// A total pressure inlet has no flow before the run, so only the result shows that
// the flow is not laminar.
func TestTurbulentFlowAfterTheSolveIsFailed(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	pipe.study.Conditions[0].Kind = study.ConditionTotalPressureInlet
	pipe.study.Conditions[0].Value = study.Quantity{Value: 20, Unit: "Pa"}
	flow := 2100.0 / 20 * flowtest.PipeFlow // Reynolds number 2100
	changeSolverFiles(pipe, flowtest.OpeningFiles("L0001", 0.01, -flow))
	changeSolverFiles(pipe, flowtest.OpeningFiles("L0002", 0, flow))
	last := expectStage(t, pipe.run(t, context.Background(), 4), pipeline.StageSolve, pipeline.Failed, "regime.turbulent")
	if !isCondition(last.Source, "inlet") || !strings.Contains(last.Reason, "L0001") {
		t.Fatalf("got %+v, want the source inlet and the patch L0001", last)
	}
}

// The mesher and the solver change the flow by less than 0.5 %. A study at the limit
// that passed the check before the run must not fail after it.
func TestFlowAtTheLaminarLimitStaysComplete(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	flow := 2004.0 / 20 * flowtest.PipeFlow
	changeSolverFiles(pipe, flowtest.OpeningFiles("L0001", 0.01, -flow))
	changeSolverFiles(pipe, flowtest.OpeningFiles("L0002", 0, flow))
	if report := pipe.run(t, context.Background(), 4); report.Outcome != pipeline.Complete {
		t.Fatalf("got %+v, want Complete", report)
	}
}

func TestProgressCountsTheIterations(t *testing.T) {
	type call struct {
		stage              string
		iteration, maximum int
	}
	var calls []call
	pipe := newScriptedPipe(t, 4)
	pipe.engine.Progress = func(stage string, iteration, maximum int) { calls = append(calls, call{stage, iteration, maximum}) }
	pipe.run(t, context.Background(), 4)
	want := []call{{pipeline.StageMesh, 0, 0}, {pipeline.StageDecompose, 0, 0}, {pipeline.StageSolve, 0, 2000}, {pipeline.StageSolve, 87, 2000}}
	if !slices.Equal(calls, want) {
		t.Fatalf("got %v, want %v", calls, want)
	}
}

// The progress of the solver comes from a goroutine. Its panic must stop the solver and reach
// the goroutine of the run, because a panic elsewhere ends the desktop.
func TestPanicInTheProgressStopsTheSolver(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	pipe.engine.Progress = func(_ string, iteration, _ int) {
		if iteration > 0 {
			panic("progress")
		}
	}
	monitor := flowtest.MonitorFile(5, 1)
	pipe.change("simpleFoam", func(s *flowtest.Script) {
		s.UntilCancel = true
		s.AtStart = func(folder string) {
			file := filepath.Join(folder, filepath.FromSlash(casegen.ResidualFile))
			if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o700), os.WriteFile(file, []byte(monitor), 0o600)); err != nil {
				t.Error(err)
			}
		}
	})
	defer func() {
		if recover() == nil {
			t.Error("got no panic in the goroutine of the run")
		}
		if events := pipe.runner.Events(); !strings.HasPrefix(events[len(events)-1], "end ") {
			t.Errorf("got the events %q, want the end of the solver", events)
		}
	}()
	pipe.run(t, context.Background(), 4)
}

// ladderRunner records the stop ladder of each program.
type ladderRunner struct {
	foamrun.Runner
	ladders map[string]foamrun.StopLadder
}

func (r ladderRunner) Run(ctx context.Context, spec foamrun.ProcessSpec, logPath string, ladder foamrun.StopLadder) (foamrun.Exit, error) {
	r.ladders[filepath.Base(logPath)] = ladder
	return r.Runner.Run(ctx, spec, logPath, ladder)
}

// "docker stop -t 10" needs up to 10 s, and only the solver knows the stop file.
func TestStopLadderOfEachProgram(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	recorder := ladderRunner{pipe.runner, map[string]foamrun.StopLadder{}}
	pipe.engine.Runner = recorder
	pipe.run(t, context.Background(), 4)
	if len(recorder.ladders) != 6 {
		t.Fatalf("got the logs %v, want 6", recorder.ladders)
	}
	for log, ladder := range recorder.ladders {
		if ladder.KillAfter.Seconds() != 15 || (ladder.Trigger != nil) != (log == "log.simpleFoam") || (ladder.Grace.Seconds() == 30) != (log == "log.simpleFoam") {
			t.Errorf("%s: got %+v, want 15 s before the kill, and a trigger with 30 s only for the solver", log, ladder)
		}
	}
}

// A case that was made without the sizes cannot be judged, and must not pass.
func TestSolveWithoutOpeningSizesIsFailed(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	made := mustGenerate(t)
	made.Openings = casegen.OpeningSizes{}
	report, err := pipe.engine.Execute(context.Background(), made, pipe.study, 1.35e-4, 1)
	if err != nil {
		t.Fatal(err)
	}
	last := expectStage(t, report, pipeline.StageSolve, pipeline.Failed, "regime.noGeometry: opening L0001")
	if !isCondition(last.Source, "inlet") {
		t.Errorf("got the source %v, want the condition inlet", last.Source)
	}
}

// The ID of a condition can have the form of a patch ID. The message and the source
// must then still name the patch and the condition of the finding.
func TestARegimeFaultDoesNotTakeAConditionIDForAPatch(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	made := mustGenerate(t)
	made.Openings = casegen.OpeningSizes{}
	pipe.study.Conditions[0].ID = "L0002"
	report, err := pipe.engine.Execute(context.Background(), made, pipe.study, 1.35e-4, 1)
	if err != nil {
		t.Fatal(err)
	}
	last := expectStage(t, report, pipeline.StageSolve, pipeline.Failed, "regime.noGeometry: opening L0001")
	if !isCondition(last.Source, "L0002") {
		t.Errorf("got the source %v, want the condition L0002", last.Source)
	}
}

// The flow of a run that did not converge is no evidence for the regime, and the
// true reason must stay.
func TestAnUnconvergedTurbulentFlowKeepsItsReason(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	flow := 5000.0 / 20 * flowtest.PipeFlow
	changeSolverFiles(pipe, flowtest.OpeningFiles("L0001", 0.01, -flow))
	changeSolverFiles(pipe, flowtest.OpeningFiles("L0002", 0, flow))
	pipe.change("simpleFoam", func(s *flowtest.Script) { s.Log = flowtest.SolverLog(false) })
	report := pipe.run(t, context.Background(), 4)
	last := expectStage(t, report, pipeline.StageSolve, pipeline.NotConverged, "87 of 2000")
	if strings.Contains(last.Reason, "regime") {
		t.Errorf("got the reason %q, want only the reasons of the solver", last.Reason)
	}
	if len(report.Warnings) != 1 || !strings.Contains(report.Warnings[0], "regime.turbulent") {
		t.Errorf("got the warnings %q, want one with regime.turbulent", report.Warnings)
	}
}

func TestAnUnboundedFlowIsDiverged(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	changeSolverFiles(pipe, flowtest.OpeningFiles("L0002", 0, 1))
	expectStage(t, pipe.run(t, context.Background(), 4), pipeline.StageSolve, pipeline.Diverged, "flow through L0002")
}

func TestMassBalanceIsAPercentageOfTheInflow(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	changeSolverFiles(pipe, flowtest.OpeningFiles("L0002", 0, 0.98*flowtest.PipeFlow))
	report := pipe.run(t, context.Background(), 4)
	expectStage(t, report, pipeline.StageSolve, pipeline.NotConverged, "mass balance")
	if got := valueOf(t, report, "massBalance"); math.Abs(got.Value-2) > 1e-6 || got.Outcome != pipeline.NotConverged {
		t.Fatalf("got %+v, want 2 %% with the outcome NotConverged", got)
	}
	changeSolverFiles(pipe, flowtest.OpeningFiles("L0001", 0, 0))
	changeSolverFiles(pipe, flowtest.OpeningFiles("L0002", 0, 0))
	for _, v := range pipe.run(t, context.Background(), 4).Values {
		if v.Name == "massBalance" {
			t.Fatalf("got %+v, want no mass balance without an inflow", v)
		}
	}
}
