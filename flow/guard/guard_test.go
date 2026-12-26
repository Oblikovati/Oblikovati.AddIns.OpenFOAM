// SPDX-License-Identifier: GPL-3.0-or-later

package guard_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"oblikovati.org/flow/flow/guard"
)

// failWithAName has the text of a user in its panic, as a careless function can have.
func failWithAName() { panic("study Secret Pump") }

func newGuard(log io.Writer) (*guard.Guard, *atomic.Int32) {
	stops := &atomic.Int32{}
	return guard.New(slog.New(slog.NewJSONHandler(log, nil)), func() { stops.Add(1) }), stops
}

func TestPanicIsLoggedWithItsStackAndStopsFlow(t *testing.T) {
	var log bytes.Buffer
	keeper, stops := newGuard(&log)
	fault := keeper.Do("the run", failWithAName)
	if fault == nil || !strings.Contains(fault.Error(), "the run") || strings.Contains(fault.Error(), "Secret") {
		t.Errorf("got the error %v, want one with the task and without the text of the panic", fault)
	}
	var line struct{ Level, Task, Reason, Stack string }
	if err := json.Unmarshal(log.Bytes(), &line); err != nil {
		t.Fatalf("got the log %s: %v", &log, err)
	}
	if line.Level != "ERROR" || line.Task != "the run" || !strings.Contains(line.Stack, "failWithAName") {
		t.Errorf("got the line %+v, want the task and the function that failed", line)
	}
	if strings.Contains(log.String(), "Secret") || stops.Load() != 1 {
		t.Errorf("got the log %s and %d stops, want no text of the user and 1 stop", &log, stops.Load())
	}
}

// The text of a fault of the Go runtime has only numbers and types, and it helps to find it.
func TestReasonOfARuntimeFaultIsLogged(t *testing.T) {
	var log bytes.Buffer
	keeper, _ := newGuard(&log)
	numbers := []int{1, 2, 3}
	if keeper.Do("the run", func() { numbers[len(log.String())+3] = 0 }) == nil || !strings.Contains(log.String(), "index out of range [3] with length 3") {
		t.Errorf("got the log %s, want the reason", &log)
	}
}

func TestWorkWithoutAPanic(t *testing.T) {
	var log bytes.Buffer
	keeper, stops := newGuard(&log)
	if err := keeper.Do("the run", func() {}); err != nil || log.Len() != 0 || stops.Load() != 0 {
		t.Errorf("got the error %v, the log %s, and %d stops, want none", err, &log, stops.Load())
	}
}

func TestEachStartSurvivesAPanic(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keeper, stops := newGuard(io.Discard)
		keeper.Go("a worker", failWithAName)
		keeper.Loose("a call", failWithAName)
		keeper.After(time.Second, "a timer", failWithAName)
		keeper.Wait()
		time.Sleep(2 * time.Second)
		synctest.Wait()
		if stops.Load() != 3 {
			t.Errorf("got %d stops, want 3", stops.Load())
		}
	})
}

func TestWaitIsOnlyForWorkers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keeper, _ := newGuard(io.Discard)
		gate, begin := make(chan struct{}), time.Now()
		keeper.Go("a worker", func() { time.Sleep(time.Second) })
		keeper.Loose("a call", func() { <-gate })
		keeper.Wait()
		if waited := time.Since(begin); waited != time.Second {
			t.Errorf("got a wait of %v, want 1s", waited)
		}
		close(gate)
	})
}

type brokenLog struct{}

func (brokenLog) Write([]byte) (int, error) { panic("disk") }

func TestBrokenLogDoesNotEndTheProcess(t *testing.T) {
	keeper, stops := newGuard(brokenLog{})
	if keeper.Do("the run", failWithAName) == nil || stops.Load() != 1 {
		t.Errorf("got %d stops, want an error and 1 stop", stops.Load())
	}
}

// A caller waits for the end of the work, so the end must come also after a panic.
func TestReportGivesEachEnd(t *testing.T) {
	broken := errors.New("broken pipe")
	for name, c := range map[string]struct {
		work func() error
		want string
	}{
		"success": {func() error { return nil }, "<nil>"},
		"error":   {func() error { return broken }, "broken pipe"},
		"panic":   {func() error { failWithAName(); return nil }, "panic: a value of the type string, expected no panic"},
	} {
		ended := make(chan error, 1)
		guard.Report(c.work, func(err error) { ended <- err })
		if got := fmt.Sprint(<-ended); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
	guard.Report(func() error { return nil }, func(error) { panic("late") })
}

// The engine has no log. Its goroutines give a panic to the goroutine that waits for them.
func TestRelayGivesThePanicToTheCaller(t *testing.T) {
	var log bytes.Buffer
	keeper, _ := newGuard(&log)
	stopped := false
	fault := keeper.Do("the run", func() {
		wait := guard.Relay(func() { stopped = true }, failWithAName)
		wait()
		t.Error("the wait returned, want a panic")
	})
	if fault == nil || !stopped || !strings.Contains(log.String(), "failWithAName") || strings.Contains(log.String(), "Secret") {
		t.Errorf("got the error %v, stopped: %v, and the log %s, want the stack of the goroutine", fault, stopped, &log)
	}
	guard.Relay(func() { t.Error("a stop without a panic") }, func() {})()
}
