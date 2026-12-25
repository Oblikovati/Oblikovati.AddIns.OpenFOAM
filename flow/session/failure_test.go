// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"
	"testing/synctest"

	"oblikovati.org/api/client"

	"oblikovati.org/flow/flow/hosttest"
)

const failureText = "Flow stopped after an internal error. Deactivate and activate the add-in."

// noPrograms is a computer without OpenFOAM.
type noPrograms struct{}

func (noPrograms) Env(string) string               { return "" }
func (noPrograms) Glob(string) []string            { return nil }
func (noPrograms) ReadFile(string) ([]byte, error) { return nil, os.ErrNotExist }
func (noPrograms) Output(context.Context, ...string) ([]byte, error) {
	return nil, errors.New("no program")
}

func startedOn(host client.Caller, log *bytes.Buffer) *Session {
	flow := New(Deps{Host: host, Probe: noPrograms{}, StoreRoot: func() (string, error) { return "", errors.New("no store") }, Log: slog.New(slog.NewJSONHandler(log, nil))})
	flow.Start()
	flow.Settle()
	return flow
}

func TestSessionStopsAfterAPanic(t *testing.T) {
	for name, fail := range map[string]func(s *Session){
		"owner":  func(s *Session) { s.mail.post(func() { panic("study Secret Pump") }) },
		"worker": func(s *Session) { s.guard.Go("a run", func() { panic("study Secret Pump") }) },
		"shell":  func(s *Session) { s.Fail() },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { failAndStartAgain(t, fail) })
		})
	}
}

func failAndStartAgain(t *testing.T, fail func(*Session)) {
	desk, log := hosttest.NewDesk(), &bytes.Buffer{}
	flow := startedOn(desk, log)
	solverEnded := false
	flow.guard.Go("a solver", func() { <-flow.running.Done(); solverEnded = true })
	fail(flow)
	synctest.Wait()
	if desk.StatusText() != failureText || !solverEnded {
		t.Errorf("got the status text %q and the end of the solver: %v, want %q and true", desk.StatusText(), solverEnded, failureText)
	}
	from := len(desk.Calls())
	flow.Notify([]byte(`{"type":"command.started","command":"Flow.Open"}`))
	flow.Settle()
	if got := desk.Calls()[from:]; len(got) != 0 {
		t.Errorf("the stopped session made the calls %q", got)
	}
	flow.Shutdown()
	if desk.ContextMenu(AddInID, menuKind) != nil || strings.Contains(log.String(), "Secret") {
		t.Errorf("a surface stays after the shutdown, or the log has a text of the user: %s", log)
	}
	next := startedOn(desk, log)
	if desk.ContextMenu(AddInID, menuKind) == nil {
		t.Error("the next session did not start")
	}
	next.Shutdown()
}

// brokenHost fails inside the call, as wrong code in the shell can do.
type brokenHost struct{}

func (brokenHost) Call(string, []byte) ([]byte, error) { panic("no memory") }

func TestPanicInAHostCallGivesAnError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var log bytes.Buffer
		flow := startedOn(brokenHost{}, &log)
		synctest.Wait()
		flow.Shutdown()
		synctest.Wait() // the shutdown does not wait for the log of the broken call
		if flow.running.Err() == nil || !strings.Contains(log.String(), "internal error") {
			t.Errorf("got the log %s, want the panic", &log)
		}
	})
}
