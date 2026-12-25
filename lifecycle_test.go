// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"oblikovati.org/api"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wasmaddin"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/hosttest"
	"oblikovati.org/flow/flow/session"
)

const openStarted = `{"type":"command.started","command":"Flow.Open"}`

func newDesk() *hosttest.Desk {
	desk := hosttest.NewDesk()
	desk.AddPart("Pipe", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
	return desk
}

func menuShown(desk *hosttest.Desk) bool { return desk.ContextMenu(session.AddInID, "document") != nil }

func TestAutomationWithoutASession(t *testing.T) {
	flow := newAddIn(io.Discard)
	flow.notify([]byte(openStarted))
	flow.deactivate()
	if _, err := flow.automation("flow.describe", nil); err == nil || !strings.Contains(err.Error(), "flow.describe") || !strings.Contains(err.Error(), "active") {
		t.Errorf("got the error %v, want one that asks for an active add-in", err)
	}
}

func TestActivationHasOneSession(t *testing.T) {
	flow, desk, log := newAddIn(io.Discard), newDesk(), &bytes.Buffer{}
	flow.log = slog.New(slog.NewJSONHandler(log, nil))
	flow.activate(desk)
	first := flow.current
	flow.activate(desk)
	if flow.current != first {
		t.Error("the second activation made a second session")
	}
	flow.notify([]byte(openStarted))
	first.Settle()
	if raw, err := flow.automation("flow.describe", nil); err != nil || !json.Valid(raw) {
		t.Errorf("got %s and the error %v, want JSON", raw, err)
	}
	if _, open := desk.Environment(); !open {
		t.Error("the event did not open the workbench")
	}
	flow.deactivate()
	flow.deactivate()
	if _, open := desk.Environment(); open || menuShown(desk) {
		t.Error("the workbench stays after the deactivation")
	}
	if log.Len() != 0 {
		t.Errorf("got the log %s, want an empty one", log)
	}
}

func TestActivationAfterADeactivation(t *testing.T) {
	flow, desk := newAddIn(io.Discard), newDesk()
	for range 2 {
		flow.activate(desk)
		flow.current.Settle()
		if !menuShown(desk) {
			t.Error("got no menu row after the activation")
		}
		flow.deactivate()
	}
}

func TestLogIsOneJSONObjectForEachLine(t *testing.T) {
	var log bytes.Buffer
	flow := newAddIn(&log)
	flow.activate(newDesk())
	flow.notify([]byte("{"))
	flow.deactivate()
	var line struct{ Level, Msg string }
	if err := json.Unmarshal(log.Bytes(), &line); err != nil || line.Level != "WARN" || line.Msg == "" {
		t.Errorf("got the log %s and the error %v, want one JSON object", &log, err)
	}
}

func TestTickerStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		begin := time.Now()
		ticks, stop := every(time.Second)
		<-ticks
		<-ticks
		if passed := time.Since(begin); passed != 2*time.Second {
			t.Errorf("got 2 ticks after %v, want 2s", passed)
		}
		stop()
		time.Sleep(3 * time.Second)
		if len(ticks) != 0 {
			t.Error("got a tick after the stop")
		}
	})
}

func readManifest(t *testing.T) wire.AddInManifest {
	t.Helper()
	var manifest wire.AddInManifest
	reader := json.NewDecoder(strings.NewReader(manifestText))
	reader.DisallowUnknownFields()
	if err := reader.Decode(&manifest); err != nil {
		t.Fatal(err)
	}
	return manifest
}

func TestManifestNamesTheAddIn(t *testing.T) {
	m := readManifest(t)
	if session.AddInID != "com.oblikovati.flow" || m.ID != session.AddInID || m.DisplayName != "Flow" || m.Version != "0.1.0" || m.License != "GPL-3.0-or-later" {
		t.Errorf("got the manifest %+v", m)
	}
	if want := strings.Join(strings.Split(api.Version, ".")[:2], "."); m.APICompat != want || m.UITier != types.UITierWorkbench {
		t.Errorf("got the API %q and the tier %q, want %q and workbench", m.APICompat, m.UITier, want)
	}
}

// A capability is the first part of the name of a host method. The test does all that the
// user can do, so a new kind of call needs a new capability, and an unused one is an error.
func TestManifestHasOnlyTheUsedCapabilities(t *testing.T) {
	flow, desk := newAddIn(io.Discard), newDesk()
	flow.activate(desk)
	flow.current.Settle()
	desk.FailNext(wire.MethodUIActivateParallelEnvironment, "no answer") // for the message in the status bar
	for _, command := range []string{"Flow.Open", "Flow.Open", "Flow.Finish"} {
		flow.notify([]byte(`{"type":"command.started","command":"` + command + `"}`))
	}
	flow.current.Settle()
	flow.deactivate()
	var used []string
	for _, method := range desk.Calls() {
		group, _, _ := strings.Cut(method, ".")
		used = append(used, group)
	}
	slices.Sort(used)
	if used = slices.Compact(used); !slices.Equal(readManifest(t).Capabilities, used) {
		t.Errorf("the manifest has the capabilities %q, want %q", readManifest(t).Capabilities, used)
	}
}

func TestIconFollowsTheDesignSystem(t *testing.T) {
	icon, err := os.ReadFile(readManifest(t).IconSVG)
	if err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]bool{`viewBox="0 0 32 32"`: true, `version="1.1"`: true, "<text": false, "<image": false, "href": false} {
		if got := bytes.Contains(icon, []byte(text)); got != want {
			t.Errorf("the icon has %q: %v, want %v", text, got, want)
		}
	}
}

// failingLog panics in its first write, so the log of a damaged event fails inside Notify.
type failingLog struct {
	bytes.Buffer
	failed bool
}

func (l *failingLog) Write(p []byte) (int, error) {
	if !l.failed {
		l.failed = true
		panic("study Secret Pump")
	}
	return l.Buffer.Write(p)
}

func TestPanicInNotifyStopsOnlyFlow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		log, desk := &failingLog{}, newDesk()
		flow := newAddIn(log)
		shell := browserAddIn{flow}
		if err := shell.Activate(desk); err != nil {
			t.Fatal(err)
		}
		flow.current.Settle()
		shell.Notify([]byte("{"))
		synctest.Wait()
		if text := desk.StatusText(); text != "Flow stopped after an internal error. Deactivate and activate the add-in." {
			t.Errorf("got the status text %q", text)
		}
		if text := log.String(); !strings.Contains(text, "stack") || strings.Contains(text, "Secret") {
			t.Errorf("got the log %s, want the stack and no text of the user", text)
		}
		flow.deactivate()
		if err := shell.Activate(desk); err != nil {
			t.Fatal(err)
		}
		flow.current.Settle()
		shell.Notify([]byte(openStarted))
		flow.current.Settle()
		if _, open := desk.Environment(); !open {
			t.Error("the workbench does not open after the second activation")
		}
		flow.deactivate()
	})
}

func TestHostileEventsDoNotStopFlow(t *testing.T) {
	flow, desk := newAddIn(io.Discard), newDesk()
	flow.activate(desk)
	flow.current.Settle()
	shell := browserAddIn{flow}
	for _, event := range [][]byte{
		nil, {0xff, 0xfe, 0}, []byte("null"), []byte("[]"), []byte(`{"type":7}`),
		[]byte(strings.Repeat("[", 1<<20)), []byte(strings.Repeat(`{"type":`, 1<<17)),
		[]byte(`{"type":"browser.node","pane":{"a":[1e999]}}`),
	} {
		shell.Notify(event)
	}
	shell.Notify([]byte(openStarted))
	flow.current.Settle()
	if _, open := desk.Environment(); !open {
		t.Error("the workbench does not open after the hostile events")
	}
	flow.deactivate()
}

// The host gives an automation error to a different add-in, so it is an error and no crash.
func TestReplyAfterAPanic(t *testing.T) {
	flow := newAddIn(io.Discard)
	raw, err := flow.reply("automation", func() ([]byte, error) { panic("study Secret Pump") })
	if raw != nil || err == nil || strings.Contains(err.Error(), "Secret") {
		t.Errorf("got %s and the error %v, want only an error without the text of the panic", raw, err)
	}
}

// browserDesk is the desk as the bridge of the browser build gives it. Each call waits for
// the gate.
type browserDesk struct {
	desk *hosttest.Desk
	gate chan struct{}
}

func (b browserDesk) Call(method string, req []byte) ([]byte, bool) {
	<-b.gate
	reply, err := b.desk.Call(method, req)
	if err != nil {
		return []byte(err.Error()), false
	}
	return reply, true
}

func newBrowser(t *testing.T, bridge browserDesk) *wasmaddin.Dispatcher {
	t.Helper()
	browser, err := wasmaddin.NewDispatcher(browserAddIn{newAddIn(io.Discard)}, bridge)
	if err != nil {
		t.Fatal(err)
	}
	return browser
}

func TestBrowserAddIn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bridge := browserDesk{newDesk(), make(chan struct{})}
		close(bridge.gate)
		browser := newBrowser(t, bridge)
		if browser.ID() != session.AddInID || browser.Manifest() != manifestText || !browser.HasAutomation() {
			t.Errorf("got the ID %q and the manifest %q", browser.ID(), browser.Manifest())
		}
		if status := browser.Activate(); status != wasmaddin.StatusOK {
			t.Errorf("got the status %d", status)
		}
		browser.Notify([]byte(openStarted))
		synctest.Wait()
		if _, open := bridge.desk.Environment(); !open {
			t.Error("the event did not open the workbench")
		}
		if raw, err := browser.Automation("flow.describe", nil); err != nil || !json.Valid(raw) {
			t.Errorf("got %s and the error %v, want JSON", raw, err)
		}
		browser.Deactivate()
	})
}

// The browser build holds a lock during Deactivate that each host call needs. A deactivation
// that waits for a call thus never ends. The old session must also not touch the menu of the
// next one.
func TestBrowserDeactivationWaitsForNoCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bridge := browserDesk{newDesk(), make(chan struct{})}
		browser := newBrowser(t, bridge)
		browser.Activate()
		synctest.Wait()
		begin := time.Now()
		browser.Deactivate()
		browser.Activate()
		if waited := time.Since(begin); waited != 0 {
			t.Errorf("the deactivation waited %v, want no wait", waited)
		}
		close(bridge.gate)
		time.Sleep(time.Hour)
		if !menuShown(bridge.desk) {
			t.Error("the second session has no menu row")
		}
		browser.Deactivate()
	})
}
