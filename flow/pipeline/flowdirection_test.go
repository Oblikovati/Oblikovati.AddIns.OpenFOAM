// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

// reversedPipe has 0 Pa at the total pressure inlet and 1 Pa at the outlet, so the fluid
// goes from the outlet to the inlet.
func reversedPipe(t *testing.T) *scriptedPipe {
	t.Helper()
	pipe := newScriptedPipe(t, 1)
	pipe.study.Conditions[0].Kind, pipe.study.Conditions[0].Value = study.ConditionTotalPressureInlet, study.Quantity{Unit: "Pa"}
	pipe.study.Conditions[1].Value.Value = 1
	changeSolverFiles(pipe, flowtest.OpeningFiles("L0001", -1e-3, 1.25e-6))
	changeSolverFiles(pipe, flowtest.OpeningFiles("L0002", 0, -1.25e-6))
	return pipe
}

// Such a run was Complete with a flow that was too low, because an outlet lets the fluid
// in without the speed that the pressure gives it (OpenFOAM v2512).
func TestFlowAgainstTheConditionsIsFailed(t *testing.T) {
	report := reversedPipe(t).run(t, context.Background(), 1)
	last := expectStage(t, report, pipeline.StageSolve, pipeline.Failed, "flow.reversed: ")
	for _, want := range []string{
		`opening L0001 (condition "inlet" of kind totalPressureInlet) has a flow of 1.25e-06 m3/s that leaves`, "use a pressure outlet",
		`opening L0002 (condition "outlet" of kind pressureOutlet) has a flow of 1.25e-06 m3/s that enters`, "use a total pressure inlet",
	} {
		if !strings.Contains(last.Reason, want) {
			t.Errorf("got the reason %q, want %q in it", last.Reason, want)
		}
	}
	if !isCondition(last.Source, "inlet") {
		t.Errorf("got the source %v, want the first condition, inlet", last.Source)
	}
	if got := valueOf(t, report, "volumeFlow.L0002"); got.Outcome != pipeline.Failed {
		t.Errorf("got %+v, want the outcome Failed on the value", got)
	}
}

func TestInflowAtAPressureOutletIsFailed(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	pipe.study.Conditions[0].Kind, pipe.study.Conditions[0].Value = study.ConditionPressureOutlet, study.Quantity{Value: 1, Unit: "Pa"}
	last := expectStage(t, pipe.run(t, context.Background(), 1), pipeline.StageSolve, pipeline.Failed, "opening L0001")
	if !isCondition(last.Source, "inlet") || strings.Contains(last.Reason, "L0002") {
		t.Errorf("got %+v, want only the opening L0001 with its condition", last)
	}
}

func TestAnUnconvergedReversedFlowKeepsItsReason(t *testing.T) {
	pipe := reversedPipe(t)
	pipe.change("simpleFoam", func(s *flowtest.Script) { s.Log = flowtest.SolverLog(false) })
	report := pipe.run(t, context.Background(), 1)
	last := expectStage(t, report, pipeline.StageSolve, pipeline.NotConverged, "87 of 2000")
	if strings.Contains(last.Reason, "reversed") {
		t.Errorf("got the reason %q, want only the reasons of the solver", last.Reason)
	}
	if len(report.Warnings) != 1 || !strings.Contains(report.Warnings[0], "flow.reversed") || !strings.Contains(report.Warnings[0], "did not converge") {
		t.Errorf("got the warnings %q, want one with flow.reversed", report.Warnings)
	}
}

// grossFlow gives the outlet a flow in both directions. A part of 1.04 has 0.02 that
// enters and 1.02 that leaves.
func grossFlow(pipe *scriptedPipe, part float64) {
	changeSolverFiles(pipe, map[string]string{casegen.GrossFlowFile("L0002"): flowtest.MonitorFile(flowtest.PipeIterations, part*flowtest.PipeFlow)})
}

func TestLocalReverseFlowIsAWarning(t *testing.T) {
	for part, want := range map[float64]string{1: "", 1.015: "", 1.04: "1.9 %", 1.5: "17 %"} {
		pipe := newScriptedPipe(t, 1)
		grossFlow(pipe, part)
		report := pipe.run(t, context.Background(), 1)
		if report.Outcome != pipeline.Complete || (len(report.Warnings) == 1) != (want != "") {
			t.Errorf("part %g: got %s and the warnings %q, want Complete and a warning with %q", part, report.Outcome, report.Warnings, want)
			continue
		}
		if want != "" && (!strings.Contains(report.Warnings[0], want) || !strings.Contains(report.Warnings[0], "L0002")) {
			t.Errorf("part %g: got the warning %q, want one with L0002 and %q", part, report.Warnings[0], want)
		}
	}
}

func TestMissingGrossFlowFailsTheSolve(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	pipe.change("simpleFoam", func(s *flowtest.Script) { delete(s.Files, casegen.GrossFlowFile("L0002")) })
	expectStage(t, pipe.run(t, context.Background(), 1), pipeline.StageSolve, pipeline.Failed, "gross flow monitor of L0002")
}

// branchPipe has a second outlet L0003: the hole in a plate beside the pipe. It is not at the
// fluid of a real pipe, but the scripts have a patch for it.
func branchPipe(t *testing.T) *scriptedPipe {
	t.Helper()
	pipe := newScriptedPipe(t, 1)
	plate := flowtest.PlateWithHoles(3)
	lid, err := domain.LidForLoop(plate, 1)
	if err != nil {
		t.Fatal(err)
	}
	pipe.snap.Faces = append(pipe.snap.Faces, plate)
	pipe.study.BindFace(plate.Key)
	pipe.study.Conditions = append(pipe.study.Conditions, study.Condition{ID: "branch", Kind: study.ConditionPressureOutlet,
		Patch: pipe.study.AddOpening(plate.Key, 1), Value: study.Quantity{Unit: "Pa"}})
	pipe.meshOf(flowtest.MeshPatch{Name: "F0001", Faces: 9, AreaM2: 3.1403e-3}, flowtest.MeshPatch{Name: "L0001", Faces: 2, AreaM2: pipeLidM2},
		flowtest.MeshPatch{Name: "L0002", Faces: 2, AreaM2: pipeLidM2}, flowtest.MeshPatch{Name: "L0003", Faces: 2, AreaM2: domain.Area(lid)})
	return pipe
}

// flowWarnings leaves out the space in front of an opening: the plate beside the pipe makes the
// box of the part larger than the pipe.
func flowWarnings(report pipeline.Report) []string {
	return slices.DeleteFunc(slices.Clone(report.Warnings), func(w string) bool { return strings.HasPrefix(w, domain.CodeFrontInPart) })
}

// A flow below the permitted error of the mass balance has no known direction.
func TestAFlowOfAboutZeroIsNotReversed(t *testing.T) {
	for branch, want := range map[float64]pipeline.Outcome{0: pipeline.Complete, -0.004: pipeline.Complete, -0.02: pipeline.Failed} {
		pipe := branchPipe(t)
		changeSolverFiles(pipe, flowtest.OpeningFiles("L0001", flowtest.PipeInletPressure, -flowtest.PipeFlow))
		changeSolverFiles(pipe, flowtest.OpeningFiles("L0002", 0, (1-branch)*flowtest.PipeFlow))
		changeSolverFiles(pipe, flowtest.OpeningFiles("L0003", 0, branch*flowtest.PipeFlow))
		report := pipe.run(t, context.Background(), 1)
		if warnings := flowWarnings(report); report.Outcome != want || len(warnings) != 0 {
			t.Errorf("branch with %g of the flow: got %+v and the warnings %q, want %s", branch, lastStage(t, report), warnings, want)
		}
	}
}

// The net flow of an opening can be about 0 because a vortex takes as much in as out.
func TestLocalReverseFlowNeedsNoNetFlow(t *testing.T) {
	for _, c := range []struct {
		net, gross float64 // parts of the flow of the inlet
		want       string
	}{
		{0, 0.4, "50 %"},
		{0.004, 0.4, "50 %"},
		{0.006, 0.4, "49 %"},
		{-0.004, 0.4, "50 %"},
		{0, 0.006, "50 %"},
		{0, 0.004, ""}, // below the permitted error of the mass balance
		{0, 0, ""},
		{0.4, 0.4, ""},
	} {
		pipe := branchPipe(t)
		changeSolverFiles(pipe, flowtest.OpeningFiles("L0002", 0, (1-c.net)*flowtest.PipeFlow))
		changeSolverFiles(pipe, flowtest.OpeningFiles("L0003", 0, c.net*flowtest.PipeFlow))
		changeSolverFiles(pipe, map[string]string{casegen.GrossFlowFile("L0003"): flowtest.MonitorFile(flowtest.PipeIterations, c.gross*flowtest.PipeFlow)})
		report := pipe.run(t, context.Background(), 1)
		found := flowWarnings(report)
		warnings := strings.Join(found, "\n")
		if report.Outcome != pipeline.Complete || len(found) != min(1, len(c.want)) || !strings.Contains(warnings, c.want) {
			t.Errorf("net %g and gross %g: got %s and the warnings %q, want Complete and %q", c.net, c.gross, report.Outcome, warnings, c.want)
		}
	}
}

func TestOutflowRateOutletReportsPressureDropAndDetectsReversal(t *testing.T) {
	for _, kind := range []study.ConditionKind{study.ConditionFlowRateOutlet, study.ConditionMassFlowOutlet} {
		t.Run(string(kind), func(t *testing.T) {
			pipe := newScriptedPipe(t, 1)
			pipe.study.Conditions[0] = study.Condition{ID: "inlet", Kind: study.ConditionTotalPressureInlet, Patch: "L0001", Value: study.Quantity{Unit: "Pa"}}
			unit := "m3/s"
			val := flowtest.PipeFlow
			if kind == study.ConditionMassFlowOutlet {
				unit = "kg/s"
				val = flowtest.PipeFlow * pipe.study.Fluid.DensityKgM3
			}
			pipe.study.Conditions[1] = study.Condition{ID: "outlet", Kind: kind, Patch: "L0002", Value: study.Quantity{Value: val, Unit: unit}}
			report := pipe.run(t, context.Background(), 1)
			if report.Outcome != pipeline.Complete {
				t.Fatalf("got %s (%+v), want Complete", report.Outcome, report.Stages)
			}
			if got := valueOf(t, report, "pressureDrop"); got.Value <= 0 {
				t.Errorf("pressureDrop = %+v, want positive drop", got)
			}

			// Reversed flow (entering through outflow-rate outlet) must fail with flow.reversed.
			changeSolverFiles(pipe, flowtest.OpeningFiles("L0001", 0, flowtest.PipeFlow))
			changeSolverFiles(pipe, flowtest.OpeningFiles("L0002", 0, -flowtest.PipeFlow))
			expectStage(t, pipe.run(t, context.Background(), 1), pipeline.StageSolve, pipeline.Failed, "flow.reversed: ")
		})
	}
}
