// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"oblikovati.org/flow/flow/foamrun"
)

func TestSystemProbeReadsTheComputer(t *testing.T) {
	folder := t.TempDir()
	probe := foamrun.NewSystemProbe()
	t.Setenv("FLOW_PROBE_TEST", "value")
	mark(folder, "a1", "text")
	if got := probe.Env("FLOW_PROBE_TEST"); got != "value" {
		t.Errorf("variable: got %q", got)
	}
	if got := probe.Glob(filepath.Join(folder, "a*")); !slices.Equal(got, []string{filepath.Join(folder, "a1")}) {
		t.Errorf("files: got %q", got)
	}
	if got, err := probe.ReadFile(filepath.Join(folder, "a1")); err != nil || string(got) != "text" {
		t.Errorf("file: got %q, %v", got, err)
	}
}

func TestSystemProbeOutputIsOnlyTheStandardOutput(t *testing.T) {
	got, err := foamrun.NewSystemProbe().Output(context.Background(), childCommand(t, "talk", t.TempDir())...)
	if want := longText(); err != nil || string(got) != want[:len(want)/2] {
		t.Fatalf("got %d bytes, %v, want %d bytes", len(got), err, len(want)/2)
	}
}

func TestSystemProbeNamesACommandThatFails(t *testing.T) {
	probe := foamrun.NewSystemProbe()
	folder := t.TempDir()
	_, err := probe.Output(context.Background(), childCommand(t, "fail", folder)...)
	if err == nil || !strings.Contains(err.Error(), filepath.Base(os.Args[0])) || !strings.Contains(err.Error(), "no such thing") || !strings.Contains(err.Error(), "expected the exit code 0") {
		t.Errorf("got %v, want an error with the command and its message", err)
	}
	if _, err := probe.Output(context.Background()); err == nil {
		t.Error("an empty command gave no error")
	}
	if _, err := probe.Output(context.Background(), filepath.Join(folder, "absent")); err == nil {
		t.Error("an absent program gave no error")
	}
}

func TestSystemProbeCancelEndsTheGrandchildren(t *testing.T) {
	folder := t.TempDir()
	argv := childCommand(t, "spawn", folder)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		awaitMark(folder, "ready")
		cancel()
	}()
	start := time.Now()
	_, err := foamrun.NewSystemProbe().Output(ctx, argv...)
	if !errors.Is(err, context.Canceled) || time.Since(start) > childLife/2 {
		t.Fatalf("got %v after %v, want an immediate cancel", err, time.Since(start))
	}
	if id := grandchildID(t, folder); processExists(id) {
		t.Fatalf("the grandchild %d runs after the cancel", id)
	}
}

func TestSystemProbeStartsNothingAfterACancel(t *testing.T) {
	folder := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := foamrun.NewSystemProbe().Output(ctx, childCommand(t, "leave", folder)...)
	if _, missing := os.Stat(filepath.Join(folder, "ready")); !errors.Is(err, context.Canceled) || missing == nil {
		t.Fatalf("got %v, want no start", err)
	}
}
