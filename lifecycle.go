// SPDX-License-Identifier: GPL-3.0-or-later

// Command flow is the library of the Oblikovati Flow add-in. The desktop loads it as a shared
// library, and the browser runs it as a WebAssembly module. Both have the same session.
package main

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"oblikovati.org/api/client"

	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/guard"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/session"
)

// addIn has the session between the activation and the deactivation. The host calls its
// methods on one thread that all add-ins share, so only deactivate waits.
type addIn struct {
	log     *slog.Logger
	guard   *guard.Guard // each function that the host calls runs in it
	probe   foamrun.SystemProbe
	mu      sync.Mutex
	current *session.Session // nil while the add-in is not active
	line    *cutLine         // that of the current session
}

func newAddIn(log io.Writer) *addIn {
	a := &addIn{log: newJournal(log), probe: foamrun.NewSystemProbe()}
	a.guard = guard.New(a.log, a.fail)
	return a
}

// fail stops the session after a panic in a function that the host called.
func (a *addIn) fail() {
	if current := a.active(); current != nil {
		current.Fail()
	}
}

// reply runs a function that answers the host. A panic becomes an error.
func (a *addIn) reply(task string, work func() ([]byte, error)) (raw []byte, err error) {
	if fault := a.guard.Do(task, func() { raw, err = work() }); fault != nil {
		return nil, fault
	}
	return raw, err
}

// activate starts a session. A second call before the deactivation has no effect.
func (a *addIn) activate(host client.Caller) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.current != nil {
		return
	}
	a.line = &cutLine{host: host}
	a.current = session.New(a.deps(a.line))
	a.current.Start()
}

func (a *addIn) deps(host client.Caller) session.Deps {
	return session.Deps{
		Host: host, Probe: a.probe, Runner: foamrun.NewRunner(), Window: foamrun.TestedWindow,
		StoreRoot: func() (string, error) { return pipeline.UserStoreRoot(runtime.GOOS, os.Getenv) },
		Cores:     pipeline.PhysicalCores, Log: a.log, Every: every,
	}
}

func every(period time.Duration) (ticks <-chan time.Time, stop func()) {
	ticker := time.NewTicker(period)
	return ticker.C, ticker.Stop
}

// deactivate returns after the end of all work and of each program that the add-in started.
func (a *addIn) deactivate() {
	if ended, _ := a.release(); ended != nil {
		ended.Shutdown()
	}
}

// abandon is the deactivation for a host that does not answer during it. The session cannot
// remove its surfaces then, and it ends in the background.
func (a *addIn) abandon() {
	if ended, line := a.release(); ended != nil {
		line.cut.Store(true)
		a.guard.Loose("the end of the session", ended.Shutdown)
	}
}

func (a *addIn) release() (*session.Session, *cutLine) {
	a.mu.Lock()
	defer a.mu.Unlock()
	ended, line := a.current, a.line
	a.current, a.line = nil, nil
	return ended, line
}

func (a *addIn) active() *session.Session {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.current
}

func (a *addIn) notify(event []byte) {
	if current := a.active(); current != nil {
		current.Notify(event)
	}
}

func (a *addIn) automation(method string, req []byte) ([]byte, error) {
	current := a.active()
	if current == nil {
		return nil, fmt.Errorf("automation method %q: Flow is not active, expected a call after its activation", method)
	}
	return current.Automation(method, req)
}

// cutLine passes calls to the host until it is cut. Without the cut, an abandoned session
// could remove the menu row of the session after it.
type cutLine struct {
	host client.Caller
	cut  atomic.Bool
}

// Call implements client.Caller.
func (l *cutLine) Call(method string, req []byte) ([]byte, error) {
	if l.cut.Load() {
		return nil, fmt.Errorf("%s: the host does not answer this session any more, expected an active add-in", method)
	}
	return l.host.Call(method, req)
}
