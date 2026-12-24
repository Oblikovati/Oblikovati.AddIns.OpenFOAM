// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"oblikovati.org/flow/flow/foamrun"
)

// runAndCancel starts the program, cancels when it is ready, and measures the
// time from the cancel to the end.
func runAndCancel(t *testing.T, folder string, spec foamrun.ProcessSpec, ladder foamrun.StopLadder) (foamrun.Exit, time.Duration, error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cancelled := make(chan time.Time, 1)
	go func() {
		awaitMark(folder, "ready")
		cancelled <- time.Now()
		cancel()
	}()
	exit, err := foamrun.NewRunner().Run(ctx, spec, filepath.Join(folder, "log"), ladder)
	return exit, time.Since(<-cancelled), err
}

// signalStop is the end of a child after the signal step. Windows has no end
// signal, so there the kill step ends the child immediately.
func signalStop() foamrun.Exit {
	if runtime.GOOS == "windows" {
		return foamrun.Exit{Code: 1, StoppedBy: "kill"}
	}
	return foamrun.Exit{Code: -1, StoppedBy: "signal"}
}

func stopFileTrigger(folder string) func() error {
	return func() error { return os.WriteFile(filepath.Join(folder, "stop"), nil, 0o600) }
}

func runChildAndCancel(t *testing.T, mode string, ladder foamrun.StopLadder) (foamrun.Exit, time.Duration) {
	t.Helper()
	folder := t.TempDir()
	if ladder.Trigger == nil {
		ladder.Trigger = stopFileTrigger(folder)
	}
	spec := foamrun.ProcessSpec{Argv: childCommand(t, mode, folder), Dir: folder}
	exit, elapsed, err := runAndCancel(t, folder, spec, ladder)
	if err != nil {
		t.Fatal(err)
	}
	return exit, elapsed
}

func TestStopUsesTheTriggerFirst(t *testing.T) {
	exit, elapsed := runChildAndCancel(t, "obey", foamrun.StopLadder{Grace: 5 * time.Second, KillAfter: time.Second})
	if exit != (foamrun.Exit{StoppedBy: "trigger"}) || elapsed > 4*time.Second {
		t.Fatalf("got %+v after %v, want a stop by the trigger", exit, elapsed)
	}
}

func TestStopSignalsAChildThatIgnoresTheTrigger(t *testing.T) {
	silent := func() error { return nil }
	exit, _ := runChildAndCancel(t, "obey", foamrun.StopLadder{Trigger: silent, Grace: 100 * time.Millisecond, KillAfter: 5 * time.Second})
	if exit != signalStop() {
		t.Fatalf("got %+v, want a stop by the signal", exit)
	}
}

func TestStopKillsAChildThatIgnoresEverything(t *testing.T) {
	exit, _ := runChildAndCancel(t, "ignore", foamrun.StopLadder{Grace: 100 * time.Millisecond, KillAfter: 100 * time.Millisecond})
	if exit.StoppedBy != "kill" {
		t.Fatalf("got %+v, want a kill", exit)
	}
}

func TestStopWithoutATriggerDoesNotWait(t *testing.T) {
	folder := t.TempDir()
	spec := foamrun.ProcessSpec{Argv: childCommand(t, "obey", folder), Dir: folder}
	exit, elapsed, err := runAndCancel(t, folder, spec, foamrun.StopLadder{Grace: time.Minute, KillAfter: 5 * time.Second})
	if err != nil || exit != signalStop() || elapsed > 4*time.Second {
		t.Fatalf("got %+v after %v, %v, want an immediate stop by the signal", exit, elapsed, err)
	}
}

func TestStopGoesOnAfterATriggerError(t *testing.T) {
	folder := t.TempDir()
	fault := errors.New("disk is full")
	ladder := foamrun.StopLadder{Trigger: func() error { return fault }, Grace: time.Minute, KillAfter: 5 * time.Second}
	spec := foamrun.ProcessSpec{Argv: childCommand(t, "obey", folder), Dir: folder}
	exit, _, err := runAndCancel(t, folder, spec, ladder)
	if !errors.Is(err, fault) || exit != signalStop() {
		t.Fatalf("got %+v, %v, want a stop by the signal and the error of the trigger", exit, err)
	}
}

func TestStopEndsGrandchildren(t *testing.T) {
	folder := t.TempDir()
	spec := foamrun.ProcessSpec{Argv: childCommand(t, "spawn", folder), Dir: folder}
	ladder := foamrun.StopLadder{Trigger: stopFileTrigger(folder), Grace: 100 * time.Millisecond, KillAfter: 100 * time.Millisecond}
	exit, _, err := runAndCancel(t, folder, spec, ladder)
	if err != nil || exit.StoppedBy != "kill" {
		t.Fatalf("got %+v, %v, want a kill because of the grandchild", exit, err)
	}
	if id := grandchildID(t, folder); processExists(id) {
		t.Fatalf("the grandchild %d runs after the stop", id)
	}
}

func TestRunEndsAGrandchildThatStays(t *testing.T) {
	folder := t.TempDir()
	start := time.Now()
	spec := foamrun.ProcessSpec{Argv: childCommand(t, "leave", folder), Dir: folder}
	exit, err := foamrun.NewRunner().Run(context.Background(), spec, filepath.Join(folder, "log"), foamrun.StopLadder{})
	if err != nil || exit != (foamrun.Exit{}) || time.Since(start) > childLife/2 {
		t.Fatalf("got %+v, %v after %v, want a usual end", exit, err, time.Since(start))
	}
	if id := grandchildID(t, folder); processExists(id) {
		t.Fatalf("the grandchild %d runs after the end", id)
	}
}

func TestLogHasTheCompleteOutput(t *testing.T) {
	folder := t.TempDir()
	logPath := filepath.Join(folder, "log")
	spec := foamrun.ProcessSpec{Argv: childCommand(t, "talk", folder), Dir: folder}
	if _, err := foamrun.NewRunner().Run(context.Background(), spec, logPath, foamrun.StopLadder{}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(logPath)
	if err != nil || string(got) != longText() {
		t.Fatalf("got %d bytes, %v, want the %d bytes of the child", len(got), err, len(longText()))
	}
}

func TestExitCodeOfAProgramIsNotAnError(t *testing.T) {
	folder := t.TempDir()
	spec := foamrun.ProcessSpec{Argv: childCommand(t, "fail", folder), Dir: folder}
	exit, err := foamrun.NewRunner().Run(context.Background(), spec, filepath.Join(folder, "log"), foamrun.StopLadder{})
	if err != nil || exit != (foamrun.Exit{Code: 3}) {
		t.Fatalf("got %+v, %v, want code 3", exit, err)
	}
}

func TestCancelBeforeTheStartStartsNothing(t *testing.T) {
	folder := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	spec := foamrun.ProcessSpec{Argv: childCommand(t, "obey", folder), Dir: folder}
	exit, err := foamrun.NewRunner().Run(ctx, spec, filepath.Join(folder, "log"), foamrun.StopLadder{})
	if !errors.Is(err, context.Canceled) || exit != (foamrun.Exit{Code: -1}) {
		t.Fatalf("got %+v, %v, want no start", exit, err)
	}
	if marked(folder, "log") || marked(folder, "ready") {
		t.Fatal("a cancelled run made files")
	}
}

func TestRunNamesWhatCannotStart(t *testing.T) {
	folder := t.TempDir()
	for want, c := range map[string]struct {
		argv []string
		log  string
	}{
		"no-such-program": {[]string{filepath.Join(folder, "no-such-program")}, "log"},
		"program and its": {nil, "log"},
		"no-such-folder":  {[]string{"program"}, "no-such-folder/log"},
	} {
		spec := foamrun.ProcessSpec{Argv: c.argv, Dir: folder}
		exit, err := foamrun.NewRunner().Run(context.Background(), spec, filepath.Join(folder, c.log), foamrun.StopLadder{})
		if err == nil || !strings.Contains(err.Error(), want) || exit.Code != -1 {
			t.Errorf("got %+v, %v, want an error with %q", exit, err, want)
		}
	}
}

// containerSpec is a run of the fake engine. stop and kill are its subcommands.
func containerSpec(t *testing.T, folder, stop, kill string) foamrun.ProcessSpec {
	engine := childCommand(t, "engine", folder)
	command := func(name string) []string { return []string{engine[0], engine[1], name} }
	return foamrun.ProcessSpec{Argv: command("run"), Dir: folder,
		StopArgv: command(stop), KillArgv: command(kill), RemoveArgv: command("remove")}
}

func TestStopOfAContainer(t *testing.T) {
	for _, c := range []struct {
		name, stop, kill string
		killAfter        time.Duration
		by               string
	}{
		{"stop command", "remove", "refuse", 10 * time.Second, "signal"},
		{"container that is just made", "second-time", "refuse", 10 * time.Second, "signal"},
		{"stop command without effect", "nothing", "remove", 300 * time.Millisecond, "kill"},
		{"slow stop command", "hang", "remove", 300 * time.Millisecond, "kill"},
	} {
		t.Run(c.name, func(t *testing.T) {
			folder := t.TempDir()
			ladder := foamrun.StopLadder{KillAfter: c.killAfter}
			exit, _, err := runAndCancel(t, folder, containerSpec(t, folder, c.stop, c.kill), ladder)
			if err != nil || exit != (foamrun.Exit{Code: 137, StoppedBy: c.by}) || marked(folder, "container") {
				t.Fatalf("got %+v, %v, container runs: %t; want a stop by %s", exit, err, marked(folder, "container"), c.by)
			}
		})
	}
}

func TestStopReportsARefusedStopCommand(t *testing.T) {
	folder := t.TempDir()
	ladder := foamrun.StopLadder{KillAfter: 300 * time.Millisecond}
	exit, _, err := runAndCancel(t, folder, containerSpec(t, folder, "refuse", "remove"), ladder)
	if exit.StoppedBy != "kill" || err == nil || !strings.Contains(err.Error(), "no such container") {
		t.Fatalf("got %+v, %v, want a kill and the message of the engine", exit, err)
	}
}
