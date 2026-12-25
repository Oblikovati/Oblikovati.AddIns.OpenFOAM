// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"oblikovati.org/flow/flow/foamrun"
)

const (
	// crashStore is set only in the processes that TestAStartEndsTheProgramOfACrashedHost starts.
	crashStore = "FLOW_CRASH_STORE"
	crashLife  = 30 * time.Second
)

// TestCrashProgram is no test: it is the solver of the host that crashes.
func TestCrashProgram(t *testing.T) {
	if os.Getenv(crashStore) == "" {
		t.Skip("only a program for another test")
	}
	time.Sleep(crashLife)
}

// TestCrashHost is no test: it is the host, which has the lock and runs a program.
func TestCrashHost(t *testing.T) {
	root := os.Getenv(crashStore)
	if root == "" {
		t.Skip("only a program for another test")
	}
	lock, err := Store{root: root}.lock(context.Background(), "S1")
	if err != nil {
		t.Fatal(err)
	}
	spec := foamrun.ProcessSpec{Argv: []string{os.Args[0], "-test.run=^TestCrashProgram$"}, Dir: root, OnStart: lock.recordProgram}
	_, _ = foamrun.NewRunner().Run(context.Background(), spec, filepath.Join(root, "log"), foamrun.StopLadder{})
}

// awaitProgram waits until the lock file names a program.
func awaitProgram(t *testing.T, path string) foamrun.StartedProgram {
	t.Helper()
	for end := time.Now().Add(crashLife / 2); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var owner lockOwner
		if json.Unmarshal(raw, &owner) == nil && owner.Program != nil {
			return *owner.Program
		}
	}
	t.Fatalf("the lock file %s names no program", path)
	return foamrun.StartedProgram{}
}

func TestAStartEndsTheProgramOfACrashedHost(t *testing.T) {
	store := testStore(t)
	t.Setenv(crashStore, store.root)
	host := exec.Command(os.Args[0], "-test.run=^TestCrashHost$")
	if err := host.Start(); err != nil {
		t.Fatal(err)
	}
	program := awaitProgram(t, filepath.Join(store.root, "S1"+lockSuffix))
	if _, err := store.Lock("S1"); err == nil || !strings.Contains(err.Error(), fmt.Sprint(host.Process.Pid)) {
		t.Errorf("got the error %v, want one that names the live host %d", err, host.Process.Pid)
	}
	_ = host.Process.Kill()
	_ = host.Wait()
	// Windows ends the program together with its host.
	if _, err := foamrun.ProcessStart(program.Process); err != nil && runtime.GOOS != "windows" {
		t.Fatalf("got the error %v, want a program that survives its host", err)
	}
	expectLocked(t, store)
	if start, err := foamrun.ProcessStart(program.Process); err == nil && start == program.Start {
		t.Fatalf("the program %d of the host that crashed runs after the lock", program.Process)
	}
}

// The process that could not end its program lives, and a later run of it must do so.
func TestTheNextStartEndsTheProgramOfAKeptLock(t *testing.T) {
	store := testStore(t)
	t.Setenv(crashStore, store.root)
	lock, err := store.lock(context.Background(), "S1")
	if err != nil {
		t.Fatal(err)
	}
	started, ended := make(chan foamrun.StartedProgram, 1), make(chan struct{})
	spec := foamrun.ProcessSpec{Argv: []string{os.Args[0], "-test.run=^TestCrashProgram$"}, Dir: store.root}
	spec.OnStart = func(p foamrun.StartedProgram) error { defer func() { started <- p }(); return lock.recordProgram(p) }
	go func() {
		defer close(ended)
		_, _ = foamrun.NewRunner().Run(context.Background(), spec, filepath.Join(store.root, "log"), foamrun.StopLadder{})
	}()
	program := <-started
	if err := lock.keep(); err != nil {
		t.Fatal(err)
	}
	lock.release()
	expectLocked(t, store)
	select {
	case <-ended:
	case <-time.After(crashLife / 2): // the program would end by itself later
		t.Fatalf("the program %d runs after the next start", program.Process)
	}
}

func TestAProgramThatCannotBeEndedKeepsTheLock(t *testing.T) {
	store := testStore(t)
	t.Setenv("PATH", store.root) // without an engine
	owner := lockOwner{Host: thisHost(t), Process: os.Getppid(), Start: "an older process",
		Program: &foamrun.StartedProgram{Engine: "docker", Container: "flow-S1-solve-1"}}
	leaveLock(t, store, owner)
	for range 2 {
		if _, err := store.Lock("S1"); err == nil || !strings.Contains(err.Error(), "flow-S1-solve-1") {
			t.Fatalf("got the error %v, want one that names the container", err)
		}
	}
}
