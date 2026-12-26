// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

// scriptedPipe is an engine for the usual pipe that starts no program.
type scriptedPipe struct {
	engine pipeline.Engine
	runner *flowtest.ScriptedRunner
	root   string
	snap   domain.Snapshot
	study  study.Study
}

func newScriptedPipe(t *testing.T, ranks int) *scriptedPipe {
	t.Helper()
	root := t.TempDir()
	store, err := pipeline.OpenStore(root)
	if err != nil {
		t.Fatal(err)
	}
	runner := flowtest.PipeRunner(ranks)
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
	runtime := foamrun.NewNative("/opt/openfoam2612", foamrun.Version{API: 2612})
	return &scriptedPipe{
		engine: pipeline.Engine{Runtime: runtime, Window: foamrun.TestedWindow, Runner: runner, Store: store},
		runner: runner, root: root, snap: snap, study: flowtest.PipeStudy(snap),
	}
}

// change replaces the script of one program.
func (p *scriptedPipe) change(program string, edit func(*flowtest.Script)) {
	script := p.runner.Scripts[program]
	edit(&script)
	p.runner.Scripts[program] = script
}

func (p *scriptedPipe) run(t *testing.T, ctx context.Context, ranks int) pipeline.Report {
	t.Helper()
	report, err := p.engine.Run(ctx, p.study, p.snap, ranks)
	if err != nil {
		t.Fatal(err)
	}
	return report
}

// lastStage is the stage that gives the outcome of the report.
func lastStage(t *testing.T, report pipeline.Report) pipeline.StageReport {
	t.Helper()
	if len(report.Stages) == 0 {
		t.Fatalf("got no stages in %+v", report)
	}
	last := report.Stages[len(report.Stages)-1]
	if last.Outcome != report.Outcome {
		t.Fatalf("got the outcome %s and %s for the last stage, want equal ones", report.Outcome, last.Outcome)
	}
	return last
}

func expectStage(t *testing.T, report pipeline.Report, stage string, outcome pipeline.Outcome, reason string) pipeline.StageReport {
	t.Helper()
	last := lastStage(t, report)
	if last.Stage != stage || last.Outcome != outcome || !strings.Contains(last.Text(), reason) {
		t.Fatalf("got the stage %s: %s (%s), want %s: %s with %q in the reason", last.Stage, last.Outcome, last.Text(), stage, outcome, reason)
	}
	return last
}

func TestRunCallsProgramsInOrder(t *testing.T) {
	cases := map[int][]string{
		4: {"blockMesh", "snappyHexMesh -overwrite", "checkMesh -writeSets vtp", "decomposePar -force", "mpirun -np 4 simpleFoam -parallel", "reconstructPar -latestTime"},
		1: {"blockMesh", "snappyHexMesh -overwrite", "checkMesh -writeSets vtp", "simpleFoam"},
	}
	for ranks, want := range cases {
		pipe := newScriptedPipe(t, ranks)
		report := pipe.run(t, context.Background(), ranks)
		if report.Outcome != pipeline.Complete {
			t.Errorf("%d ranks: got %+v, want Complete", ranks, report)
		}
		if got := pipe.runner.Commands(); !slices.Equal(got, want) {
			t.Errorf("%d ranks: got the commands %q, want %q", ranks, got, want)
		}
	}
}

func TestReportNamesItsSources(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	report := pipe.run(t, context.Background(), 4)
	if report.StudyDigest != pipe.study.Digest() || report.Fingerprint != pipe.snap.Fingerprint() {
		t.Errorf("got the digests %q and %q, want those of the study and the snapshot", report.StudyDigest, report.Fingerprint)
	}
	if report.Version.API != 2612 || !strings.Contains(report.RuntimeLabel, "/opt/openfoam2612") {
		t.Errorf("got the runtime %q %v, want the runtime of the engine", report.RuntimeLabel, report.Version)
	}
	if !report.Mesh.OK || report.Mesh.Cells != 23124 || len(report.Mesh.Layers) != 2 {
		t.Errorf("got the mesh %+v, want 23124 cells and the layer table", report.Mesh)
	}
	if len(report.Warnings) != 0 {
		t.Errorf("got the warnings %q, want none", report.Warnings)
	}
}

// The part goes on in front of an opening. The values of the run are correct for the space
// between the openings, so the outcome stays, and the user must know it.
func TestReportHasTheNoticesOfTheCase(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	made, err := casegen.Generate(flowtest.PipeInput())
	if err != nil {
		t.Fatal(err)
	}
	made.Notices = []study.Finding{{Code: "opening.frontInPart", Target: "L0002", Message: "the space in front of L0002 is in the part"}}
	report, err := pipe.engine.Execute(context.Background(), made, pipe.study, 1.3e-4, 1)
	if err != nil || report.Outcome != pipeline.Complete {
		t.Fatalf("got the outcome %s (%+v) and the error %v, want Complete", report.Outcome, report.Stages, err)
	}
	if want := []string{"opening.frontInPart: the space in front of L0002 is in the part"}; !slices.Equal(report.Warnings, want) {
		t.Errorf("got the warnings %q, want %q", report.Warnings, want)
	}
}

func TestFatalPointsToTheCondition(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	pipe.change("decomposePar", func(s *flowtest.Script) {
		s.Exit.Code = 1
		s.Log = "--> FOAM FATAL IO ERROR: (openfoam-2612)\nUnknown patchField type flowRate\n\nfile: 0/U/boundaryField/L0001 at line 40.\n\n    From somewhere\n\nFOAM exiting\n"
	})
	last := expectStage(t, pipe.run(t, context.Background(), 4), pipeline.StageDecompose, pipeline.Failed, "Unknown patchField type flowRate")
	if !isCondition(last.Source, "inlet") || last.Fatal == nil {
		t.Fatalf("got %+v, want the source inlet and the fatal block", last)
	}
	if got := pipe.runner.Commands(); slices.ContainsFunc(got, func(c string) bool { return strings.Contains(c, "simpleFoam") }) {
		t.Fatalf("got the commands %q, want no solver", got)
	}
}

func TestVersionOutsideTheWindowStartsNothing(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	pipe.engine.Runtime = foamrun.NewNative("/opt/openfoam2512", foamrun.Version{API: 2512})
	report, err := pipe.engine.Run(context.Background(), pipe.study, pipe.snap, 4)
	if err == nil || !strings.Contains(err.Error(), "2512") || report.Outcome != pipeline.Failed {
		t.Fatalf("got %+v and the error %v, want Failed and the version", report, err)
	}
	expectNothingStarted(t, pipe)
}

func expectNothingStarted(t *testing.T, pipe *scriptedPipe) {
	t.Helper()
	if got := pipe.runner.Commands(); len(got) != 0 {
		t.Errorf("got the commands %q, want none", got)
	}
	if entries, err := os.ReadDir(pipe.root); err != nil || len(entries) != 0 {
		t.Errorf("the store has %v and the error %v, want no case", entries, err)
	}
}

func TestAStudyThatIsNotReadyStartsNothing(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	pipe.study.Conditions = pipe.study.Conditions[:1]
	if _, err := pipe.engine.Run(context.Background(), pipe.study, pipe.snap, 4); err == nil {
		t.Error("got no error for a study without an outlet")
	}
	pipe.study = flowtest.PipeStudy(pipe.snap)
	pipe.study.ID = "../S1"
	if _, err := pipe.engine.Run(context.Background(), pipe.study, pipe.snap, 4); err == nil {
		t.Error("got no error for the study ID ../S1")
	}
	expectNothingStarted(t, pipe)
}

func TestExecuteRefusesAWrongScaleOrNumberOfRanks(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	made := mustGenerate(t)
	for _, scale := range []float64{0, -1} {
		if _, err := pipe.engine.Execute(context.Background(), made, pipe.study, scale, 1); err == nil {
			t.Errorf("got no error for the scale %g", scale)
		}
	}
	if _, err := pipe.engine.Execute(context.Background(), made, pipe.study, 1, 0); err == nil {
		t.Error("got no error for 0 ranks")
	}
	expectNothingStarted(t, pipe)
}

func mustGenerate(t *testing.T) casegen.Case {
	t.Helper()
	made, err := casegen.Generate(flowtest.PipeInput())
	if err != nil {
		t.Fatal(err)
	}
	return made
}

func TestOldStopFileIsRemovedBeforeTheStart(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	stopFile := func(caseFolder string) string { return filepath.Join(caseFolder, casegen.StopFile) }
	pipe.change("decomposePar", func(s *flowtest.Script) { s.Files = map[string]string{casegen.StopFile: ""} })
	pipe.change("simpleFoam", func(s *flowtest.Script) {
		s.AtStart = func(caseFolder string) {
			if _, err := os.Stat(stopFile(caseFolder)); err == nil {
				t.Error("the solver starts with an old stop file")
			}
		}
	})
	if report := pipe.run(t, context.Background(), 4); report.Outcome != pipeline.Complete {
		t.Fatalf("got %+v, want Complete", report)
	}
}

// The cancel comes during snappyHexMesh, and the second start comes before the
// first process has ended. synctest.Wait returns when both runs can only wait, so the
// second one is then proven to wait for the first one.
func TestSecondStartWaitsForTheFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		first, second := newScriptedPipe(t, 1), newScriptedPipe(t, 1)
		second.engine.Store = first.engine.Store
		ctx, cancel := context.WithCancel(context.Background())
		mayEnd := make(chan struct{})
		first.change("snappyHexMesh", func(s *flowtest.Script) {
			s.UntilCancel, s.Files = true, nil
			s.AtStart = func(caseFolder string) { leaveMark(t, caseFolder); cancel() }
			s.BeforeEnd = func(string) { <-mayEnd }
		})
		second.change("blockMesh", func(s *flowtest.Script) { s.AtStart = func(caseFolder string) { expectNoMark(t, caseFolder) } })
		var firstReport, secondReport pipeline.Report
		go func() { firstReport = first.run(t, ctx, 1) }()
		synctest.Wait()
		go func() { secondReport = second.run(t, context.Background(), 1) }()
		synctest.Wait()
		if got := second.runner.Commands(); len(got) != 0 {
			t.Errorf("the second run started %q before the end of the first process, want nothing", got)
		}
		close(mayEnd)
		synctest.Wait()
		if firstReport.Outcome != pipeline.Stopped || secondReport.Outcome != pipeline.Complete {
			t.Fatalf("got %s and then %s, want Stopped and then Complete", firstReport.Outcome, secondReport.Outcome)
		}
	})
}

func leaveMark(t *testing.T, caseFolder string) {
	if err := os.WriteFile(filepath.Join(caseFolder, "first"), nil, 0o600); err != nil {
		t.Error(err)
	}
}

func expectNoMark(t *testing.T, caseFolder string) {
	if _, err := os.Stat(filepath.Join(caseFolder, "first")); err == nil {
		t.Error("the second case has a file of the first run")
	}
}

// Each of the two runs must start before the other one ends.
func TestTwoStudiesRunAtTheSameTime(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	var both sync.WaitGroup
	both.Add(2)
	pipe.change("blockMesh", func(s *flowtest.Script) {
		s.AtStart = func(string) { both.Done(); both.Wait() }
	})
	var runs sync.WaitGroup
	for _, id := range []string{"S1", "S2"} {
		s := pipe.study
		s.ID = id
		runs.Go(func() {
			if report, err := pipe.engine.Run(context.Background(), s, pipe.snap, 1); err != nil || report.Outcome != pipeline.Complete {
				t.Errorf("%s: got %+v and the error %v, want Complete", id, report, err)
			}
		})
	}
	runs.Wait()
}

func TestCancelBeforeTheStartKeepsTheOldCase(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	pipe.run(t, context.Background(), 1)
	started := len(pipe.runner.Commands())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if report := pipe.run(t, ctx, 1); report.Outcome != pipeline.Stopped || len(pipe.runner.Commands()) != started {
		t.Fatalf("got %+v, want Stopped without a program", report)
	}
	if _, err := os.Stat(filepath.Join(pipe.root, "S1", "87", "U")); err != nil {
		t.Fatalf("the result of the first run is gone: %v", err)
	}
}

func TestLastReportIsThatOfTheRun(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	if _, found, err := pipeline.LastReport(pipe.root, "S1"); found || err != nil {
		t.Errorf("got a report: %v, and the error %v before the first run, want none", found, err)
	}
	want := pipe.run(t, context.Background(), 1)
	got, found, err := pipeline.LastReport(pipe.root, "S1")
	if err != nil || !found || got.StudyDigest != want.StudyDigest || got.Fingerprint != want.Fingerprint || got.Outcome != pipeline.Complete {
		t.Errorf("got %+v, %v, %v; want the report of the run", got, found, err)
	}
	if err := os.WriteFile(filepath.Join(pipe.root, "S1", "flowReport.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, found, err := pipeline.LastReport(pipe.root, "S1"); found || err == nil {
		t.Errorf("got a report: %v, and the error %v, want an error for a damaged report", found, err)
	}
	if _, _, err := pipeline.LastReport(pipe.root, ".."); err == nil {
		t.Error("got no error for an ID that is no folder name")
	}
}

func TestARunnerFaultFailsTheStage(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	pipe.change("blockMesh", func(s *flowtest.Script) { s.Err, s.Exit.Code = os.ErrPermission, -1 })
	expectStage(t, pipe.run(t, context.Background(), 1), pipeline.StageMesh, pipeline.Failed, "permission")
}

// The program ends by itself, and the cancel comes before the next one.
func TestCancelBetweenTwoProgramsStartsNoOther(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	ctx, cancel := context.WithCancel(context.Background())
	pipe.change("blockMesh", func(s *flowtest.Script) { s.BeforeEnd = func(string) { cancel() } })
	expectStage(t, pipe.run(t, ctx, 1), pipeline.StageMesh, pipeline.Stopped, "before the start")
	if got := pipe.runner.Commands(); !slices.Equal(got, []string{"blockMesh"}) {
		t.Fatalf("got the commands %q, want only blockMesh", got)
	}
}

// stillRuns is the answer of a runner that could not end its program.
func stillRuns() error { return fmt.Errorf("container flow-S1: %w", foamrun.ErrStillRuns) }

func lockText(t *testing.T, pipe *scriptedPipe) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(pipe.root, "S1.lock"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(raw)
}

// A second solver in the same folder is forbidden (ADR-0011), so the lock must name the
// program until the next start has ended it.
func TestAProgramThatCanStillRunKeepsTheLock(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	usual := pipe.runner.Scripts["blockMesh"]
	pipe.change("blockMesh", func(s *flowtest.Script) { s.Err, s.Exit.Code = stillRuns(), -1 })
	last := expectStage(t, pipe.run(t, context.Background(), 1), pipeline.StageMesh, pipeline.Failed, "S1.lock stays")
	if !strings.Contains(last.Reason, "can still run") || !strings.Contains(last.Reason, "the next start") {
		t.Errorf("got the reason %q, want one that tells of the program and of the next start", last.Reason)
	}
	if got := lockText(t, pipe); !strings.Contains(got, strconv.Itoa(flowtest.ScriptedProcess)) {
		t.Fatalf("got the lock %q after the run, want the program that can still run", got)
	}
	pipe.runner.Scripts["blockMesh"] = usual
	if report := pipe.run(t, context.Background(), 1); report.Outcome != pipeline.Complete {
		t.Fatalf("got %+v for the next run, want Complete", report)
	}
	if got := lockText(t, pipe); got != "" {
		t.Errorf("got the lock %q after the next run, want none", got)
	}
}

// After a stop of the solver, the engine usually joins the results of the ranks.
func TestNoProgramStartsBesideOneThatCanStillRun(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	ctx, cancel := context.WithCancel(context.Background())
	pipe.change("simpleFoam", func(s *flowtest.Script) {
		s.Exit, s.Err = foamrun.Exit{Code: -1, StoppedBy: "kill"}, stillRuns()
		s.BeforeEnd = func(string) { cancel() }
	})
	expectStage(t, pipe.run(t, ctx, 4), pipeline.StageSolve, pipeline.Stopped, "S1.lock stays")
	if got := pipe.runner.Commands(); !strings.Contains(got[len(got)-1], "simpleFoam") {
		t.Errorf("got the commands %q, want none after simpleFoam", got)
	}
	if got := lockText(t, pipe); !strings.Contains(got, strconv.Itoa(flowtest.ScriptedProcess)) {
		t.Errorf("got the lock %q after the run, want the program that can still run", got)
	}
}

// faultyRuntime cannot make the command of a program.
type faultyRuntime struct{ foamrun.Runtime }

func (faultyRuntime) Process(foamrun.Request) (foamrun.ProcessSpec, error) {
	return foamrun.ProcessSpec{}, os.ErrInvalid
}

func TestARuntimeFaultFailsTheStage(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	pipe.engine.Runtime = faultyRuntime{pipe.engine.Runtime}
	expectStage(t, pipe.run(t, context.Background(), 1), pipeline.StageMesh, pipeline.Failed, os.ErrInvalid.Error())
}

// requestRuntime records the requests, which have the names for the containers.
type requestRuntime struct {
	foamrun.Runtime
	names *[]string
}

func (r requestRuntime) Process(q foamrun.Request) (foamrun.ProcessSpec, error) {
	*r.names = append(*r.names, q.RunName)
	return r.Runtime.Process(q)
}

func TestRunNameHasTheStudyAndTheProgram(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	var names []string
	pipe.engine.Runtime = requestRuntime{pipe.engine.Runtime, &names}
	pipe.run(t, context.Background(), 1)
	if want := []string{"flow-S1-blockMesh", "flow-S1-snappyHexMesh", "flow-S1-checkMesh", "flow-S1-simpleFoam"}; !slices.Equal(names, want) {
		t.Fatalf("got the run names %q, want %q", names, want)
	}
}

// A runner can report a container that still runs while the user cancels. This text
// must not disappear behind the cancel.
func TestARunnerFaultStaysInTheReportOfACancel(t *testing.T) {
	fault := errors.New("the container can still run")
	for name, exit := range map[string]foamrun.Exit{"no start": {Code: -1}, "end of the engine": {Code: 125}, "stop": {Code: -1, StoppedBy: "kill"}} {
		t.Run(name, func(t *testing.T) {
			pipe := newScriptedPipe(t, 1)
			ctx, cancel := context.WithCancel(context.Background())
			pipe.change("blockMesh", func(s *flowtest.Script) {
				s.Exit, s.Err = exit, fault
				s.BeforeEnd = func(string) { cancel() }
			})
			want := pipeline.Failed
			if exit.StoppedBy != "" {
				want = pipeline.Stopped
			}
			expectStage(t, pipe.run(t, ctx, 1), pipeline.StageMesh, want, fault.Error())
		})
	}
}

func TestLockNamesTheProgramThatRuns(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	pipe.change("checkMesh", func(s *flowtest.Script) {
		s.AtStart = func(caseFolder string) {
			raw, err := os.ReadFile(caseFolder + ".lock")
			if err != nil || !strings.Contains(string(raw), strconv.Itoa(flowtest.ScriptedProcess)) {
				t.Errorf("got the lock %q and the error %v, want the started program", raw, err)
			}
		}
	})
	pipe.run(t, context.Background(), 1)
	if entries, err := os.ReadDir(pipe.root); err != nil || len(entries) != 1 {
		t.Fatalf("the store has %v and the error %v, want only the case", entries, err)
	}
}
