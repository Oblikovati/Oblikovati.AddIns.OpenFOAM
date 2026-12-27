// SPDX-License-Identifier: GPL-3.0-or-later

// Package session has the state of the Flow workbench in one run of the desktop. One
// goroutine owns the state and does one piece of work after the other. The events of the host
// come through a mailbox, so the thread of the host never waits.
package session

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"

	"oblikovati.org/api/client"

	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/guard"
	"oblikovati.org/flow/flow/hostlink"
	"oblikovati.org/flow/flow/pipeline"
)

// AddInID names the add-in in the host. It is also in the manifest of the library.
const AddInID = hostlink.InterestClient

// answerLimit is the time that a shutdown gives the host. It is sufficient for two calls that
// the host cancels after 10 s each.
const answerLimit = 20 * time.Second

// Deps is all that a session needs from outside. Each member is necessary.
type Deps struct {
	Host            client.Caller
	Probe           foamrun.SystemProbe
	Runner          foamrun.Runner
	Window          foamrun.Window
	StoreRoot       func() (string, error) // the folder of all cases
	Cores           func() int             // the physical cores; it reads files, so only a worker calls it
	AvailableMemory func() (int64, bool)   // optional; nil uses pipeline.AvailableMemoryBytes
	Log             *slog.Logger
	Every           func(time.Duration) (<-chan time.Time, func()) // a ticker and its stop
}

// Session is the workbench from the activation of the add-in to its deactivation.
type Session struct {
	deps     Deps
	mail     *mailbox
	guard    *guard.Guard    // each goroutine of the session starts through it
	failed   atomic.Bool     // an internal error stopped the session
	running  context.Context // ends with the start of the shutdown, or after an internal error
	stop     context.CancelFunc
	patience context.Context // after its end, nobody waits for the host
	giveUp   context.CancelFunc
	studio   *studio                // only the goroutine of the mailbox uses it
	readers  map[string]eventReader // for each type of event
}

// New makes a session that does nothing yet.
//
//	flow := session.New(deps)
func New(d Deps) *Session {
	if d.AvailableMemory == nil {
		d.AvailableMemory = pipeline.AvailableMemoryBytes
	}
	running, stop := context.WithCancel(context.Background())
	patience, giveUp := context.WithCancel(context.Background())
	s := &Session{deps: d, mail: newMailbox(), running: running, stop: stop, patience: patience, giveUp: giveUp}
	s.guard = guard.New(d.Log, s.Fail)
	s.studio = &studio{
		deps: d, mail: s.mail, guard: s.guard, running: running, bench: newWorkbench(s.linkUntil(running, patience)),
		books: map[uint64]*openBook{}, questions: map[string]promptAction{},
	}
	s.readers = s.eventReaders()
	return s
}

func (s *Session) linkUntil(open, patience context.Context) hostlink.Link {
	return newLink(hostLine{host: s.deps.Host, open: open, patience: patience, guard: s.guard})
}

// Start registers the commands, the environment, and the menu row, and shows no surface. It
// returns at once, and the work goes on in a goroutine. Call it one time.
//
//	flow.Start()
func (s *Session) Start() {
	s.guard.Go("the owner of the state", s.mail.serve)
	s.guard.Go("the message about a failure", s.tellFailure)
	s.mail.post(s.register)
}

func (s *Session) register() {
	for _, step := range s.studio.bench.registration() {
		if err := step(); err != nil && s.running.Err() == nil {
			s.deps.Log.Error("a part of Flow is not in the desktop", "error", err)
		}
		if s.running.Err() != nil {
			return
		}
	}
}

// Notify takes an event of the host. It returns at once and never calls the host. It
// reads the text before it returns and keeps no part of it. After the shutdown it does nothing.
//
//	flow.Notify(event)
func (s *Session) Notify(raw []byte) {
	work, err := s.workFor(raw)
	if err != nil {
		s.deps.Log.Warn("an event of the host is damaged", "error", err)
		return
	}
	if work != nil {
		s.mail.post(work)
	}
}

// Fail stops the session after an internal error: the work that runs gets its cancel, and no
// new work starts. The surfaces stay until the shutdown. It returns at once, and the guards
// of the session and of the library call it.
//
//	keeper := guard.New(log, flow.Fail)
func (s *Session) Fail() {
	s.failed.Store(true)
	s.mail.close()
	s.stop()
}

// tellFailure waits for the end of the work. The mailbox is closed after a failure, so its
// goroutine cannot give the message.
func (s *Session) tellFailure() {
	<-s.running.Done()
	if !s.failed.Load() {
		return
	}
	if err := tell(s.linkUntil(s.patience, s.patience), "Flow stopped after an internal error. Deactivate and activate the add-in."); err != nil {
		s.deps.Log.Error("the user did not get a message", "error", err)
	}
}

// Shutdown ends all work and then removes each surface of Flow from the desktop. The ABI asks for
// this wait: "stop the add-in and join its goroutines" (oblikovati_addin.h). The host waits on the
// thread that all add-ins share, but a solver must not stay, so the wait is for the end of each
// worker. Each step has a limit after the cancel:
//
//   - The solver: 30 s to write its result, 15 s after the end signal, and 60 s for the kill of
//     its container and its processes.
//   - The join of the last result of the ranks: 2 min, 15 s, and 60 s.
//   - The other workers go at the same time and need less: a search for programs or a sample at
//     most 75 s, and an answer of the host 20 s.
//   - The surfaces: 20 s for the host.
//
// The sum is 5 min 20 s, when no program obeys. Usually a run ends in some seconds. Only a disk
// that does not answer has no limit, because the system gives none.
//
// TestShutdownEndsAlsoWithoutAnAnswerOfTheSolver measures the sum with the real limits before each
// kill and of the host, and TestKillEndsInAMinute of foamrun adds the limits of the 60 s. Both fail
// when a limit changes. The numbers of the other workers come only from the code.
//
//	flow.Shutdown()
func (s *Session) Shutdown() {
	s.mail.close()
	s.stop()
	late := s.guard.After(answerLimit, "the end of the patience", s.giveUp)
	s.guard.Wait()
	late.Stop()
	s.giveUp()
	limited, cancel := context.WithTimeout(context.Background(), answerLimit)
	defer cancel()
	s.studio.bench.link = s.linkUntil(limited, limited)
	s.saveLastValue()
	if err := errors.Join(s.studio.endOpening(), s.studio.bench.remove()); err != nil {
		s.deps.Log.Warn("a surface of Flow can stay in the desktop", "error", err)
	}
}

// saveLastValue is for a value whose pause did not end before the shutdown. After an internal
// error nobody knows if the studies in the memory are correct, so they stay out of the document.
func (s *Session) saveLastValue() {
	if s.failed.Load() {
		return
	}
	if err := s.studio.flush(); err != nil {
		s.deps.Log.Error(failedSave, "error", err)
	}
}

// Settle waits until the session has nothing to do. It is for tests, which thus need no pause.
//
//	flow.Notify(event)
//	flow.Settle()
func (s *Session) Settle() { s.mail.settle() }
