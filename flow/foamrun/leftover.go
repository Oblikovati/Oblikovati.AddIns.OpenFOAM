// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// ErrNoProcess is the answer of ProcessStart for an ID without a running process.
var ErrNoProcess = errors.New("no such process")

// StartedProgram is the identity of a program that runs. It stays valid after a
// crash of the process that started it, so store it as JSON. Process is the first
// process with its children, and Start is its ProcessStart. Engine and Container
// are empty for a native program.
type StartedProgram struct {
	Process   int    `json:"process"`
	Start     string `json:"start"`
	Engine    string `json:"engine,omitempty"`
	Container string `json:"container,omitempty"`
}

// containerName is the form of a name that an engine accepts. It cannot be an option.
var containerName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

// EndLeftover ends a program whose starter is gone, and returns after its end. A
// program that ended before is no error, and a different process that has the same ID
// now is not touched. The error names the program that can still run.
//
// Example: err := foamrun.EndLeftover(ctx, started)
func EndLeftover(ctx context.Context, p StartedProgram) error {
	// The client ends first, so that it cannot start a container after the removal.
	return errors.Join(endLeftoverProcess(p), endLeftoverContainer(ctx, p))
}

func endLeftoverProcess(p StartedProgram) error {
	if p.Process <= 0 {
		return nil
	}
	start, err := ProcessStart(p.Process)
	if errors.Is(err, ErrNoProcess) {
		return refuseChildren(p)
	}
	if err != nil {
		return fmt.Errorf("process %d of an earlier run: %w", p.Process, err)
	}
	if start != p.Start {
		return nil
	}
	group, err := groupOfLeftover(p.Process)
	if err != nil {
		return fmt.Errorf("a program of an earlier run: %w", err)
	}
	defer group.close()
	return group.killAll(p.Process, leftoverLimit)
}

// refuseChildren finds children without their first process. Without its start time
// there is no proof that they belong to the earlier run, so they are only named. After
// a new start of the computer they are different programs.
func refuseChildren(p StartedProgram) error {
	if startedBeforeThisBoot(p.Start) {
		return nil
	}
	if group, stay := orphansOf(p.Process); stay {
		return fmt.Errorf("process %d of an earlier run ended, but %s can still run: expected no process, end them first", p.Process, group)
	}
	return nil
}

func (g processGroup) killAll(process int, limit time.Duration) error {
	for deadline := time.Now().Add(limit); !g.isEmpty(); time.Sleep(groupPoll) {
		if time.Now().After(deadline) {
			return fmt.Errorf("process %d of an earlier run: it or its child runs %v after the kill (%s), expected no process", process, limit, g)
		}
		g.kill()
	}
	return nil
}

// endLeftoverContainer accepts only the bare name of a known engine, and the system
// finds the program in PATH, as for a run. The names come from a file: a path from it
// could start each program that somebody called docker.
func endLeftoverContainer(ctx context.Context, p StartedProgram) error {
	if p.Container == "" && p.Engine == "" {
		return nil
	}
	if !slices.Contains(containerEngines, p.Engine) || !containerName.MatchString(p.Container) {
		return fmt.Errorf("container %q of the engine %q: expected a container name and one of the engines %s", p.Container, p.Engine, strings.Join(containerEngines, ", "))
	}
	if err := removeNamed(ctx, removeArguments(p.Engine, p.Container), containerLimit); err != nil {
		return fmt.Errorf("container %s of an earlier run: %w", p.Container, err)
	}
	return nil
}

// removeNamed runs a removal command. A container that is not there is no error.
func removeNamed(ctx context.Context, removeArgv []string, limit time.Duration) error {
	limited, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	_, err := commandOutput(limited, removeArgv)
	// Podman 3 and old Docker versions refuse to remove an absent container.
	if err == nil || strings.Contains(strings.ToLower(err.Error()), "no such container") {
		return nil
	}
	return fmt.Errorf("%w: its container is not removed: %w", ErrStillRuns, err)
}

// report gives the identity of the program to the hook of the specification. A
// program that has already ended has no start time.
func (p *program) report(spec ProcessSpec) error {
	if spec.OnStart == nil {
		return nil
	}
	start, err := ProcessStart(p.cmd.Process.Pid)
	if err != nil && !errors.Is(err, ErrNoProcess) {
		return fmt.Errorf("start time of the program %q: %w", p.cmd.Args, err)
	}
	return spec.OnStart(StartedProgram{Process: p.cmd.Process.Pid, Start: start, Engine: spec.Engine, Container: spec.Container})
}
