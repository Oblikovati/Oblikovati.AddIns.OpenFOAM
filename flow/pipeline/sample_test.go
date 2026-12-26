// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline_test

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/pipeline"
)

// pipeSamples asks for the samples that the scripted postProcess writes.
func pipeSamples() casegen.SampleRequest {
	return casegen.SampleRequest{
		Planes:      []casegen.PlaneSample{{Name: flowtest.PipePlane, Origin: domain.Point{0.05, 0, 0}, Normal: domain.Point{1, 0, 0}}},
		Streamlines: []casegen.StreamlineSample{{Name: flowtest.PipeStreamlines, FromPatch: "L0001", Count: 40}},
		Fields:      []string{"p", "U"},
	}
}

// solvedPipe is a pipe whose run is complete.
func solvedPipe(t *testing.T, ranks int) *scriptedPipe {
	t.Helper()
	pipe := newScriptedPipe(t, ranks)
	if report := pipe.run(t, context.Background(), ranks); report.Outcome != pipeline.Complete {
		t.Fatalf("got %+v, want Complete", report)
	}
	return pipe
}

func (p *scriptedPipe) caseFile(name string) string {
	return filepath.Join(p.root, "S1", filepath.FromSlash(name))
}

func (p *scriptedPipe) sample(t *testing.T) pipeline.Samples {
	t.Helper()
	samples, err := p.engine.TakeSamples(context.Background(), p.study, pipeSamples())
	if err != nil {
		t.Fatal(err)
	}
	return samples
}

// expectSampleFault takes the samples and wants a fault of the program or its files.
func (p *scriptedPipe) expectSampleFault(t *testing.T, ctx context.Context, outcome pipeline.Outcome, parts ...string) pipeline.StageReport {
	t.Helper()
	shapes, err := p.engine.Sample(ctx, "S1", pipeSamples())
	var fault pipeline.SampleError
	if !errors.As(err, &fault) || shapes != nil {
		t.Fatalf("got %v and the error %v, want only a SampleError", shapes, err)
	}
	if fault.Report.Outcome != outcome || fault.Report.Stage != pipeline.StageSample {
		t.Errorf("got %+v, want the stage Sample with the outcome %s", fault.Report, outcome)
	}
	for _, part := range parts {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("got the error %q, want one with %q", err, part)
		}
	}
	return fault.Report
}

// expectSampleRefusal wants a refusal before postProcess starts.
func (p *scriptedPipe) expectSampleRefusal(t *testing.T, req casegen.SampleRequest, part string) {
	t.Helper()
	_, err := p.engine.Sample(context.Background(), "S1", req)
	var refusal pipeline.NotReadyError
	if !errors.As(err, &refusal) || !strings.Contains(err.Error(), part) {
		t.Errorf("got the error %v, want a NotReadyError with %q", err, part)
	}
	if p.postProcessLine() != "" {
		t.Errorf("got the commands %q, want no postProcess", p.runner.Commands())
	}
}

// replaceSamples lets postProcess write a text into its files with a name below
// postProcessing.
func (p *scriptedPipe) replaceSamples(t *testing.T, pattern, text string) {
	p.change("postProcess", func(s *flowtest.Script) {
		write := s.BeforeEnd
		s.BeforeEnd = func(caseFolder string) {
			write(caseFolder)
			files, err := filepath.Glob(filepath.Join(caseFolder, "postProcessing", filepath.FromSlash(pattern)))
			if err != nil || len(files) != 1 {
				t.Errorf("got the files %q and the error %v, want one", files, err)
				return
			}
			if err := os.WriteFile(files[0], []byte(text), 0o600); err != nil {
				t.Error(err)
			}
		}
	})
}

// postProcessLine is the last command line with postProcess, or "".
func (p *scriptedPipe) postProcessLine() string {
	last := ""
	for _, line := range p.runner.Commands() {
		if strings.Contains(line, "postProcess") {
			last = line
		}
	}
	return last
}

// The fields of a parallel run are joined at its end, so the samples need one rank.
func TestSampleLoadsTheFields(t *testing.T) {
	pipe := solvedPipe(t, 4)
	before := len(pipe.runner.Commands())
	pipe.sample(t)
	line := pipe.postProcessLine()
	for _, part := range []string{"postProcess -dict system/flowSample_", " -fields (p U)", " -latestTime"} {
		if !strings.Contains(line, part) {
			t.Errorf("got the command %q, want one with %q", line, part)
		}
	}
	if started := pipe.runner.Commands()[before:]; len(started) != 1 || strings.Contains(line, "mpirun") {
		t.Errorf("got the commands %q, want only postProcess on one rank", started)
	}
}

func TestSamplesHaveTheResultsAndTheirSource(t *testing.T) {
	pipe := solvedPipe(t, 1)
	samples := pipe.sample(t)
	if samples.Outcome != pipeline.Complete || len(samples.Warnings) != 0 {
		t.Errorf("got the outcome %s and the warnings %q, want Complete without one", samples.Outcome, samples.Warnings)
	}
	if got := samples.Shapes[flowtest.PipePlane]; len(got.Triangles) != 1 || len(got.Fields) != 2 {
		t.Errorf("got the plane %+v, want one triangle with p and U", got)
	}
	if got := samples.Shapes[flowtest.PipeStreamlines].LineLength(); got != flowtest.PipeLineLength {
		t.Errorf("got streamlines with a length of %g m, want %g", got, flowtest.PipeLineLength)
	}
	for name, shape := range samples.Shapes {
		if _, err := os.Stat(pipe.caseFile(samples.Files[name])); err != nil || len(shape.Points) == 0 {
			t.Errorf("%s: got the file %q (%v) and %d points, want a file in the case", name, samples.Files[name], err, len(shape.Points))
		}
	}
	shapes, err := pipe.engine.Sample(context.Background(), "S1", pipeSamples())
	if err != nil || !reflect.DeepEqual(shapes, samples.Shapes) {
		t.Errorf("got %v and the error %v from Sample, want the shapes of TakeSamples", shapes, err)
	}
}

// The seed set without an axis made a fatal block, no file, and the exit code 0.
func TestSampleWithoutLinesIsAnError(t *testing.T) {
	pipe := solvedPipe(t, 1)
	pipe.runner.Scripts["postProcess"] = flowtest.SampleScript([]string{flowtest.PipePlane}, nil, nil)
	pipe.expectSampleFault(t, context.Background(), pipeline.Failed, `streamlines "jet"`)
}

func TestStreamlinesWithoutALengthAreAnError(t *testing.T) {
	pipe := solvedPipe(t, 1)
	pipe.replaceSamples(t, "sets/*/87/track0.vtp", flowtest.TracksFile(0))
	pipe.expectSampleFault(t, context.Background(), pipeline.Failed, `streamlines "jet"`, "length")
}

// OpenFOAM writes no file for a plane that does not touch the fluid (v2512).
func TestPlaneOutsideTheFluidIsNamed(t *testing.T) {
	pipe := solvedPipe(t, 1)
	pipe.runner.Scripts["postProcess"] = flowtest.SampleScript(nil, []string{flowtest.PipeStreamlines}, nil)
	pipe.expectSampleFault(t, context.Background(), pipeline.Failed, `plane "mid"`, "touches the fluid")
	pipe = solvedPipe(t, 1)
	pipe.replaceSamples(t, "*/87/plane_mid.vtp", flowtest.TracksFile(1)) // a file without triangles
	pipe.expectSampleFault(t, context.Background(), pipeline.Failed, `plane "mid"`, "touches the fluid")
}

// A file that is cut short is no plane outside the fluid.
func TestCutSampleFileIsAnError(t *testing.T) {
	pipe := solvedPipe(t, 1)
	pipe.replaceSamples(t, "*/87/plane_mid.vtp", flowtest.PlaneFile()[:200])
	pipe.expectSampleFault(t, context.Background(), pipeline.Failed, `plane "mid"`, "not a complete VTKFile")
}

func TestSampleWithoutARequestedFieldIsAnError(t *testing.T) {
	pipe := solvedPipe(t, 1)
	pipe.replaceSamples(t, "*/87/plane_mid.vtp", strings.Replace(flowtest.PlaneFile(), "Name='p'", "Name='T'", 1))
	pipe.expectSampleFault(t, context.Background(), pipeline.Failed, `plane "mid"`, `"p"`)
}

func TestFatalBlockWithExitCodeZeroIsAnError(t *testing.T) {
	pipe := solvedPipe(t, 1)
	pipe.change("postProcess", func(s *flowtest.Script) {
		s.Log = "--> FOAM Warning : \n--> FOAM FATAL IO ERROR: (openfoam-2612)\nEntry 'axis' not found in dictionary \"/work/system/x\"\n\n\nfile: system/x at line 4.\n\n\nEnd\n\n"
	})
	report := pipe.expectSampleFault(t, context.Background(), pipeline.Failed, "Entry 'axis' not found")
	if report.Fatal == nil {
		t.Errorf("got %+v, want the fatal block", report)
	}
}

// A result of an earlier request, or of an earlier time, is never a new one.
func TestOldSamplesAreNotReadAsNew(t *testing.T) {
	pipe := solvedPipe(t, 1)
	old := pipe.sample(t)
	early := strings.Replace(pipe.caseFile(old.Files[flowtest.PipePlane]), "87", "50", 1)
	pipe.runner.Scripts["postProcess"] = flowtest.Script{Log: "End\n\n", BeforeEnd: func(string) {
		for _, file := range old.Files {
			if _, err := os.Stat(pipe.caseFile(file)); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the old result %s is there during the new run (%v)", file, err)
			}
		}
		if err := errors.Join(os.MkdirAll(filepath.Dir(early), 0o700), os.WriteFile(early, []byte(flowtest.PlaneFile()), 0o600)); err != nil {
			t.Error(err)
		}
	}}
	pipe.expectSampleFault(t, context.Background(), pipeline.Failed, `plane "mid"`, `streamlines "jet"`)
}

// caseTree gives the content of each file of the case.
func (p *scriptedPipe) caseTree(t *testing.T) map[string]string {
	t.Helper()
	found := map[string]string{}
	err := filepath.WalkDir(p.caseFile("."), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		name, _ := filepath.Rel(p.caseFile("."), path)
		found[filepath.ToSlash(name)] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func checkOnlySampleFilesAdded(t *testing.T, before, after map[string]string) {
	t.Helper()
	for name, content := range before {
		if after[name] != content {
			t.Errorf("%s has changed", name)
		}
	}
	for name := range after {
		if _, old := before[name]; !old && !strings.HasPrefix(name, "system/flowSample_") &&
			!strings.HasPrefix(name, "postProcessing/flowSample_") && !strings.HasPrefix(name, "postProcessing/sets/flowSample_") {
			t.Errorf("got the new file %s, want only the request and its results", name)
		}
	}
}

func TestSampleChangesNoFileOfTheCase(t *testing.T) {
	pipe := solvedPipe(t, 1)
	before := pipe.caseTree(t)
	first := pipe.sample(t)
	after := pipe.caseTree(t)
	checkOnlySampleFilesAdded(t, before, after)
	if second := pipe.sample(t); !maps.Equal(first.Files, second.Files) || !maps.Equal(pipe.caseTree(t), after) {
		t.Errorf("got %v and %v for equal requests, want the same files", first.Files, second.Files)
	}
}

func TestSampleOfARunThatHasFields(t *testing.T) {
	for want, change := range map[pipeline.Outcome]func(*scriptedPipe) context.Context{
		pipeline.NotConverged: func(p *scriptedPipe) context.Context {
			p.change("simpleFoam", func(s *flowtest.Script) { s.Log = flowtest.SolverLog(false) })
			return context.Background()
		},
		pipeline.Stopped: stopDuringTheSolve,
	} {
		t.Run(string(want), func(t *testing.T) {
			pipe := newScriptedPipe(t, 1)
			if report := pipe.run(t, change(pipe), 1); report.Outcome != want {
				t.Fatalf("got %+v, want %s", report, want)
			}
			if got := pipe.sample(t); got.Outcome != want {
				t.Errorf("got the outcome %s, want %s", got.Outcome, want)
			}
		})
	}
}

func stopDuringTheSolve(p *scriptedPipe) context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	p.change("simpleFoam", func(s *flowtest.Script) {
		s.UntilCancel = true
		s.AtStart = func(string) { cancel() }
	})
	return ctx
}

func TestSampleRefusesARunWithoutAResult(t *testing.T) {
	cases := map[string]struct {
		change func(*scriptedPipe) context.Context
		want   string
	}{
		"Diverged": {func(p *scriptedPipe) context.Context {
			changeSolverFiles(p, flowtest.OpeningFiles("L0001", 1e30, -flowtest.PipeFlow))
			return context.Background()
		}, "Diverged"},
		"Failed": {func(p *scriptedPipe) context.Context {
			p.change("checkMesh", func(s *flowtest.Script) { s.Log = "" })
			return context.Background()
		}, "Failed"},
		"Stopped without fields": {func(p *scriptedPipe) context.Context {
			ctx := stopDuringTheSolve(p)
			p.change("simpleFoam", func(s *flowtest.Script) { delete(s.Files, "87/U"); delete(s.Files, "87/p") })
			return ctx
		}, "Stopped"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			pipe := newScriptedPipe(t, 1)
			pipe.run(t, c.change(pipe), 1)
			pipe.expectSampleRefusal(t, pipeSamples(), c.want)
		})
	}
}

func TestSampleRefusesAStudyWithoutARun(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	pipe.expectSampleRefusal(t, pipeSamples(), "S1")
	pipe = solvedPipe(t, 1)
	if err := os.Remove(pipe.caseFile("flowReport.json")); err != nil {
		t.Fatal(err)
	}
	pipe.expectSampleRefusal(t, pipeSamples(), "flowReport.json")
	if err := os.WriteFile(pipe.caseFile("flowReport.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	pipe.expectSampleRefusal(t, pipeSamples(), "flowReport.json")
}

func TestSampleRefusesTheRequest(t *testing.T) {
	pipe := solvedPipe(t, 1)
	pipe.expectSampleRefusal(t, casegen.SampleRequest{Fields: []string{"p"}}, "0 planes")
	wall := pipeSamples()
	wall.Streamlines[0].FromPatch = "F0001"
	pipe.expectSampleRefusal(t, wall, "L0001, L0002")
	if _, err := os.Stat(pipe.caseFile("postProcessing/sets")); err == nil {
		t.Error("a refused request made a folder")
	}
	if err := os.WriteFile(pipe.caseFile("constant/polyMesh/boundary"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	pipe.expectSampleRefusal(t, pipeSamples(), "boundary of the mesh")
}

func TestSampleRefusesAVersionOrAStudyID(t *testing.T) {
	pipe := solvedPipe(t, 1)
	if _, err := pipe.engine.Sample(context.Background(), "../S1", pipeSamples()); err == nil || !strings.Contains(err.Error(), "../S1") {
		t.Errorf("got %v, want an error with the study ID", err)
	}
	pipe.engine.Runtime = foamrun.NewNative("/opt/openfoam2512", foamrun.Version{API: 2512})
	if _, err := pipe.engine.Sample(context.Background(), "S1", pipeSamples()); err == nil || !strings.Contains(err.Error(), "2512") {
		t.Errorf("got %v, want an error with the version", err)
	}
	if pipe.postProcessLine() != "" {
		t.Errorf("got the commands %q, want no postProcess", pipe.runner.Commands())
	}
}

func TestCancelledSampleIsStopped(t *testing.T) {
	pipe := solvedPipe(t, 1)
	ctx, cancel := context.WithCancel(context.Background())
	pipe.change("postProcess", func(s *flowtest.Script) {
		s.UntilCancel, s.AtStart = true, func(string) { cancel() }
	})
	pipe.expectSampleFault(t, ctx, pipeline.Stopped, "postProcess was stopped")
	started := len(pipe.runner.Commands())
	pipe.expectSampleFault(t, ctx, pipeline.Stopped)
	if got := pipe.runner.Commands(); len(got) != started {
		t.Errorf("got the commands %q, want none after the cancel", got[started:])
	}
}

// A sample never runs beside a solver in the same folder.
func TestSampleWaitsForTheRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pipe := solvedPipe(t, 1)
		release, err := pipe.engine.Store.Lock("S1")
		if err != nil {
			t.Fatal(err)
		}
		ended := make(chan error, 1)
		go func() {
			_, err := pipe.engine.Sample(context.Background(), "S1", pipeSamples())
			ended <- err
		}()
		synctest.Wait()
		if pipe.postProcessLine() != "" {
			t.Error("postProcess started during a run of the study")
		}
		release()
		if err := <-ended; err != nil {
			t.Error(err)
		}
	})
}

// A run must not replace the case while postProcess reads it.
func TestRunWaitsForTheSample(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pipe := solvedPipe(t, 1)
		mayEnd, order := make(chan struct{}), make(chan string, 2)
		pipe.change("postProcess", func(s *flowtest.Script) {
			s.AtStart = func(string) { <-mayEnd; order <- "sample" }
		})
		go func() { pipe.sample(t) }()
		synctest.Wait()
		go func() {
			release, err := pipe.engine.Store.Lock("S1")
			if err != nil {
				t.Error(err)
				return
			}
			order <- "run"
			release()
		}()
		synctest.Wait()
		close(mayEnd)
		if first, second := <-order, <-order; first != "sample" || second != "run" {
			t.Errorf("got the order %s, %s, want the run after the sample", first, second)
		}
		synctest.Wait()
		if _, err := os.Stat(pipe.caseFile(".") + ".lock"); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("got %v, want no lock file after the end", err)
		}
	})
}

func TestSampleTellsItsStage(t *testing.T) {
	pipe := solvedPipe(t, 1)
	var stages []string
	pipe.engine.Progress = func(stage string, _, _ int) { stages = append(stages, stage) }
	pipe.sample(t)
	if !slices.Equal(stages, []string{pipeline.StageSample}) {
		t.Errorf("got the stages %q, want Sample", stages)
	}
}

// The report in the case folder has the outcome that a later sample needs.
func TestRunLeavesItsReportInTheCase(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	report := pipe.run(t, context.Background(), 1)
	want, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(pipe.caseFile("flowReport.json")); err != nil || string(got) != string(want) {
		t.Errorf("got %s and the error %v, want %s", got, err, want)
	}
}

func TestReportThatCannotBeWrittenIsAWarning(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	pipe.change("simpleFoam", func(s *flowtest.Script) {
		s.BeforeEnd = func(caseFolder string) {
			if err := os.Mkdir(filepath.Join(caseFolder, "flowReport.json"), 0o700); err != nil {
				t.Error(err)
			}
		}
	})
	report := pipe.run(t, context.Background(), 1)
	if report.Outcome != pipeline.Complete || len(report.Warnings) != 1 || !strings.Contains(report.Stages[len(report.Stages)-1].Detail, "flowReport.json") {
		t.Errorf("got %s and the warnings %q, want Complete with a warning, and the file in the last detail", report.Outcome, report.Warnings)
	}
}
