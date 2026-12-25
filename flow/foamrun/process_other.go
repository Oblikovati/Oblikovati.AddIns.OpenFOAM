// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !unix && !windows

package foamrun

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
)

// errNeedsDesktop is the answer of each function that needs a process. The build for the
// browser has all other parts of the add-in, and there no program can start.
var errNeedsDesktop = errors.New("A solve needs the desktop")

type refusingRunner struct{}

// NewRunner is the runner of a system without processes, for example a browser. It refuses
// each program.
//
// Example: _, err := foamrun.NewRunner().Run(ctx, spec, "/cases/s1/log.simpleFoam", foamrun.StopLadder{})
func NewRunner() Runner { return refusingRunner{} }

func (refusingRunner) Run(_ context.Context, spec ProcessSpec, _ string, _ StopLadder) (Exit, error) {
	return Exit{Code: -1}, fmt.Errorf("program %q was not started: %w", spec.Argv, errNeedsDesktop)
}

// ProcessStart refuses each ID, because the system has no processes.
//
// Example: _, err := foamrun.ProcessStart(os.Getpid())
func ProcessStart(process int) (string, error) {
	return "", fmt.Errorf("process %d: %w", process, errNeedsDesktop)
}

func startedBeforeThisBoot(string) bool { return false }

// processGroup is always empty.
type processGroup struct{}

func isolate(*exec.Cmd) {}

func groupOf(*os.Process) (processGroup, error) { return processGroup{}, errNeedsDesktop }

func groupOfLeftover(int) (processGroup, error) { return processGroup{}, errNeedsDesktop }

func orphansOf(int) (processGroup, bool) { return processGroup{}, false }

func (processGroup) askToEnd() (bool, error) { return false, nil }

func (processGroup) kill() {}

func (processGroup) isEmpty() bool { return true }

func (processGroup) close() {}

// String names the processes for an error message.
func (processGroup) String() string { return "no process" }
