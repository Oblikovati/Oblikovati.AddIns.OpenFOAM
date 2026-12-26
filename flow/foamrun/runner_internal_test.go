// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestNoContainerStaysWhenTheEngineRefusesTheKill needs the short limit of an
// internal runner. The fake engine is in child_test.go.
func TestNoContainerStaysWhenTheEngineRefusesTheKill(t *testing.T) {
	folder := t.TempDir()
	container := filepath.Join(folder, "container")
	t.Setenv("FLOW_CHILD", "engine")
	command := func(name string) []string { return []string{os.Args[0], folder, name} }
	spec := ProcessSpec{Argv: command("run"), Dir: folder, StopArgv: command("refuse"),
		KillArgv: command("refuse"), RemoveArgv: command("remove")}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		for _, err := os.Stat(container); err != nil; _, err = os.Stat(container) {
			time.Sleep(5 * time.Millisecond)
		}
		cancel()
	}()
	// Each command of the engine is a new process, and Windows needs more time for its start.
	exit, err := runner{containerLimit: 2 * time.Second}.Run(ctx, spec, filepath.Join(folder, "log"), StopLadder{})
	if err == nil || exit.StoppedBy != "kill" {
		t.Fatalf("got %+v, %v, want a kill and the message of the engine", exit, err)
	}
	if _, err := os.Stat(container); err == nil {
		t.Fatal("the container runs after the end of its client")
	}
}
