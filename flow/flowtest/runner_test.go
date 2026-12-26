// SPDX-License-Identifier: GPL-3.0-or-later

package flowtest_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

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

// A parallel solver writes its result only in the folders of the ranks.
func TestPipeRunnerHasTheFilesOfEachProgram(t *testing.T) {
	for ranks, folder := range map[int]string{1: "87/U", 4: "processor0/87/U"} {
		if _, found := flowtest.PipeRunner(ranks).Scripts["simpleFoam"].Files[folder]; !found {
			t.Errorf("%d ranks: the solver has no file %s", ranks, folder)
		}
	}
}
