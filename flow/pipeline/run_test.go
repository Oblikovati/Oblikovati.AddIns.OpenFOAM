// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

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
	if last.Stage != stage || last.Outcome != outcome || !strings.Contains(last.Reason, reason) {
		t.Fatalf("got the stage %s: %s (%s), want %s: %s with %q in the reason", last.Stage, last.Outcome, last.Reason, stage, outcome, reason)
	}
	return last
}

func TestRunCallsProgramsInOrder(t *testing.T) {
	cases := map[int][]string{
		4: {"blockMesh", "snappyHexMesh -overwrite", "checkMesh", "decomposePar -force", "mpirun -np 4 simpleFoam -parallel", "reconstructPar -latestTime"},
		1: {"blockMesh", "snappyHexMesh -overwrite", "checkMesh", "simpleFoam"},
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

func TestFatalPointsToTheCondition(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	pipe.change("decomposePar", func(s *flowtest.Script) {
		s.Exit.Code = 1
		s.Log = "--> FOAM FATAL IO ERROR: (openfoam-2612)\nUnknown patchField type flowRate\n\nfile: 0/U/boundaryField/L0001 at line 40.\n\n    From somewhere\n\nFOAM exiting\n"
	})
	last := expectStage(t, pipe.run(t, context.Background(), 4), pipeline.StageDecompose, pipeline.Failed, "Unknown patchField type flowRate")
	if last.SourceID != "inlet" || last.Fatal == nil {
		t.Fatalf("got %+v, want the source inlet and the fatal block", last)
	}
	if got := pipe.runner.Commands(); slices.ContainsFunc(got, func(c string) bool { return strings.Contains(c, "simpleFoam") }) {
		t.Fatalf("got the commands %q, want no solver", got)
	}
}

func TestMissingPatchFailsTheMesh(t *testing.T) {
	for _, patches := range [][]string{{"F0001 3720", "L0001 222"}, {"F0001 3720", "L0001 222", "L0002 0"}} {
		pipe := newScriptedPipe(t, 4)
		pipe.change("snappyHexMesh", func(s *flowtest.Script) {
			s.Files = map[string]string{"constant/polyMesh/boundary": flowtest.BoundaryFile(patches...)}
		})
		last := expectStage(t, pipe.run(t, context.Background(), 4), pipeline.StageMesh, pipeline.Failed, "L0002")
		if last.SourceID != "outlet" {
			t.Errorf("got the source %q, want outlet", last.SourceID)
		}
	}
}

func TestDryFaceIsNotAnError(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	report := pipe.run(t, context.Background(), 4)
	if want := []study.PatchID{"F0002", "F0003", "F0004"}; report.Outcome != pipeline.Complete || !slices.Equal(report.DryPatches, want) {
		t.Fatalf("got %s with the dry patches %v, want Complete with %v", report.Outcome, report.DryPatches, want)
	}
	pipe.study.Conditions = append(pipe.study.Conditions, study.Condition{ID: "belt", Kind: study.ConditionSlipWall, Patch: "F0002"})
	last := expectStage(t, pipe.run(t, context.Background(), 4), pipeline.StageMesh, pipeline.Failed, "belt")
	if last.SourceID != "belt" {
		t.Fatalf("got the source %q, want belt", last.SourceID)
	}
}

func TestMeshThatCheckMeshRefusesFails(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	pipe.change("checkMesh", func(s *flowtest.Script) {
		s.Log = "    cells:            10\n ***High aspect ratio cells found\n\nFailed 1 mesh checks.\n\nEnd\n"
	})
	report := pipe.run(t, context.Background(), 1)
	expectStage(t, report, pipeline.StageMesh, pipeline.Failed, "High aspect ratio")
	if report.Mesh.Cells != 10 {
		t.Fatalf("got %d cells, want the report of the refused mesh", report.Mesh.Cells)
	}
}

func TestThinLayersAreAWarning(t *testing.T) {
	cases := map[string]string{
		"a part of the layers":    flowtest.LayerLog(2.3, 100),
		"a part of the thickness": flowtest.LayerLog(3, 79),
		"no layer table":          "End\n",
	}
	for name, log := range cases {
		t.Run(name, func(t *testing.T) {
			pipe := newScriptedPipe(t, 1)
			pipe.change("snappyHexMesh", func(s *flowtest.Script) { s.Log = log })
			report := pipe.run(t, context.Background(), 1)
			if report.Outcome != pipeline.Complete || len(report.Warnings) != 1 || !strings.Contains(report.Warnings[0], "F0001") {
				t.Fatalf("got %s with the warnings %q, want Complete with one warning for F0001", report.Outcome, report.Warnings)
			}
		})
	}
}

func TestNoLayersRequestedGivesNoWarning(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	pipe.study.Mesh.Layers = 0
	pipe.change("snappyHexMesh", func(s *flowtest.Script) { s.Log = "End\n" })
	if report := pipe.run(t, context.Background(), 1); len(report.Warnings) != 0 {
		t.Fatalf("got the warnings %q, want none", report.Warnings)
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

const leakLog = "Dumped leak path to \"/work/postProcessing/constant/leakPath.vtp\"\n\n" +
	"--> FOAM FATAL ERROR: (openfoam-2612)\nLocations in mesh connect to one of the locations outside mesh\n\n    From somewhere\n\nFOAM exiting\n"

const leakPath = `<?xml version='1.0'?><VTKFile type='PolyData'><PolyData><Piece NumberOfPoints='2' NumberOfLines='1'>
<Points><DataArray type='Float32' NumberOfComponents='3' format='ascii'>0 0 0 1 0 0</DataArray></Points>
<Lines><DataArray type='Int32' Name='connectivity' format='ascii'>0 1</DataArray><DataArray type='Int32' Name='offsets' format='ascii'>2</DataArray></Lines>
</Piece></PolyData></VTKFile>`

func TestLeakFailsTheMeshWithThePath(t *testing.T) {
	pipe := newScriptedPipe(t, 4)
	pipe.change("snappyHexMesh", func(s *flowtest.Script) {
		s.Exit.Code, s.Log = 1, leakLog
		s.Files = map[string]string{"postProcessing/constant/leakPath.vtp": leakPath}
	})
	last := expectStage(t, pipe.run(t, context.Background(), 4), pipeline.StageMesh, pipeline.Failed, "leak")
	if last.Reason != "leak: postProcessing/constant/leakPath.vtp" || last.Fatal == nil {
		t.Fatalf("got %+v, want the file of the path and the fatal block", last)
	}
}

func TestLeakWithoutAPathFileSaysSo(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"no file":   nil,
		"no points": {"postProcessing/constant/leakPath.vtp": "<VTKFile type='PolyData'><PolyData></PolyData></VTKFile>"},
	} {
		t.Run(name, func(t *testing.T) {
			pipe := newScriptedPipe(t, 4)
			pipe.change("snappyHexMesh", func(s *flowtest.Script) { s.Exit.Code, s.Log, s.Files = 1, leakLog, files })
			expectStage(t, pipe.run(t, context.Background(), 4), pipeline.StageMesh, pipeline.Failed, "expected points")
		})
	}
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
// first process has ended.
func TestSecondStartWaitsForTheFirst(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	ctx, cancel := context.WithCancel(context.Background())
	meshing, second := make(chan struct{}), make(chan struct{})
	pipe.change("snappyHexMesh", func(s *flowtest.Script) {
		s.UntilCancel = true
		s.AtStart = func(caseFolder string) {
			if err := os.WriteFile(filepath.Join(caseFolder, "first"), nil, 0o600); err != nil {
				t.Error(err)
			}
			close(meshing)
		}
		s.BeforeEnd = func(string) { <-second; time.Sleep(50 * time.Millisecond) }
	})
	var first pipeline.Report
	var runs sync.WaitGroup
	runs.Go(func() { first, _ = pipe.engine.Run(ctx, pipe.study, pipe.snap, 1) })
	<-meshing
	cancel()
	other := pipe.engine
	runner := flowtest.PipeRunner(1)
	other.Runner = runner
	start := runner.Scripts["blockMesh"]
	start.AtStart = func(caseFolder string) {
		if events := pipe.runner.Events(); events[len(events)-1] != "end snappyHexMesh -overwrite" {
			t.Errorf("the second run starts after %q, want the end of the first process", events)
		}
		if _, err := os.Stat(filepath.Join(caseFolder, "first")); err == nil {
			t.Error("the second case has a file of the first run")
		}
	}
	runner.Scripts["blockMesh"] = start
	close(second)
	report, err := other.Run(context.Background(), pipe.study, pipe.snap, 1)
	runs.Wait()
	if err != nil || report.Outcome != pipeline.Complete || first.Outcome != pipeline.Stopped {
		t.Fatalf("got %s and the error %v after %s, want Complete after Stopped", report.Outcome, err, first.Outcome)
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

func TestMeshEvidenceThatCannotBeReadIsFailed(t *testing.T) {
	cases := []struct {
		name, program, reason string
		edit                  func(*flowtest.Script)
	}{
		{"no boundary", "snappyHexMesh", "boundary", func(s *flowtest.Script) { s.Files = nil }},
		{"bad layer row", "snappyHexMesh", "layer", func(s *flowtest.Script) { s.Log = strings.Replace(s.Log, "3720", "many", 1) }},
		{"no verdict", "checkMesh", "verdict", func(s *flowtest.Script) { s.Log = "End\n" }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pipe := newScriptedPipe(t, 1)
			pipe.change(c.program, c.edit)
			expectStage(t, pipe.run(t, context.Background(), 1), pipeline.StageMesh, pipeline.Failed, c.reason)
		})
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
