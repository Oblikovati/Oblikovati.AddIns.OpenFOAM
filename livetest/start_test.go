// SPDX-License-Identifier: GPL-3.0-or-later

//go:build live && linux

package livetest

import (
	"slices"
	"strings"
	"testing"
	"time"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/hostlink"
)

// answerLimit is the time in which Flow does what a command asks for.
const answerLimit = 5 * time.Second

// surfaces gives the visible windows and the panes of Flow.
func (d *Desktop) surfaces() []string {
	d.t.Helper()
	windows, err := d.Client().DockableWindows().List()
	d.check("list the windows", err)
	panes, err := d.Client().Browser().ListPanes()
	d.check("list the panes", err)
	var shown []string
	for _, w := range windows.Windows {
		if strings.HasPrefix(w.ID, "flow.") && w.Visible {
			shown = append(shown, w.ID)
		}
	}
	for _, p := range panes.Panes {
		if strings.HasPrefix(p.ID, "flow.") {
			shown = append(shown, p.ID)
		}
	}
	return shown
}

func (d *Desktop) isOpen() bool {
	return slices.Equal(d.surfaces(), []string{"flow.inspector", "flow.tree"})
}

func (d *Desktop) isClosed() bool { return len(d.surfaces()) == 0 }

func (d *Desktop) execute(command string) {
	d.t.Helper()
	_, err := d.Client().Commands().Execute(command)
	d.check("start "+command, err)
}

func TestAddInStartsQuietly(t *testing.T) {
	d := Open(t)
	flow, err := d.Client().AddIns().Get(addInID)
	if err != nil || !flow.Activated {
		t.Fatalf("got the add-in %+v, %v, want an active one", flow, err)
	}
	if shown := d.surfaces(); len(shown) > 0 {
		t.Errorf("Flow shows %q at the start, want nothing", shown)
	}
	d.Picture("start")
}

func TestOpenWorkbench(t *testing.T) {
	d := Open(t)
	d.Pipe(10, 16, 100)
	d.execute("Flow.Open")
	d.WaitFor("the open workbench", answerLimit, d.isOpen)
	d.Picture("workbench")
	d.execute("Flow.Finish")
	d.WaitFor("the end of the workbench", answerLimit, d.isClosed)
}

// The places are those of the window with 1440 x 900 pixels. A picture shows a wrong place.
func TestOpenAndFinishWithTheMouse(t *testing.T) {
	d := Open(t)
	d.Pipe(10, 16, 100)
	d.Mouse(41, 189, RightButton) // the name of the part in the Model browser
	d.Picture("menu")
	d.Mouse(108, 357, LeftButton) // the row "Open Flow workbench"
	d.WaitFor("the open workbench", answerLimit, d.isOpen)
	d.Picture("open")
	d.Mouse(1192, 189, LeftButton) // the button "Finish Flow"
	d.WaitFor("the end of the workbench", answerLimit, d.isClosed)
	d.Picture("finished")
}

func TestDeactivationRemovesTheWorkbench(t *testing.T) {
	d := Open(t)
	d.Pipe(10, 16, 100)
	d.execute("Flow.Open")
	d.WaitFor("the open workbench", answerLimit, d.isOpen)
	_, err := d.Client().AddIns().Deactivate(addInID)
	d.check("deactivate Flow", err)
	if shown := d.surfaces(); len(shown) > 0 {
		t.Errorf("%q stay after the deactivation, want nothing", shown)
	}
	_, err = d.Client().AddIns().Activate(addInID)
	d.check("activate Flow again", err)
	d.execute("Flow.Open")
	d.WaitFor("the workbench of the second session", answerLimit, d.isOpen)
}

// This test tells when ADR-0013 can end: it fails as soon as the host saves attributes.
func TestAttributesAreStillNotSaved(t *testing.T) {
	d := Open(t)
	d.Pipe(10, 16, 100)
	attributes := d.Client().Attributes()
	_, err := attributes.Set(d.activeDocument(), "flow", "probe", types.StringVariant("kept"))
	d.check("write an attribute", err)
	written, err := attributes.Get(d.activeDocument(), "flow", "probe")
	if err != nil || !written.Found {
		t.Fatalf("got %+v, %v before the save, want the attribute", written, err)
	}
	read, err := attributes.Get(d.SaveCloseOpen(), "flow", "probe")
	d.check("read the attribute", err)
	if read.Found {
		t.Fatal("the host saves attributes now: see ADR-0013")
	}
}

func TestRecordSurvives(t *testing.T) {
	d := Open(t)
	d.Pipe(10, 16, 100)
	link := hostlink.New(d.line)
	book := "{\"text\":\"" + strings.Repeat("Größe µ ", 1000) + "\"}"
	d.check("save a record", link.SaveBook(d.activeDocument(), book))
	read, found, err := link.LoadBook(d.SaveCloseOpen())
	if err != nil || !found || read != book {
		t.Errorf("got a record of %d bytes, %v, %v, want the %d bytes from before the save", len(read), found, err, len(book))
	}
}

// A change of the length is the change of the part that a later solve must see.
func TestPipeFollowsItsLength(t *testing.T) {
	d := Open(t)
	pipe := d.Pipe(10, 16, 100)
	if pipe.Faces != 4 || len(pipe.FaceKeys) != 4 || !pipe.Solid {
		t.Fatalf("got the body %+v, want a solid with 4 faces", pipe)
	}
	d.wantBox([]float64{0, -0.8, -0.8}, []float64{10, 0.8, 0.8})
	_, err := d.Client().Parameters().Set(wire.ParameterSetArgs{Name: PipeLength, Expression: "120 mm"})
	d.check("change the length", err)
	d.wantBox([]float64{0, -0.8, -0.8}, []float64{12, 0.8, 0.8})
	if longer := d.onlyBody(); !slices.Equal(longer.FaceKeys, pipe.FaceKeys) {
		t.Errorf("got the face keys %q, want those from before the change, %q", longer.FaceKeys, pipe.FaceKeys)
	}
	d.Picture("longer")
}
