// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"
)

// StopLadder describes how a cancelled program is stopped: Trigger asks it to
// write its results and end, after Grace comes the end signal or the stop
// command, and after KillAfter the kill. Trigger must return soon. Without a
// trigger, or after an error of it, the end signal follows immediately.
type StopLadder struct {
	Trigger          func() error
	Grace, KillAfter time.Duration
}

// Exit is the end of a program. Code is -1 for a program that did not start or
// that a signal ended. StoppedBy is the step of the stop ladder that ended it:
// "trigger", "signal", "kill", or "" for a program that ended by itself.
type Exit struct {
	Code      int
	StoppedBy string
}

// ErrStillRuns is in the error of a runner that could not end its program or container.
// Start no other program in the same folder then: EndLeftover can end it later.
//
//	stays := errors.Is(err, foamrun.ErrStillRuns)
var ErrStillRuns = errors.New("the program can still run")

// Runner starts one program, writes its complete output to the log file, and
// stops it with the ladder when the context is cancelled. Run returns after the
// end of the program, its children, and its container. An exit code or a stop is
// not an error; an error is a program that did not start, a step that failed, or an
// error of OnStart. ErrStillRuns is in the error when Run returns before the end.
type Runner interface {
	Run(ctx context.Context, spec ProcessSpec, logPath string, ladder StopLadder) (Exit, error)
}

// containerLimit is the time that the engine has to kill or remove a container.
const containerLimit = 10 * time.Second

type runner struct{ containerLimit time.Duration }

func (r runner) Run(ctx context.Context, spec ProcessSpec, logPath string, ladder StopLadder) (Exit, error) {
	notStarted := Exit{Code: -1}
	if err := ctx.Err(); err != nil {
		return notStarted, fmt.Errorf("program %q was not started: %w", spec.Argv, err)
	}
	log, err := os.Create(logPath)
	if err != nil {
		return notStarted, fmt.Errorf("log file of the program %q: %w", spec.Argv, err)
	}
	// After a panic in a hook nobody else closes the file, and Windows then keeps it from a
	// removal. A second close has no effect.
	defer func() { _ = log.Close() }()
	started, err := startLogged(spec, log)
	if err != nil {
		return notStarted, errors.Join(err, log.Close())
	}
	defer started.group.close()
	exit, err := r.supervise(ctx, started, spec, ladder)
	return exit, errors.Join(err, log.Close())
}

// startLogged gives the file itself to the program. With a pipe, a child that
// stays would keep the pipe open and the wait for the program would not end.
func startLogged(spec ProcessSpec, log *os.File) (*program, error) {
	cmd, err := newCommand(spec.Argv)
	if err != nil {
		return nil, err
	}
	cmd.Dir, cmd.Stdout, cmd.Stderr = spec.Dir, log, log
	return startProgram(cmd)
}

// supervise ends the program in a deferred function: a panic in a hook of the caller must
// not leave a program that nobody knows.
func (r runner) supervise(ctx context.Context, p *program, spec ProcessSpec, ladder StopLadder) (exit Exit, fault error) {
	defer func() {
		stays := p.end()
		fault = errors.Join(fault, stays, p.waitFault(), r.removeContainer(p, spec.RemoveArgv))
		exit.Code = p.exitCode()
	}()
	if err := p.report(spec); err != nil {
		return Exit{}, err
	}
	stoppedBy, err := r.await(ctx, p, spec, ladder)
	return Exit{StoppedBy: stoppedBy}, err
}

func (r runner) await(ctx context.Context, p *program, spec ProcessSpec, ladder StopLadder) (string, error) {
	select {
	case <-p.exited:
		return "", nil
	case <-ctx.Done():
		return r.stop(p, spec, ladder)
	}
}

// stop goes through the ladder and names the step that ended the program. After
// the last step supervise kills what still runs.
func (r runner) stop(p *program, spec ProcessSpec, ladder StopLadder) (string, error) {
	if p.hasExited() {
		return "", nil
	}
	ended, triggerErr := p.stopByTrigger(ladder)
	if ended {
		return "trigger", nil
	}
	ended, signalErr := p.stopBySignal(spec.StopArgv, time.Now().Add(ladder.KillAfter))
	if ended {
		return "signal", triggerErr
	}
	return "kill", errors.Join(triggerErr, signalErr, r.killContainer(p, spec.KillArgv))
}

func (p *program) stopByTrigger(ladder StopLadder) (bool, error) {
	if ladder.Trigger == nil {
		return false, nil
	}
	if err := ladder.Trigger(); err != nil {
		return false, fmt.Errorf("stop trigger of the program %q: %w", p.cmd.Args, err)
	}
	return p.endsBefore(time.Now().Add(ladder.Grace)), nil
}

func (p *program) stopBySignal(stopArgv []string, deadline time.Time) (bool, error) {
	if len(stopArgv) == 0 {
		asked, err := p.group.askToEnd()
		return asked && p.endsBefore(deadline), err
	}
	refusal := p.repeatCommand(stopArgv, deadline)
	if p.endsBefore(deadline) {
		return true, nil
	}
	if errors.Is(refusal, context.DeadlineExceeded) {
		return false, nil // a slow stop is no fault: the kill follows
	}
	return false, refusal
}

// killContainer comes before the kill of the client, because the container goes on
// without its client. A native program has no such command.
func (r runner) killContainer(p *program, killArgv []string) error {
	if len(killArgv) == 0 {
		return nil
	}
	deadline := time.Now().Add(r.containerLimit)
	refusal := p.repeatCommand(killArgv, deadline)
	p.endsBefore(deadline)
	return refusal
}

// removeContainer is necessary after each end that is not a success. The client
// can end before its container: by a signal, or with an error of its own when it
// loses the connection to the engine. Its exit code does not show the difference.
func (r runner) removeContainer(p *program, removeArgv []string) error {
	if len(removeArgv) == 0 || p.exitCode() == 0 {
		return nil
	}
	return removeNamed(context.Background(), removeArgv, r.containerLimit)
}
