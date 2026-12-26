// SPDX-License-Identifier: GPL-3.0-or-later

package flowtest_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/foamrun"
)

func runScript(t *testing.T, ctx context.Context, runner *flowtest.ScriptedRunner, ladder foamrun.StopLadder, argv ...string) (folder string, exit foamrun.Exit, err error) {
	t.Helper()
	folder = t.TempDir()
	spec := foamrun.ProcessSpec{Argv: append([]string{"launcher"}, argv...), Dir: folder}
	exit, err = runner.Run(ctx, spec, filepath.Join(folder, "log"), ladder)
	return folder, exit, err
}

func TestScriptedRunnerWritesTheScript(t *testing.T) {
	runner := &flowtest.ScriptedRunner{Scripts: map[string]flowtest.Script{
		"checkMesh": {Log: "End\n", Files: map[string]string{"a/b": "text"}, Exit: foamrun.Exit{Code: 3}},
	}}
	folder, exit, err := runScript(t, context.Background(), runner, foamrun.StopLadder{}, "checkMesh", "-x")
	if err != nil || exit.Code != 3 {
		t.Fatalf("got %+v and the error %v, want the code 3", exit, err)
	}
	for name, want := range map[string]string{"log": "End\n", "a/b": "text"} {
		if got, err := os.ReadFile(filepath.Join(folder, name)); err != nil || string(got) != want {
			t.Errorf("%s: got %q and the error %v, want %q", name, got, err, want)
		}
	}
	if got := runner.Events(); !slices.Equal(got, []string{"start checkMesh -x", "end checkMesh -x"}) {
		t.Errorf("got the events %q", got)
	}
	if _, _, err := runScript(t, context.Background(), runner, foamrun.StopLadder{}, "potentialFoam"); err == nil {
		t.Error("got no error for a program without a script")
	}
}

func TestScriptedRunnerObeysACancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	runner := &flowtest.ScriptedRunner{Scripts: map[string]flowtest.Script{
		"simpleFoam": {UntilCancel: true, AtStart: func(string) { cancel() }},
	}}
	triggered := false
	ladder := foamrun.StopLadder{Trigger: func() error { triggered = true; return nil }}
	if _, exit, err := runScript(t, ctx, runner, ladder, "simpleFoam"); err != nil || exit.StoppedBy != "trigger" || !triggered {
		t.Fatalf("got %+v and the error %v, want a stop by the trigger", exit, err)
	}
	if _, _, err := runScript(t, ctx, runner, ladder, "simpleFoam"); err == nil || len(runner.Commands()) != 1 {
		t.Fatalf("got the error %v and the commands %q, want no start after the cancel", err, runner.Commands())
	}
}

func TestScriptedRunnerUsesEachLimitOfTheLadder(t *testing.T) {
	const grace, killAfter, killTime = 3 * time.Second, 5 * time.Second, 7 * time.Second
	for name, c := range map[string]struct {
		trigger func() error
		want    time.Duration
	}{
		"solver": {func() error { return nil }, grace + killAfter + killTime},
		"other":  {nil, killAfter + killTime},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				runner := &flowtest.ScriptedRunner{Scripts: map[string]flowtest.Script{
					"simpleFoam": {UntilCancel: true, KillTime: killTime, Files: map[string]string{"87/U": "text"}, AtStart: func(string) { cancel() }},
				}}
				begin := time.Now()
				folder, exit, err := runScript(t, ctx, runner, foamrun.StopLadder{Trigger: c.trigger, Grace: grace, KillAfter: killAfter}, "simpleFoam")
				if waited := time.Since(begin); err != nil || waited != c.want || exit != (foamrun.Exit{Code: -1, StoppedBy: "kill"}) {
					t.Errorf("got %+v after %v and the error %v, want a kill after %v", exit, waited, err, c.want)
				}
				if _, err := os.Stat(filepath.Join(folder, "87", "U")); err != nil {
					t.Errorf("got %v, want the earlier result", err)
				}
			})
		})
	}
}

// A parallel solver writes its result only in the folders of the ranks.
func TestPipeRunnerHasTheFilesOfEachProgram(t *testing.T) {
	for ranks, folder := range map[int]string{1: "87/U", 4: "processor0/87/U"} {
		if _, found := flowtest.PipeRunner(ranks).Scripts["simpleFoam"].Files[folder]; !found {
			t.Errorf("%d ranks: the solver has no file %s", ranks, folder)
		}
	}
}

// simpleFoam in post-processing mode uses the postProcess script rather than the solver script.
func TestScriptedRunnerUsesPostProcessForSolverPostProcess(t *testing.T) {
	runner := &flowtest.ScriptedRunner{Scripts: map[string]flowtest.Script{
		"simpleFoam":  {Log: "solver\n", Files: map[string]string{"87/U": "velocity"}},
		"postProcess": {Log: "sample\n"},
	}}
	folder, _, err := runScript(t, context.Background(), runner, foamrun.StopLadder{}, "simpleFoam", "-postProcess", "-dict", "system/s")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(folder, "log")); err != nil || string(got) != "sample\n" {
		t.Errorf("got log %q and error %v, want sample", got, err)
	}
	if _, err := os.Stat(filepath.Join(folder, "87", "U")); err == nil {
		t.Error("simpleFoam -postProcess ran the solver script and wrote 87/U")
	}
}
