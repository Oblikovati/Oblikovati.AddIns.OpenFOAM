// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"oblikovati.org/flow/flow/guard"
)

const (
	groupPoll    = 20 * time.Millisecond
	commandPause = 100 * time.Millisecond
	// leftoverLimit is the usual killLimit. Only a process that waits in the
	// kernel, for example for a broken disk, needs more time.
	leftoverLimit = 10 * time.Second
	// pipeLimit is the time that a child of a command can keep its output open.
	pipeLimit = time.Second
)

// program is a started process with all processes that it starts.
type program struct {
	cmd       *exec.Cmd
	group     processGroup
	exited    chan struct{} // closed when the first process has ended
	waitErr   error         // valid after exited
	killLimit time.Duration // the time that killed processes have to disappear
}

func startProgram(cmd *exec.Cmd) (*program, error) {
	isolate(cmd)
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("program %q did not start: %w", cmd.Args, err)
	}
	group, err := groupOf(cmd.Process)
	if err != nil {
		return nil, errors.Join(err, cmd.Process.Kill(), exitFault(cmd.Wait()))
	}
	p := &program{cmd: cmd, group: group, exited: make(chan struct{}), killLimit: leftoverLimit}
	p.watch(cmd.Wait)
	return p, nil
}

// watch closes exited after the wait, also after a panic of it: a run waits for exited, and the
// error of the panic then ends this run.
func (p *program) watch(wait func() error) {
	guard.Report(wait, func(err error) {
		p.waitErr = exitFault(err)
		close(p.exited)
	})
}

// exitFault removes the error for an exit code, which is a result and no fault.
func exitFault(err error) error {
	var code *exec.ExitError
	if errors.As(err, &code) {
		return nil
	}
	return err
}

func (p *program) hasExited() bool {
	select {
	case <-p.exited:
		return true
	default:
		return false
	}
}

// endsBefore waits for the end of the program and of all its children.
func (p *program) endsBefore(deadline time.Time) bool {
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case <-p.exited:
	case <-timer.C:
	}
	for !p.hasExited() || !p.group.isEmpty() {
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(groupPoll)
	}
	return true
}

// end kills each process that still runs, and returns after the end of them. It
// is necessary also after a usual exit, because a child can stay. The error names
// the processes that the kill did not end.
func (p *program) end() error {
	for deadline := time.Now().Add(p.killLimit); !p.hasExited() || !p.group.isEmpty(); time.Sleep(groupPoll) {
		if time.Now().After(deadline) {
			return fmt.Errorf("%w: program %q, process %d: it or its child runs %v after the kill (%s), expected no process",
				ErrStillRuns, p.cmd.Args, p.cmd.Process.Pid, p.killLimit, p.group)
		}
		p.group.kill()
	}
	return nil
}

// exitCode is -1 after a signal, and also for a program that the kill did not end.
func (p *program) exitCode() int {
	if !p.hasExited() {
		return -1
	}
	return p.cmd.ProcessState.ExitCode()
}

// waitFault is the error of the wait, which only a program that ended has.
func (p *program) waitFault() error {
	if !p.hasExited() {
		return nil
	}
	return p.waitErr
}

// repeatCommand runs a command of the container engine until the engine accepts
// it or the program ends. The first attempts can fail: the engine does not know
// the container while its client makes it. The error is the last refusal.
func (p *program) repeatCommand(argv []string, deadline time.Time) error {
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	var refusal error
	for !p.hasExited() {
		_, err := commandOutput(ctx, argv)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil && refusal != nil {
			return refusal
		}
		if ctx.Err() != nil {
			return err
		}
		refusal = err
		p.endsBefore(time.Now().Add(commandPause))
	}
	return nil
}

// commandOutput runs a short command and gives its standard output. A cancel of
// the context kills the command with all its children.
func commandOutput(ctx context.Context, argv []string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("command %q was not started: %w", argv, err)
	}
	cmd, err := newCommand(argv)
	if err != nil {
		return nil, err
	}
	var output, message bytes.Buffer
	cmd.Stdout, cmd.Stderr, cmd.WaitDelay = &output, &message, pipeLimit
	p, err := startProgram(cmd)
	if err != nil {
		return nil, err
	}
	defer p.group.close()
	if err := p.finish(ctx); err != nil {
		return nil, p.commandFault(err, &message)
	}
	return output.Bytes(), nil
}

// commandFault adds the message of the command. A command that the kill did not
// end still writes to the buffer, so its message cannot be read.
func (p *program) commandFault(err error, message *bytes.Buffer) error {
	if !p.hasExited() {
		return err
	}
	return fmt.Errorf("command %q: %w: %s", p.cmd.Args, err, bytes.TrimSpace(message.Bytes()))
}

// newCommand refuses an empty argument list, for which os/exec has no message.
func newCommand(argv []string) (*exec.Cmd, error) {
	if len(argv) == 0 {
		return nil, fmt.Errorf("argument list %q: expected a program and its arguments", argv)
	}
	return exec.Command(argv[0], argv[1:]...), nil
}

// finish waits for the end of a command, and an exit code above 0 is an error. commandFault puts
// the name of the program before it.
func (p *program) finish(ctx context.Context) error {
	var cancelled error
	select {
	case <-p.exited:
	case <-ctx.Done():
		cancelled = ctx.Err()
	}
	stays := p.end()
	if err := errors.Join(cancelled, stays, p.waitFault()); err != nil {
		return err
	}
	if !p.cmd.ProcessState.Success() {
		return fmt.Errorf("it ended with %s, expected the exit code 0", p.cmd.ProcessState)
	}
	return nil
}
