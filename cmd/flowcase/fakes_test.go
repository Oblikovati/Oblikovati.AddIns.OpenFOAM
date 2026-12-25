// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/study"
)

// fakeComputer has OpenFOAM installations by folder, and no container engine.
type fakeComputer struct{ installed map[string]string }

func (c fakeComputer) Env(string) string { return "" }

func (c fakeComputer) Glob(string) []string {
	var folders []string
	for folder := range c.installed {
		folders = append(folders, folder)
	}
	return folders
}

func (c fakeComputer) ReadFile(path string) ([]byte, error) {
	for folder, api := range c.installed {
		if path == folder+"/META-INFO/api-info" {
			return []byte("api=" + api + "\npatch=0\n"), nil
		}
		if path == folder+"/etc/openfoam" {
			return nil, nil
		}
	}
	return nil, errors.New("no such file")
}

func (c fakeComputer) Output(context.Context, ...string) ([]byte, error) {
	return nil, errors.New("no such program")
}

const (
	root2612 = "/usr/lib/openfoam/openfoam2612"
	root2512 = "/usr/lib/openfoam/openfoam2512"
)

// bench is the command line with fakes, and the files of the usual pipe.
type bench struct {
	tool             tool
	runner           *flowtest.ScriptedRunner
	stdout, stderr   bytes.Buffer
	study, snapshot  string
	store, directory string
	signals          chan os.Signal
	watches          int // how many times the stop handler was installed
}

func newBench(t *testing.T) *bench {
	t.Helper()
	b := &bench{runner: flowtest.PipeRunner(1), directory: t.TempDir(), signals: make(chan os.Signal, 2)}
	b.store = filepath.Join(b.directory, "store")
	b.tool = tool{
		stdout: &b.stdout, stderr: &lockedWriter{to: &b.stderr},
		probe: fakeComputer{map[string]string{root2612: "2612"}}, runner: b.runner,
		storeRoot: func() (string, error) { return b.store, nil }, window: foamrun.TestedWindow,
	}
	b.tool.watch = func(ctx context.Context, stderr io.Writer) (context.Context, func()) {
		b.watches++
		return stopOnSignal(ctx, b.signals, stderr)
	}
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
	b.study = b.writeStudy(t, flowtest.PipeStudy(snap))
	var file bytes.Buffer
	if err := domain.WriteSnapshot(&file, snap); err != nil {
		t.Fatal(err)
	}
	b.snapshot = b.write(t, "snapshot.json", file.Bytes())
	return b
}

func (b *bench) write(t *testing.T, name string, content []byte) string {
	t.Helper()
	path := filepath.Join(b.directory, name)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func (b *bench) writeStudy(t *testing.T, s study.Study) string {
	t.Helper()
	raw, err := study.Encode(s)
	if err != nil {
		t.Fatal(err)
	}
	return b.write(t, "study-"+s.ID+".json", raw)
}

// call runs one command line, as main does.
func (b *bench) call(args ...string) int {
	b.stdout.Reset()
	b.stderr.Reset()
	return b.tool.execute(context.Background(), args)
}

// answer is the one JSON value on standard output.
func (b *bench) answer(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	var object map[string]json.RawMessage
	if err := json.Unmarshal(b.stdout.Bytes(), &object); err != nil {
		t.Fatalf("got %v for the standard output %q, stderr %q", err, b.stdout.String(), b.stderr.String())
	}
	return object
}

// interruptSolve sends two signals when the solver starts.
func (b *bench) interruptSolve() {
	script := b.runner.Scripts["simpleFoam"]
	script.UntilCancel = true
	script.AtStart = func(string) { b.signals <- syscall.SIGINT; b.signals <- syscall.SIGINT }
	b.runner.Scripts["simpleFoam"] = script
}
