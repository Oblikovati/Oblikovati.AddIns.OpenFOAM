// SPDX-License-Identifier: GPL-3.0-or-later

//go:build live && linux

package livetest

import (
	"math"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/pipeline"
)

// wantBox compares the range box of the body, in centimetres.
func (d *Desktop) wantBox(low, high []float64) {
	d.t.Helper()
	box, err := d.Client().Body().RangeBox(wire.BodyRangeBoxArgs{})
	d.check("read the range box", err)
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-5 }
	if !slices.EqualFunc(box.Min, low, near) || !slices.EqualFunc(box.Max, high, near) {
		d.t.Errorf("got the box from %v to %v cm, want %v to %v", box.Min, box.Max, low, high)
	}
}

func TestClickSelectsAFace(t *testing.T) {
	d := Open(t)
	pipe := d.Pipe(10, 16, 100)
	_, err := d.Client().View().SetCamera(wire.SetCameraArgs{
		Eye: types.Point{X: 5, Z: 20}, Target: types.Point{X: 5}, Up: types.Vector{Y: 1}, FOV: 0.7,
	})
	d.check("look at the pipe from the front", err)
	d.Picture("front")
	d.Click(720, 450) // the center of the window, which is the target of the camera
	d.WaitFor("the selection of a face", answerLimit, func() bool {
		selected, err := d.Client().Model().Selection()
		d.check("read the selection", err)
		return len(selected.Refs) == 1 && slices.Contains(faceRefs(pipe), selected.Refs[0])
	})
}

func faceRefs(body wire.BodyInfo) []string {
	var refs []string
	for _, key := range body.FaceKeys {
		refs = append(refs, "face:"+key)
	}
	return refs
}

func TestMouseAndKeysReachTheWindow(t *testing.T) {
	d := Open(t)
	_, err := d.Client().Documents().Create(wire.CreateDocumentArgs{Type: "part", Name: "Input"})
	d.check("create a part", err)
	const inputWindow = "livetest.input"
	_, err = d.Client().DockableWindows().Set(wire.DockableWindowSpec{
		ID: inputWindow, Title: "Input", Visible: true, Dock: types.DockRight,
		Controls: []wire.PanelControlSpec{client.PanelTextBox("text", "Text", "")},
	})
	d.check("show a text box", err)
	d.Picture("empty") // a picture waits for the frame that has the window
	const text = "-2.5 l/min, 20 %"
	d.Mouse(1288, 212, LeftButton)
	d.Type(text)
	d.WaitFor("the typed text", answerLimit, func() bool {
		return slices.ContainsFunc(d.windows(), func(w wire.DockableWindowSpec) bool {
			return w.ID == inputWindow && len(w.Controls) == 1 && w.Controls[0].Value == text
		})
	})
	d.Picture("typed")
}

func TestDesktopKeepsItsFilesInTheTestFolder(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	t.Setenv("XDG_DATA_HOME", "/home/user/.local/share")
	d := &Desktop{t: t, folder: t.TempDir()}
	seen := map[string]string{} // a process takes the last value of a variable
	for _, entry := range d.environment() {
		name, value, _ := strings.Cut(entry, "=")
		seen[name] = value
	}
	store, err := pipeline.UserStoreRoot("linux", func(name string) string { return seen[name] })
	if err != nil || !strings.HasPrefix(store, d.folder) {
		t.Errorf("the case store is %q, %v, want a folder in %q", store, err, d.folder)
	}
	if display, set := seen["WAYLAND_DISPLAY"]; set {
		t.Errorf("the desktop gets the Wayland display %q, want none", display)
	}
}

func TestFaultLines(t *testing.T) {
	const refused = `oblikovati: Add-in event: add-in "com.oblikovati.flow" ObkAddInNotify in state NeedsCleanup: expected Active`
	const failed = `{"time":"2026-12-25T10:00:00Z","level":"ERROR","msg":"the workbench cannot open"}`
	messages := "a line of the host\n" + lateEvent + "\n" + refused + "\n" +
		`{"level":"WARN","msg":"an event of the host is damaged"}` + "\n" + failed
	if got, want := faultLines(messages), []string{refused, failed}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
