// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"oblikovati.org/flow/flow/foamrun"
)

// hostProgram is the mode of the program that hostChild starts.
const hostProgram = "FLOW_HOST_PROGRAM"

// hostChild is an application that starts a program with the real runner, stores its
// identity, and then waits for its own crash.
func hostChild(folder string) {
	if err := os.Setenv("FLOW_CHILD", os.Getenv(hostProgram)); err != nil {
		panic(err)
	}
	spec := foamrun.ProcessSpec{Argv: []string{os.Args[0], folder}, Dir: folder}
	spec.OnStart = func(started foamrun.StartedProgram) error {
		text, err := json.Marshal(started)
		if err != nil {
			return err
		}
		mark(folder, "started", string(text))
		time.Sleep(childLife)
		return nil
	}
	_, _ = foamrun.NewRunner().Run(context.Background(), spec, filepath.Join(folder, "log"), foamrun.StopLadder{})
}

// crashedHost starts hostChild, kills it when its program is ready, and gives the
// identity of the program that stays.
func crashedHost(t *testing.T, program, folder string) foamrun.StartedProgram {
	t.Helper()
	t.Setenv(hostProgram, program)
	argv := childCommand(t, "host", folder)
	host := exec.Command(argv[0], argv[1:]...)
	if err := host.Start(); err != nil {
		t.Fatal(err)
	}
	awaitMark(folder, "started")
	awaitMark(folder, "ready")
	_ = host.Process.Kill()
	_ = host.Wait()
	text, err := os.ReadFile(filepath.Join(folder, "started"))
	if err != nil {
		t.Fatal(err)
	}
	var started foamrun.StartedProgram
	if err := json.Unmarshal(text, &started); err != nil {
		t.Fatal(err)
	}
	return started
}

func awaitEnd(t *testing.T, process int) {
	t.Helper()
	for end := time.Now().Add(childLife / 2); processExists(process); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the process %d runs", process)
		}
	}
}

func TestEndLeftoverEndsAProgramThatSurvivedItsHost(t *testing.T) {
	folder := t.TempDir()
	started := crashedHost(t, "spawn", folder)
	child := grandchildID(t, folder)
	if runtime.GOOS == "windows" { // the system ends the job of a host that crashed
		awaitEnd(t, started.Process)
		awaitEnd(t, child)
	} else if !processExists(started.Process) || !processExists(child) {
		t.Fatal("the program ended with its host, so this test proves nothing")
	}
	for range 2 { // a program that has ended is no error
		if err := foamrun.EndLeftover(context.Background(), started); err != nil {
			t.Fatal(err)
		}
	}
	if processExists(started.Process) || processExists(child) {
		t.Fatalf("the program %d or its child %d runs", started.Process, child)
	}
}

// Without the first process there is no start time that proves the origin.
func TestEndLeftoverNamesChildrenWithoutTheirProgram(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the system ends the job of a host that crashed")
	}
	folder := t.TempDir()
	started := crashedHost(t, "leave", folder)
	child := grandchildID(t, folder)
	defer func() {
		if process, err := os.FindProcess(child); err == nil {
			_ = process.Kill()
		}
	}()
	awaitEnd(t, started.Process)
	err := foamrun.EndLeftover(context.Background(), started)
	if err == nil || !strings.Contains(err.Error(), strconv.Itoa(started.Process)) || !processExists(child) {
		t.Fatalf("got the error %v, want one that names the process %d", err, started.Process)
	}
}

func TestEndLeftoverKeepsADifferentProcessWithTheSameID(t *testing.T) {
	folder := t.TempDir()
	spec := foamrun.ProcessSpec{Argv: childCommand(t, "obey", folder), Dir: folder}
	spec.OnStart = func(started foamrun.StartedProgram) error {
		awaitMark(folder, "ready")
		started.Start = "an older process"
		err := foamrun.EndLeftover(context.Background(), started)
		mark(folder, "stop", "")
		return err
	}
	exit, err := foamrun.NewRunner().Run(context.Background(), spec, filepath.Join(folder, "log"), foamrun.StopLadder{})
	if err != nil || exit != (foamrun.Exit{}) {
		t.Fatalf("got %+v, %v, want a program that ends by itself", exit, err)
	}
}

// engineCopy is the test binary with the name of a container engine, because
// EndLeftover starts no other program. It is the only program in PATH, so that no test
// can reach the engine of the computer.
func engineCopy(t *testing.T, mode string) string {
	t.Helper()
	name := "docker"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	source, err := os.Open(childCommand(t, mode, "")[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = source.Close() }()
	path := filepath.Join(t.TempDir(), name)
	target, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o700)
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.Copy(target, source)
	if err := errors.Join(err, target.Close()); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(path))
	return path
}

func TestEndLeftoverRemovesOnlyTheContainerWithThisName(t *testing.T) {
	containers := t.TempDir()
	t.Setenv(containerFolder, containers)
	mark(containers, "flow-S1-solve-1a", "")
	mark(containers, "flow-S1-solve-1", "")
	engineCopy(t, "in use")
	started := foamrun.StartedProgram{Engine: "docker", Container: "flow-S1-solve-1"}
	if err := foamrun.EndLeftover(context.Background(), started); err != nil {
		t.Fatal(err)
	}
	if marked(containers, "flow-S1-solve-1") || !marked(containers, "flow-S1-solve-1a") {
		t.Fatal("want only the container flow-S1-solve-1 removed")
	}
}

func TestEndLeftoverNamesAContainerThatStays(t *testing.T) {
	engineCopy(t, "fail")
	started := foamrun.StartedProgram{Engine: "docker", Container: "flow-S1-solve-1"}
	err := foamrun.EndLeftover(context.Background(), started)
	if err == nil || !strings.Contains(err.Error(), "flow-S1-solve-1") || !strings.Contains(err.Error(), "no such thing") {
		t.Fatalf("got the error %v, want one with the name and the message of the engine", err)
	}
}

// A path in a lock file can lead to each program that has the name of an engine.
func TestEndLeftoverStartsNoEngineFromAPath(t *testing.T) {
	containers := t.TempDir()
	t.Setenv(containerFolder, containers)
	mark(containers, "flow-S1-solve-1", "")
	path := engineCopy(t, "in use")
	err := foamrun.EndLeftover(context.Background(), foamrun.StartedProgram{Engine: path, Container: "flow-S1-solve-1"})
	if err == nil || !strings.Contains(err.Error(), strconv.Quote(path)) {
		t.Errorf("got the error %v, want one that names the path %s", err, path)
	}
	if !marked(containers, "flow-S1-solve-1") {
		t.Error("the program from the path of the lock file ran")
	}
}

// The identity comes from a file, and a text of a file must not become a command.
func TestEndLeftoverStartsOnlyAnEngine(t *testing.T) {
	for _, started := range []foamrun.StartedProgram{
		{Engine: "/bin/sh", Container: "S1"}, {Engine: "docker", Container: "--all"},
		{Engine: "docker"}, {Container: "S1"},
	} {
		if err := foamrun.EndLeftover(context.Background(), started); err == nil || !strings.Contains(err.Error(), "expected a container name") {
			t.Errorf("got the error %v for %+v, want a refusal", err, started)
		}
	}
}

func TestOnStartGetsTheProgramThatRuns(t *testing.T) {
	folder := t.TempDir()
	spec := foamrun.ProcessSpec{Argv: childCommand(t, "obey", folder), Dir: folder, Engine: "docker", Container: "S1"}
	spec.OnStart = func(started foamrun.StartedProgram) error {
		start, err := foamrun.ProcessStart(started.Process)
		if want := (foamrun.StartedProgram{Process: started.Process, Start: start, Engine: "docker", Container: "S1"}); err != nil || started != want {
			t.Errorf("got %+v and the error %v, want %+v", started, err, want)
		}
		mark(folder, "stop", "")
		return nil
	}
	exit, err := foamrun.NewRunner().Run(context.Background(), spec, filepath.Join(folder, "log"), foamrun.StopLadder{})
	if err != nil || exit != (foamrun.Exit{}) {
		t.Fatalf("got %+v, %v, want a usual end", exit, err)
	}
}

func TestAnErrorOfOnStartEndsTheProgram(t *testing.T) {
	folder, fault, process := t.TempDir(), errors.New("disk is full"), 0
	spec := foamrun.ProcessSpec{Argv: childCommand(t, "ignore", folder), Dir: folder}
	spec.OnStart = func(started foamrun.StartedProgram) error { process = started.Process; return fault }
	exit, err := foamrun.NewRunner().Run(context.Background(), spec, filepath.Join(folder, "log"), foamrun.StopLadder{})
	if !errors.Is(err, fault) || exit.Code == 0 || processExists(process) {
		t.Fatalf("got %+v, %v, want the error and the end of the process %d", exit, err, process)
	}
}

func TestProcessStartIsStable(t *testing.T) {
	first, err := foamrun.ProcessStart(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond) // more than one clock tick
	if second, err := foamrun.ProcessStart(os.Getpid()); err != nil || first == "" || second != first {
		t.Fatalf("got the start times %q and %q and the error %v, want equal ones", first, second, err)
	}
}

func TestProcessStartOfAProcessThatEnded(t *testing.T) {
	ended := exec.Command(os.Args[0], "-test.run=^$")
	if err := ended.Run(); err != nil {
		t.Fatal(err)
	}
	if _, err := foamrun.ProcessStart(ended.Process.Pid); !errors.Is(err, foamrun.ErrNoProcess) {
		t.Fatalf("got the error %v, want %v", err, foamrun.ErrNoProcess)
	}
}
