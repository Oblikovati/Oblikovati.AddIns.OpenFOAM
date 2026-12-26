// SPDX-License-Identifier: GPL-3.0-or-later

//go:build live && linux

// Package livetest drives the real desktop with the library of Flow in it. Each test has its own
// desktop. AGENTS.md gives the command.
package livetest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"oblikovati.org/api/client"
	"oblikovati.org/api/wire"
)

const (
	flowLibrary = "../build/oblikovati-flow.so" // from make build
	addInID     = "com.oblikovati.flow"

	startLimit  = 60 * time.Second // for the window and then for Flow in it
	lookAgain   = 50 * time.Millisecond
	inputPause  = 300 * time.Millisecond // the window handles an input in one of its next frames
	addressMark = "OBK_AUTOMATION_ADDR="

	// lateEvent is not a fault of Flow. During a deactivation, Flow leaves its environment. The
	// host queues the event of this change while the add-in still counts as active, and it
	// delivers the event after the deactivation (addin_bridge.rs, commit 2c4865d44).
	lateEvent = `oblikovati: Add-in event: add-in "com.oblikovati.flow" ObkAddInNotify in state Inactive: expected Active`
)

// MouseButton is a button by its number in X11.
type MouseButton int

// The buttons that the tests use.
const (
	LeftButton  MouseButton = 1
	RightButton MouseButton = 3
	WheelDown   MouseButton = 5
)

// Desktop is a running desktop with Flow as its only add-in.
type Desktop struct {
	t        *testing.T
	folder   string // of this desktop: settings, add-ins, cases, documents
	pictures string
	process  *exec.Cmd     // nil after Kill
	ended    chan struct{} // closed when the process has ended
	line     *automation   // nil after Kill
	window   string        // the X11 ID, or "" before the first input
	saves    int
}

// Open starts FLOW_DESKTOP and waits until Flow is ready in it. The desktop ends with the test,
// and the test fails if Flow logged an error.
//
//	d := livetest.Open(t)
func Open(t *testing.T) *Desktop {
	t.Helper()
	d := &Desktop{t: t, folder: t.TempDir(), pictures: absolutePath(t, "FLOW_LIVE_OUT")}
	if d.pictures == "" {
		d.pictures = t.TempDir()
	}
	d.installFlow()
	t.Cleanup(d.end)
	d.Start()
	return d
}

// Start is for a desktop that Kill has ended. The settings, the case store, and the documents of
// the test are still there.
//
//	d.Kill()
//	d.Start()
func (d *Desktop) Start() {
	d.t.Helper()
	program := absolutePath(d.t, "FLOW_DESKTOP")
	if program == "" {
		d.t.Fatal("FLOW_DESKTOP is empty, expected the desktop program: make test-live FLOW_DESKTOP=<program> FLOW_RUNTIME=\"<label>\"")
	}
	d.launch(program)
	d.WaitFor("the address of the desktop", startLimit, func() bool { return d.address() != "" })
	line, err := connect(d.address())
	d.check("open the automation", err)
	d.line, d.window = line, ""
	d.WaitFor("the start of Flow", startLimit, d.hasEnvironment)
}

func absolutePath(t *testing.T, variable string) string {
	t.Helper()
	path := os.Getenv(variable)
	if path != "" && !filepath.IsAbs(path) {
		t.Fatalf("%s is %q, expected an absolute path", variable, path)
	}
	return path
}

// installFlow copies the library, so a new build during the test does not change it.
func (d *Desktop) installFlow() {
	d.t.Helper()
	library, err := os.ReadFile(flowLibrary)
	d.check("read the library of Flow", err)
	d.check("make the add-in folder", os.Mkdir(d.path("addins"), 0o700))
	d.check("copy the library of Flow", os.WriteFile(d.path("addins", filepath.Base(flowLibrary)), library, 0o600))
}

func (d *Desktop) path(names ...string) string {
	return filepath.Join(append([]string{d.folder}, names...)...)
}

func (d *Desktop) launch(program string) {
	d.t.Helper()
	process, ended := exec.Command(program, "--automation-listen", "127.0.0.1:0"), make(chan struct{})
	process.Env = d.environment()
	process.Stdout, process.Stderr = d.create("stdout"), d.create("stderr")
	// No cleanup runs after the time limit of go test or a kill, so the kernel ends the desktop.
	process.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	d.check("start FLOW_DESKTOP", process.Start())
	d.process, d.ended = process, ended
	go func() {
		_ = process.Wait() // the end after a kill is always an error
		close(ended)
	}()
}

// create makes an output file for the desktop. A file needs no reader, unlike a pipe.
func (d *Desktop) create(name string) *os.File {
	d.t.Helper()
	file, err := os.Create(d.path(name))
	d.check("make the file for "+name, err)
	d.t.Cleanup(func() { _ = file.Close() })
	return file
}

// environment keeps all files of the desktop in the folder of the test. XDG_DATA_HOME has the
// case store of Flow (ADR-0011).
func (d *Desktop) environment() []string {
	// With Wayland the window gets no input from xdotool.
	kept := slices.DeleteFunc(os.Environ(), func(entry string) bool { return strings.HasPrefix(entry, "WAYLAND_DISPLAY=") })
	return append(kept,
		"OBK_CONFIG_DIR="+d.path("settings"), "OBK_ADDINS_DIR="+d.path("addins"),
		"XDG_DATA_HOME="+d.path("data"), "XDG_CACHE_HOME="+d.path("cache"),
		// The result of the check would go to the status bar at any time.
		"OBLIKOVATI_DISABLE_AUTO_UPDATE=1")
}

// address is empty until the desktop has written the complete line.
func (d *Desktop) address() string {
	for line := range strings.Lines(d.text("stdout")) {
		if address, found := strings.CutPrefix(line, addressMark); found && strings.HasSuffix(line, "\n") {
			return strings.TrimSpace(address)
		}
	}
	return ""
}

func (d *Desktop) text(file string) string {
	raw, err := os.ReadFile(d.path(file))
	if err != nil {
		d.t.Errorf("read the %s of the desktop: %v", file, err)
	}
	return string(raw)
}

// hasEnvironment is true after the last step of the start of Flow.
func (d *Desktop) hasEnvironment() bool {
	listed, err := d.Client().Ribbon().Environments()
	d.check("list the environments", err)
	return slices.ContainsFunc(listed.Environments, func(e wire.EnvironmentInfo) bool { return e.ID == addInID+".workbench" })
}

// end deactivates Flow first, because Flow then ends the programs that it started.
func (d *Desktop) end() {
	if d.line != nil {
		if _, err := d.Client().AddIns().Deactivate(addInID); err != nil {
			d.t.Errorf("deactivate Flow: %v", err)
		}
	}
	if d.process != nil {
		d.Kill()
	}
}

// Kill ends the desktop as a crash does: Flow gets no deactivation, and its programs go on. The
// messages of this desktop go to the test.
//
//	d.Kill()
func (d *Desktop) Kill() {
	_ = d.process.Process.Kill() // an error means that it ended before
	<-d.ended
	if d.line != nil {
		_ = d.line.conn.Close()
	}
	d.process, d.line = nil, nil
	messages := d.text("stderr")
	for _, fault := range faultLines(messages) {
		d.t.Errorf("the desktop wrote a fault: %s", fault)
	}
	if d.t.Failed() {
		d.t.Logf("the messages of the desktop:\n%s", messages)
	}
}

// faultLines gives the errors that Flow logged and the events that Flow did not get.
func faultLines(messages string) []string {
	var faults []string
	for line := range strings.Lines(messages) {
		line = strings.TrimSpace(line)
		refused := strings.Contains(line, "expected Active") && line != lateEvent
		if refused || strings.Contains(line, `"level":"ERROR"`) {
			faults = append(faults, line)
		}
	}
	return faults
}

// check stops the test after an error.
func (d *Desktop) check(task string, err error) {
	d.t.Helper()
	if err != nil {
		d.t.Fatalf("%s: %v", task, err)
	}
}

// Client gives the typed client of the desktop.
//
//	bodies, err := d.Client().Body().List()
func (d *Desktop) Client() *client.Client { return client.New(d.line) }

// WaitFor asks again and again until ready gives true. The test stops when the limit is over or
// the desktop has ended.
//
//	d.WaitFor("the end of the solve", 5*time.Minute, func() bool { return solved(d) })
func (d *Desktop) WaitFor(what string, limit time.Duration, ready func() bool) {
	d.t.Helper()
	for end := time.Now().Add(limit); !ready(); {
		if time.Now().After(end) {
			d.t.Fatalf("%s did not come in %v", what, limit)
		}
		select {
		case <-d.ended:
			d.t.Fatalf("the desktop ended before %s: %v", what, d.process.ProcessState)
		case <-time.After(lookAgain):
		}
	}
}

// Picture writes the window to FLOW_LIVE_OUT/<test>/<name>.png. The first capture can show the
// frame before the last change, so there are two.
//
//	d.Picture("workbench")
func (d *Desktop) Picture(name string) {
	d.t.Helper()
	folder := filepath.Join(d.pictures, d.t.Name())
	d.check("make the picture folder", os.MkdirAll(folder, 0o755))
	for range 2 {
		_, err := d.Client().View().CaptureWindow(wire.CaptureWindowArgs{Path: filepath.Join(folder, name+".png")})
		d.check("take the picture "+name, err)
	}
}

// Click clicks with the left button through the API. The place is in pixels of the window. Use
// it for the 3D view, and Mouse for the panels.
//
//	d.Click(720, 450)
func (d *Desktop) Click(x, y float64) {
	d.t.Helper()
	_, err := d.Client().View().Click(wire.ClickViewportArgs{X: x, Y: y})
	d.check(fmt.Sprintf("click at %v, %v", x, y), err)
}

// Mouse moves the real pointer to a place in the window, in pixels, and clicks.
//
//	d.Mouse(41, 189, livetest.RightButton)
func (d *Desktop) Mouse(x, y int, button MouseButton) {
	d.t.Helper()
	d.focus()
	d.xdotool("mousemove", "--window", d.window, strconv.Itoa(x), strconv.Itoa(y))
	d.xdotool("click", strconv.Itoa(int(button)))
}

// Type presses the keys of a text. A click must select the text box first.
//
//	d.Type("2.5")
func (d *Desktop) Type(text string) {
	d.t.Helper()
	d.focus()
	d.xdotool("type", "--", text)
}

// focus finds the window one time. It refuses a second desktop on the same display, because the
// input could go to the work of a person.
func (d *Desktop) focus() {
	d.t.Helper()
	if d.window != "" {
		return
	}
	found := strings.Fields(d.xdotool("search", "--onlyvisible", "--name", "Oblikovati"))
	if len(found) != 1 {
		d.t.Fatalf("got the windows %q with the name Oblikovati, expected 1: use a display of its own", found)
	}
	d.window = found[0]
	d.xdotool("windowfocus", d.window)
}

func (d *Desktop) xdotool(arguments ...string) string {
	d.t.Helper()
	output, err := exec.Command("xdotool", arguments...).CombinedOutput()
	if err != nil {
		d.t.Fatalf("xdotool %q: %v: %s", arguments, err, output)
	}
	time.Sleep(inputPause)
	return string(output)
}

// SaveCloseOpen saves the active document to a new file, closes it, and opens the file. It gives
// the new ID of the document.
//
//	document := d.SaveCloseOpen()
func (d *Desktop) SaveCloseOpen() uint64 {
	d.t.Helper()
	documents, before := d.Client().Documents(), d.activeDocument()
	d.saves++
	saved, err := documents.SaveAs(before, d.path(fmt.Sprintf("saved-%d.opd", d.saves)))
	d.check("save the document", err)
	_, err = documents.Close(before, false) // the host refuses this when a change is not saved
	d.check("close the document", err)
	opened, err := documents.Open(wire.OpenDocumentArgs{FullDocumentName: saved.FullDocumentName, Visible: true})
	d.check("open the document", err)
	return opened.ID
}

func (d *Desktop) activeDocument() uint64 {
	d.t.Helper()
	listed, err := d.Client().Documents().List()
	d.check("list the documents", err)
	at := slices.IndexFunc(listed.Documents, func(one wire.DocumentInfo) bool { return one.Active })
	if at < 0 {
		d.t.Fatalf("got the documents %+v, expected an active one", listed.Documents)
	}
	return listed.Documents[at].ID
}
