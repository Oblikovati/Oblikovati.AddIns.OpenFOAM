// SPDX-License-Identifier: GPL-3.0-or-later

// Package guard keeps a panic of Flow inside Flow. A panic that leaves a goroutine ends the
// desktop, and the user loses the work that is not saved. Each goroutine of the add-in starts
// here, and a test of the package boundary refuses other starts.
package guard

import (
	"fmt"
	"log/slog"
	"runtime"
	"runtime/debug"
	"sync"
	"time"
)

// Guard starts the goroutines of one owner, and stops the owner after a panic.
type Guard struct {
	log     *slog.Logger
	stop    func()
	workers sync.WaitGroup
}

// New makes a guard. It calls stop after each panic, in the goroutine of the panic. The
// function stop must return at once, and it can come more than one time.
//
//	keeper := guard.New(log, session.Fail)
func New(log *slog.Logger, stop func()) *Guard { return &Guard{log: log, stop: stop} }

// Do runs work here. A panic becomes an error with the name of the task.
//
//	err := keeper.Do("notify", func() { flow.Notify(event) })
func (g *Guard) Do(task string, work func()) error {
	found := panicOf(work)
	if found == nil {
		return nil
	}
	g.stop()
	g.report(task, *found)
	return fmt.Errorf("%s: %w, expected no panic", task, *found)
}

// report never fails: also a broken log must not end the desktop.
func (g *Guard) report(task string, found caught) {
	defer func() { _ = recover() }()
	g.log.Error("an internal error stopped Flow", "task", task, "reason", found.reason, "stack", found.stack)
}

// Go starts a worker. Wait waits for it.
//
//	keeper.Go("the owner of the state", mail.serve)
func (g *Guard) Go(task string, work func()) {
	g.workers.Go(func() { _ = g.Do(task, work) })
}

// Wait returns after the end of all workers.
//
//	keeper.Wait()
func (g *Guard) Wait() { g.workers.Wait() }

// Loose starts a goroutine for which Wait does not wait, for example a call that can stay
// without an answer.
//
//	keeper.Loose("a host call", call)
func (g *Guard) Loose(task string, work func()) {
	go func() { _ = g.Do(task, work) }()
}

// After starts the work after a time. Wait does not wait for it.
//
//	timer := keeper.After(20*time.Second, "the end of the patience", giveUp)
func (g *Guard) After(pause time.Duration, task string, work func()) *time.Timer {
	return time.AfterFunc(pause, func() { _ = g.Do(task, work) })
}

// Report starts a goroutine for code that has no guard of its own and whose caller can stop its
// wait. The function ended gets the error of the work, and a panic is also an error. It always
// comes, so nobody waits without an end.
//
//	guard.Report(cmd.Wait, func(err error) { waitErr = err; close(exited) })
func Report(work func() error, ended func(error)) {
	go func() {
		var err error
		defer func() { _ = panicOf(func() { ended(err) }) }()
		if found := panicOf(func() { err = work() }); found != nil {
			err = fmt.Errorf("%w, expected no panic", *found)
		}
	}()
}

// Relay starts a goroutine for code that has no guard of its own. After a panic it calls
// stop, and the function wait gives the panic to the goroutine that waits. A caller must thus
// always wait.
//
//	wait := guard.Relay(stopSolver, watchIterations)
func Relay(stop, work func()) (wait func()) {
	ended := make(chan *caught, 1)
	go relay(stop, work, ended)
	return func() {
		if found := <-ended; found != nil {
			panic(*found)
		}
	}
}

// relay also answers when the work ends its goroutine, because the caller waits.
func relay(stop, work func(), ended chan<- *caught) {
	var found *caught
	defer func() { ended <- found }()
	if found = panicOf(work); found != nil {
		stop()
	}
}

// caught is a panic with the stack of its goroutine.
type caught struct{ reason, stack string }

func (c caught) Error() string { return "panic: " + c.reason }

// panicOf runs work, and gives its panic or nil.
func panicOf(work func()) (found *caught) {
	defer keepPanic(&found)
	work()
	return nil
}

// keepPanic is only for a defer: there the stack still has the function that failed. A stack
// has no texts of the user, only addresses. The text of a panic can have one, so only the text
// of the Go runtime is kept.
func keepPanic(found **caught) {
	switch cause := recover().(type) {
	case nil:
	case caught: // from Relay
		*found = &cause
	case runtime.Error:
		*found = &caught{reason: cause.Error(), stack: string(debug.Stack())}
	default:
		*found = &caught{reason: fmt.Sprintf("a value of the type %T", cause), stack: string(debug.Stack())}
	}
}
