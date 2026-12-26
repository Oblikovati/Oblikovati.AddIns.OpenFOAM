// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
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
	"oblikovati.org/flow/flow/hostlink"
	"oblikovati.org/flow/flow/hosttest"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/session"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

// noMethods is the answer to automation.describe. The client of the API refuses null for the list.
const noMethods = `{"methods":[]}`

const openStarted = `{"type":"command.started","command":"Flow.Open"}`

func newDesk() *hosttest.Desk {
	desk := hosttest.NewDesk()
	desk.AddPart("Pipe", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
	return desk
}

// emptyComputer has no OpenFOAM. A test must not look at the computer that it runs on.
type emptyComputer struct{}

func (emptyComputer) Env(string) string               { return "" }
func (emptyComputer) Glob(string) []string            { return nil }
func (emptyComputer) ReadFile(string) ([]byte, error) { return nil, os.ErrNotExist }
func (emptyComputer) Output(context.Context, ...string) ([]byte, error) {
	return nil, errors.New("no program")
}

func quietAddIn(log io.Writer) *addIn {
	flow := newAddIn(log)
	flow.probe = emptyComputer{}
	return flow
}

func menuShown(desk *hosttest.Desk) bool { return desk.ContextMenu(session.AddInID, "document") != nil }

func TestAutomationWithoutASession(t *testing.T) {
	flow := quietAddIn(io.Discard)
	flow.notify([]byte(openStarted))
	flow.deactivate()
	if _, err := flow.automation(wire.AutomationDescribe, nil); err == nil || !strings.Contains(err.Error(), wire.AutomationDescribe) || !strings.Contains(err.Error(), "active") {
		t.Errorf("got the error %v, want one that asks for an active add-in", err)
	}
}

// The session of an add-in that was active must not answer after its end.
func TestAutomationAfterADeactivation(t *testing.T) {
	flow := quietAddIn(io.Discard)
	flow.activate(newDesk())
	flow.current.Settle()
	flow.deactivate()
	raw, err := flow.automation(wire.AutomationDescribe, nil)
	if raw != nil || err == nil || !strings.Contains(err.Error(), "not active") {
		t.Errorf("got %s and the error %v, want only an error that asks for an active add-in", raw, err)
	}
}

func TestActivationHasOneSession(t *testing.T) {
	flow, desk, log := quietAddIn(io.Discard), newDesk(), &bytes.Buffer{}
	flow.log = slog.New(slog.NewJSONHandler(log, nil))
	flow.activate(desk)
	first := flow.current
	flow.activate(desk)
	if flow.current != first {
		t.Error("the second activation made a second session")
	}
	flow.notify([]byte(openStarted))
	first.Settle()
	if raw, err := flow.automation(wire.AutomationDescribe, nil); err != nil || string(raw) != noMethods {
		t.Errorf("got %s and the error %v, want %s", raw, err, noMethods)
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
	flow, desk := quietAddIn(io.Discard), newDesk()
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
	flow := quietAddIn(&log)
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
	if session.AddInID != "com.oblikovati.flow" || m.ID != session.AddInID || m.DisplayName != "Flow" || m.License != "GPL-3.0-or-later" {
		t.Errorf("got the manifest %+v", m)
	}
	// Each release has a new number, which the pipeline sets (ADR-0017).
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(m.Version) {
		t.Errorf("got the version %q, want the form MAJOR.MINOR.PATCH", m.Version)
	}
	if want := strings.Join(strings.Split(api.Version, ".")[:2], "."); m.APICompat != want || m.UITier != types.UITierWorkbench {
		t.Errorf("got the API %q and the tier %q, want %q and workbench", m.APICompat, m.UITier, want)
	}
}

// A capability is the first part of the name of a host method. The test does all that the
// user can do, so a new kind of call needs a new capability, and an unused one is an error.
func TestManifestHasOnlyTheUsedCapabilities(t *testing.T) {
	for _, name := range []string{"HOME", "XDG_DATA_HOME", "LOCALAPPDATA"} {
		t.Setenv(name, t.TempDir())
	}
	flow, desk := quietAddIn(io.Discard), newDesk()
	desk.AddSolid(1, flowtest.FluidCylinder(0.010, 0.050, 16)) // for the choice of a body
	flow.activate(desk)
	flow.current.Settle()
	desk.FailNext(wire.MethodUIActivateParallelEnvironment, "no answer") // for the message in the status bar
	for _, command := range []string{"Flow.Open", "Flow.Open", "Flow.NewStudy", "Flow.AddInlet", "Flow.AddOutlet"} {
		flow.run(command)
	}
	makeResults(t, storedStudy(t, desk).ID)
	flow.run("Flow.DeleteStudy")
	flow.run("Flow.Finish")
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

func (a *addIn) run(command string) {
	a.notify([]byte(`{"type":"command.started","command":"` + command + `"}`))
	a.current.Settle()
}

// storedStudy gives the last study in the document in front.
func storedStudy(t *testing.T, desk *hosttest.Desk) study.Study {
	t.Helper()
	link := hostlink.New(desk)
	document, _, err := link.ActiveDocument()
	if err != nil {
		t.Fatal(err)
	}
	raw, _, err := link.LoadBook(document.ID)
	if err != nil {
		t.Fatal(err)
	}
	book, err := studybook.Decode(raw)
	if err != nil || len(book.Entries) == 0 {
		t.Fatalf("got the studies %q and the error %v, want one or more", raw, err)
	}
	return book.Entries[len(book.Entries)-1].Study
}

func makeResults(t *testing.T, studyID string) {
	t.Helper()
	root, err := pipeline.UserStoreRoot(runtime.GOOS, os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, studyID), 0o700); err != nil {
		t.Fatal(err)
	}
}

// The host can repeat the request in an error, not always in quotes, and the request has the
// studies of the user. The user sees the reason in the status bar.
func TestFailedSaveKeepsTheStudyOutOfTheLog(t *testing.T) {
	var log bytes.Buffer
	flow, desk := quietAddIn(&log), newDesk()
	flow.activate(desk)
	flow.run("Flow.NewStudy")
	secret := storedStudy(t, desk)
	reason := fmt.Sprintf("the label %s of 42 mm is not valid, expected an object, got {name: %q}", secret.Name, secret.Name)
	desk.FailNext(wire.MethodDocumentsAddInterest, reason)
	flow.run("Flow.NewStudy")
	if text := desk.StatusText(); !strings.Contains(text, reason) {
		t.Errorf("got the status text %q, want the reason of the host", text)
	}
	flow.deactivate()
	if text := log.String(); !strings.Contains(text, wire.MethodDocumentsAddInterest) || strings.Contains(text, secret.Name) || strings.Contains(text, secret.ID) || strings.Contains(text, "42 mm") {
		t.Errorf("got the log %s, want the method without the study", text)
	}
}

func TestIconFollowsTheDesignSystem(t *testing.T) {
	icon, err := os.ReadFile(readManifest(t).IconSVG)
	if err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]bool{`viewBox="0 0 32 32"`: true, `version="1.1"`: true, `role="img"`: true, "<text": false, "<image": false, "href": false} {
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
		flow := quietAddIn(log)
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
	flow, desk := quietAddIn(io.Discard), newDesk()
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
	flow := quietAddIn(io.Discard)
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
	browser, err := wasmaddin.NewDispatcher(browserAddIn{quietAddIn(io.Discard)}, bridge)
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
		if raw, err := browser.Automation(wire.AutomationDescribe, nil); err != nil || string(raw) != noMethods {
			t.Errorf("got %s and the error %v, want %s", raw, err, noMethods)
		}
		browser.Deactivate()
		if raw, err := browser.Automation(wire.AutomationDescribe, nil); err == nil {
			t.Errorf("got %s after the deactivation, want an error", raw)
		}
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
