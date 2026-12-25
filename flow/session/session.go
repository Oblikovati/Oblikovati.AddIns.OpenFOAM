// SPDX-License-Identifier: GPL-3.0-or-later

// Package session has the state of the Flow workbench in one run of the desktop. One
// goroutine owns the state and does one piece of work after the other. The events of the host
// come through a mailbox, so the thread of the host never waits.
package session

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"oblikovati.org/api/client"

	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/hostlink"
)

// AddInID names the add-in in the host. It is also in the manifest of the library.
const AddInID = hostlink.InterestClient

// answerLimit is the time that a shutdown gives the host. It is sufficient for two calls that
// the host cancels after 10 s each.
const answerLimit = 20 * time.Second

// Deps is all that a session needs from outside. Each member is necessary.
type Deps struct {
	Host      client.Caller
	Probe     foamrun.SystemProbe
	Runner    foamrun.Runner
	Window    foamrun.Window
	StoreRoot func() (string, error) // the folder of all cases
	Cores     int                    // the physical cores of the computer
	Log       *slog.Logger
	Every     func(time.Duration) (<-chan time.Time, func()) // a ticker and its stop
}

// Session is the workbench from the activation of the add-in to its deactivation.
type Session struct {
	deps    Deps
	mail    *mailbox
	workers sync.WaitGroup  // each goroutine of the session, but not a call that got no answer
	running context.Context // ends with the start of the shutdown
	stop    context.CancelFunc
	giveUp  context.CancelFunc // no more wait for the host
	bench   *workbench         // only the goroutine of the mailbox uses it
}

// New makes a session that does nothing yet.
//
//	flow := session.New(deps)
func New(d Deps) *Session {
	running, stop := context.WithCancel(context.Background())
	patience, giveUp := context.WithCancel(context.Background())
	link := newLink(hostLine{host: d.Host, open: running, patience: patience})
	return &Session{
		deps: d, mail: newMailbox(), running: running, stop: stop, giveUp: giveUp,
		bench: &workbench{link: link},
	}
}

// Start shows the pane and registers the commands and the environment. It returns at once,
// and the work goes on in a goroutine. Call it one time.
//
//	flow.Start()
func (s *Session) Start() {
	s.workers.Go(s.mail.serve)
	s.mail.post(letter{work: s.register})
}

func (s *Session) register() {
	for _, step := range s.bench.registration() {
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
		s.mail.post(letter{work: work})
	}
}

// Shutdown ends all work and then removes each surface of Flow from the desktop. It waits
// without a limit for the workers, because a solver must not stay. It waits only a limited
// time for the host: the host calls it on the thread that all add-ins share.
//
//	flow.Shutdown()
func (s *Session) Shutdown() {
	s.mail.close()
	s.stop()
	late := time.AfterFunc(answerLimit, s.giveUp)
	s.workers.Wait()
	late.Stop()
	s.giveUp()
	limited, cancel := context.WithTimeout(context.Background(), answerLimit)
	defer cancel()
	s.bench.link = newLink(hostLine{host: s.deps.Host, open: limited, patience: limited})
	if err := s.bench.remove(); err != nil {
		s.deps.Log.Warn("a surface of Flow can stay in the desktop", "error", err)
	}
}

// Settle waits until the session has nothing to do. It is for tests, which thus need no pause.
//
//	flow.Notify(event)
//	flow.Settle()
func (s *Session) Settle() { s.mail.settle() }
