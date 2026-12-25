// SPDX-License-Identifier: GPL-3.0-or-later

//go:build solvers

package solvertest

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

// cleanupReserve is the time before the limit of go test in which a run stops its
// programs. go test itself would end at once and leave them.
const cleanupReserve = 2 * time.Minute

// flowCase is a study with its geometry.
type flowCase struct {
	study study.Study
	snap  domain.Snapshot
	ranks int
}

// solved is a run that came to its end, with each outcome.
type solved struct {
	study    study.Study
	folder   string
	engine   pipeline.Engine
	report   pipeline.Report
	programs []programRun
	stages   map[string]time.Duration
	bytes    int64 // of the complete case, before a test adds samples
}

// programRun is what the witness saw of one program.
type programRun struct {
	name    string
	exit    foamrun.Exit
	started foamrun.StartedProgram
}

// ranksUpTo is not more than the usual number of processor cores, because mpirun
// refuses more ranks than cores.
func ranksUpTo(most int) int { return max(1, min(most, runtime.NumCPU()/2)) }

// testContext ends some time before the limit of go test.
func testContext(t *testing.T) (context.Context, context.CancelFunc) {
	t.Helper()
	limit, limited := t.Deadline()
	if !limited {
		return context.WithCancel(testBench.ctx)
	}
	return context.WithDeadline(testBench.ctx, limit.Add(-cleanupReserve))
}

// witnessRunner is the real runner, and it keeps the end of each program.
type witnessRunner struct {
	foamrun.Runner
	programs []programRun
}

func (w *witnessRunner) Run(ctx context.Context, spec foamrun.ProcessSpec, logPath string, ladder foamrun.StopLadder) (foamrun.Exit, error) {
	seen := programRun{name: strings.TrimPrefix(filepath.Base(logPath), "log.")}
	record := spec.OnStart
	spec.OnStart = func(p foamrun.StartedProgram) error {
		seen.started = p
		if record == nil {
			return nil
		}
		return record(p)
	}
	exit, err := w.Runner.Run(ctx, spec, logPath, ladder)
	seen.exit = exit
	w.programs = append(w.programs, seen)
	return exit, err
}

// stageClock keeps the start of each stage. next gets each progress call too.
type stageClock struct {
	names  []string
	starts []time.Time
	next   pipeline.Progress
}

func (c *stageClock) progress(stage string, iteration, maximum int) {
	if iteration == 0 {
		c.names, c.starts = append(c.names, stage), append(c.starts, time.Now())
	}
	if c.next != nil {
		c.next(stage, iteration, maximum)
	}
}

func (c *stageClock) durations() map[string]time.Duration {
	took := map[string]time.Duration{}
	ends := append(slices.Clone(c.starts), time.Now())
	for i, name := range c.names {
		took[name] = ends[i+1].Sub(ends[i])
	}
	return took
}

// run solves the study as a user does.
func (c flowCase) run(t *testing.T) solved {
	t.Helper()
	return c.runWith(t, nil, func(ctx context.Context, e pipeline.Engine) (pipeline.Report, error) {
		return e.Run(ctx, c.study, c.snap, c.ranks)
	})
}

// runWith also proves that nothing of the run stays in the computer.
func (c flowCase) runWith(t *testing.T, progress pipeline.Progress, start func(context.Context, pipeline.Engine) (pipeline.Report, error)) solved {
	t.Helper()
	ctx, cancel := testContext(t)
	defer cancel()
	witness, clock := &witnessRunner{Runner: foamrun.NewRunner()}, &stageClock{next: progress}
	engine := pipeline.Engine{Runtime: testBench.runtime, Window: testBench.window, Runner: witness, Store: testBench.store, Progress: clock.progress}
	report, err := start(ctx, engine)
	checkNothingStays(t, witness.programs)
	if err != nil {
		t.Fatalf("the run did not start: %v", err)
	}
	folder, err := testBench.store.CaseFolder(c.study.ID)
	if err != nil {
		t.Fatal(err)
	}
	engine.Progress = nil
	t.Logf("%s: %s, %d cells, %d ranks, %v", c.study.ID, report.Outcome, report.Mesh.Cells, c.ranks, clock.durations())
	return solved{study: c.study, folder: folder, engine: engine, report: report, programs: witness.programs, stages: clock.durations(), bytes: folderBytes(t, folder)}
}

// changed makes the case of a study and gives it to change before the run. The
// readiness checks refuse some of these cases, so only Execute can run them.
func (c flowCase) changed(t *testing.T, scale float64, change func(casegen.Case) casegen.Case) solved {
	t.Helper()
	in, err := casegen.NewInput(c.study, c.snap, c.ranks)
	if err != nil {
		t.Fatal(err)
	}
	return c.execute(t, in, scale, change)
}

func (c flowCase) execute(t *testing.T, in casegen.Input, scale float64, change func(casegen.Case) casegen.Case) solved {
	t.Helper()
	made, err := casegen.Generate(in)
	if err != nil {
		t.Fatal(err)
	}
	return c.runWith(t, nil, func(ctx context.Context, e pipeline.Engine) (pipeline.Report, error) {
		return e.Execute(ctx, change(made), c.study, scale, c.ranks)
	})
}

// replaceInCase changes one text of one case file. The text must be there one time.
func replaceInCase(t *testing.T, made casegen.Case, path, old, replacement string) casegen.Case {
	t.Helper()
	files := append([]casegen.File{}, made.Files...)
	for i, f := range files {
		if f.Path != path {
			continue
		}
		if n := strings.Count(string(f.Content), old); n != 1 {
			t.Fatalf("%s has %d times %q, want 1", path, n, old)
		}
		files[i].Content = []byte(strings.Replace(string(f.Content), old, replacement, 1))
		made.Files = files
		return made
	}
	t.Fatalf("the case has no file %s", path)
	return made
}

func (s solved) mustBe(t *testing.T, want pipeline.Outcome) {
	t.Helper()
	if s.report.Outcome != want {
		t.Fatalf("%s: the outcome is %s, want %s: %+v", s.study.ID, s.report.Outcome, want, s.report.Stages)
	}
}

func (s solved) lastProgram(t *testing.T) programRun {
	t.Helper()
	if len(s.programs) == 0 {
		t.Fatalf("%s: no program ran", s.study.ID)
	}
	return s.programs[len(s.programs)-1]
}

// value is one number of the report.
func (s solved) value(t *testing.T, name string) float64 {
	t.Helper()
	for _, v := range s.report.Values {
		if v.Name == name {
			return v.Value
		}
	}
	t.Fatalf("%s: the report has no value %q: %+v", s.study.ID, name, s.report.Values)
	return 0
}

// checkNothingStays fails for a program or a container that is there after its run.
func checkNothingStays(t *testing.T, programs []programRun) {
	t.Helper()
	for _, p := range programs {
		if p.started.Process > 0 && sessionLives(t, p.started.Process) {
			t.Errorf("a process of %s stays: session %d", p.name, p.started.Process)
		}
		if p.started.Container == "" {
			continue
		}
		listed, err := exec.Command(p.started.Engine, "container", "ls", "--all", "--quiet", "--filter", "name="+p.started.Container).Output()
		if err != nil {
			t.Errorf("list the containers: %v", err)
		}
		if len(listed) > 0 {
			t.Errorf("the container %s of %s stays", p.started.Container, p.name)
		}
	}
}

// sessionLives also finds the children of a program, for example the ranks of
// mpirun. The runner starts each program in a session of its own.
func sessionLives(t *testing.T, session int) bool {
	t.Helper()
	err := exec.Command("pgrep", "-s", strconv.Itoa(session)).Run()
	var ended *exec.ExitError
	if errors.As(err, &ended) && ended.ExitCode() == 1 { // no process found
		return false
	}
	if err != nil {
		t.Fatalf("search the processes of session %d: %v", session, err)
	}
	return true
}

// TestSessionLives makes sure that the search can find a process: 0 is the session of
// the test itself.
func TestSessionLives(t *testing.T) {
	if !sessionLives(t, 0) {
		t.Error("the search does not find the process of this test")
	}
}

// folderBytes is the size of all files below a folder.
func folderBytes(t *testing.T, folder string) int64 {
	t.Helper()
	total := int64(0)
	err := filepath.Walk(folder, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info.Mode().IsRegular() {
			total += info.Size()
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return total
}
