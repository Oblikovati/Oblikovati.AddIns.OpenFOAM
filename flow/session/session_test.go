// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"encoding/json"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/hosttest"
)

const openStarted = `{"type":"command.started","command":"Flow.Open"}`

// The time in these tests is that of synctest: it goes on only when each goroutine waits.
// A call of the host on the thread of the test would thus wait without an end.
func TestNotifyNeverCallsTheHostOnItsThread(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := deskWithAPart()
		host := gatedHost{Caller: desk, gate: make(chan struct{})}
		flow, _ := newSession(host, &computer{})
		begin := time.Now()
		flow.Start()
		for range 1000 {
			flow.Notify([]byte(openStarted))
		}
		if waited := time.Since(begin); waited != 0 || len(desk.Calls()) != 0 {
			t.Errorf("Start and Notify waited %v and made the calls %q, want no wait and no call", waited, desk.Calls())
		}
		close(host.gate)
		flow.Settle()
		if _, active := desk.Environment(); !active {
			t.Error("the workbench is not open after the host answered")
		}
		flow.Shutdown()
	})
}

func TestShutdownRemovesEachSurface(t *testing.T) {
	b := newBench(t)
	b.command("Flow.Open")
	b.drawResult()
	b.flow.Shutdown()
	b.expectOpen(false)
	b.expectResult(false)
	_, pane := b.desk.Pane("flow.tree")
	_, window := b.desk.Window("flow.inspector")
	if menu := b.desk.ContextMenu("com.oblikovati.flow", "document"); pane || window || menu != nil {
		t.Errorf("got a pane: %v, a window: %v, and the menu rows %v after the shutdown, want none", pane, window, menu)
	}
	from := len(b.desk.Calls())
	b.flow.Notify([]byte(openStarted))
	b.flow.Settle()
	if got := b.desk.Calls()[from:]; len(got) != 0 {
		t.Errorf("got the calls %q after the shutdown, want none", got)
	}
	b.expectQuietLog()
}

// A menu row that the host makes during the shutdown must not stay.
func TestShutdownWaitsForTheStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := hosttest.NewDesk()
		host := gatedHost{desk, wire.MethodUISetContextMenu, make(chan struct{})}
		flow, _ := newSession(host, &computer{})
		flow.Start()
		synctest.Wait()
		ended := make(chan struct{})
		go func() { flow.Shutdown(); close(ended) }()
		synctest.Wait()
		select {
		case <-ended:
			t.Error("the shutdown ended before the call of the start")
		default:
		}
		close(host.gate)
		<-ended
		if desk.ContextMenu("com.oblikovati.flow", "document") != nil || count(desk.Calls(), wire.MethodUISetContextMenu) != 2 {
			t.Errorf("got a menu row after the shutdown, and the calls %q", desk.Calls())
		}
	})
}

func TestShutdownEndsWithAHostThatDoesNotAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		host := gatedHost{hosttest.NewDesk(), "ui.", make(chan struct{})}
		flow, log := newSession(host, &computer{})
		flow.Start()
		synctest.Wait()
		begin := time.Now()
		flow.Shutdown()
		if waited := time.Since(begin); waited > time.Minute {
			t.Errorf("the shutdown waited %v, want less than a minute", waited)
		}
		if !strings.Contains(log.String(), "no answer") {
			t.Errorf("got the log %s, want a line about the surfaces that stay", log)
		}
		close(host.gate) // the end of the test needs the end of each goroutine
	})
}

func TestShutdownEndsWithAHostThatCancelsEachCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		flow, _ := newSession(cancellingHost{}, &computer{})
		flow.Start()
		synctest.Wait()
		begin := time.Now()
		flow.Shutdown()
		if waited := time.Since(begin); waited > time.Minute {
			t.Errorf("the shutdown waited %v, want less than a minute", waited)
		}
	})
}

func TestStartRepeatsACancelledCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := hosttest.NewDesk()
		desk.FailNext(wire.MethodUISetContextMenu, "request was cancelled before execution")
		b := startOn(t, desk)
		if desk.ContextMenu("com.oblikovati.flow", "document") == nil {
			t.Error("got no menu row after a cancelled call")
		}
		b.expectQuietLog()
		b.flow.Shutdown()
	})
}

func TestShutdownWithoutAStart(t *testing.T) {
	desk := hosttest.NewDesk()
	flow, _ := newSession(desk, &computer{})
	flow.Shutdown()
	if got := desk.Calls(); len(got) != 0 {
		t.Errorf("got the calls %q, want none", got)
	}
}

func TestDescribe(t *testing.T) {
	flow, _ := newSession(hosttest.NewDesk(), &computer{})
	raw, err := flow.Automation("flow.describe", nil)
	if want := `{"id":"com.oblikovati.flow","methods":[{"name":"flow.describe","format":1}]}`; err != nil || string(raw) != want || !json.Valid(raw) {
		t.Errorf("got %s and the error %v, want %s", raw, err, want)
	}
	if _, err := flow.Automation("flow.run", []byte("{}")); err == nil || !strings.Contains(err.Error(), "flow.run") || !strings.Contains(err.Error(), "flow.describe") {
		t.Errorf("got the error %v, want the wrong method and the known one", err)
	}
}
