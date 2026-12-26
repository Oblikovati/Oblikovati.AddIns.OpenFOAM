// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"slices"
	"testing"

	"oblikovati.org/api/client"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/hosttest"
)

// The live window draws no ribbon of an add-in, and the user can close the inspector with the
// button to finish. The first row of the tree is thus a second way out.
func TestFirstRowOfTheTreeFinishes(t *testing.T) {
	b := newBench(t)
	b.command("Flow.Open")
	pane, _ := b.desk.Pane("flow.tree")
	if len(pane.Nodes) != 1 || pane.Nodes[0].Label != "Flow" || !pane.Nodes[0].Expanded {
		t.Fatalf("got the pane %+v, want one open row Flow", pane)
	}
	if want := (wire.BrowserMenuItem{ID: "finish", Label: "Finish Flow"}); !slices.Contains(pane.Nodes[0].Menu, want) {
		t.Errorf("got the menu %+v, want %+v in it", pane.Nodes[0].Menu, want)
	}
	b.desk.ChooseNodeMenu("flow.tree", "flow", "finish")
	b.flow.Settle()
	b.expectOpen(false)
	b.expectSurfaces(false)
	b.expectQuietLog()
}

func TestSelectInTheTreeShowsAClosedInspector(t *testing.T) {
	b := newBench(t)
	b.command("Flow.Open")
	shows := count(b.desk.Calls(), wire.MethodDockableWindowsSetVisible)
	b.desk.SelectNode("flow.tree", "flow")
	b.flow.Settle()
	if got := count(b.desk.Calls(), wire.MethodDockableWindowsSetVisible); got != shows {
		t.Errorf("got %d calls for a visible inspector, want none", got-shows)
	}
	if _, err := b.host.DockableWindows().SetVisible("flow.inspector", false); err != nil {
		t.Fatal(err)
	}
	b.desk.SelectNode("flow.tree", "flow")
	b.flow.Settle()
	if window, _ := b.desk.Window("flow.inspector"); !window.Visible {
		t.Error("the inspector is closed after a select in the tree")
	}
	b.expectQuietLog()
}

func TestLastPartFinishesTheWorkbench(t *testing.T) {
	desk := hosttest.NewDesk()
	assembly := desk.AddAssembly("Pump")
	first := desk.AddPart("Pipe", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
	second := desk.AddPart("Elbow", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
	b := startOn(t, desk)
	b.command("Flow.Open")
	for _, closed := range []struct {
		document uint64
		open     bool
	}{{second, true}, {first, false}, {assembly, false}} {
		desk.CloseDocument(closed.document)
		b.flow.Settle()
		b.expectOpen(closed.open)
		b.expectSurfaces(closed.open)
	}
	b.expectQuietLog()
}

func TestGoodOpenRemovesTheMessage(t *testing.T) {
	b := startOn(t, hosttest.NewDesk())
	for range 2 {
		b.command("Flow.Open")
		if text := b.desk.StatusText(); text != "Open a part to use Flow." {
			t.Errorf("got the status text %q, want the message", text)
		}
	}
	b.desk.AddPart("Pipe", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
	b.command("Flow.Open")
	if text := b.desk.StatusText(); text != "" {
		t.Errorf("got the status text %q after a good open, want an empty one", text)
	}
	if _, err := b.host.Status().SetText("Saved"); err != nil {
		t.Fatal(err)
	}
	b.command("Flow.Open")
	if text := b.desk.StatusText(); text != "Saved" {
		t.Errorf("got the status text %q, want that of the other program", text)
	}
}

// The host tells the change of the environment after the commands that already wait. Such an
// old event must not remove the surfaces of the next command.
func TestQuickCommandsDoNotFollowOldEvents(t *testing.T) {
	for _, c := range []struct {
		commands []string
		open     bool
	}{
		{[]string{"Flow.Open", "Flow.Finish"}, false},
		{[]string{"Flow.Open", "Flow.Finish", "Flow.Open"}, true},
	} {
		gate, desk := make(chan struct{}), deskWithAPart()
		flow, log := newSession(gatedHost{desk, wire.MethodDocumentsList, gate}, &computer{})
		desk.OnEvent(flow.Notify)
		flow.Start()
		flow.Settle()
		b := bench{t, desk, flow, log, client.New(desk), nil}
		for _, id := range c.commands { // each one waits for the first
			if _, err := b.host.Commands().Execute(id); err != nil {
				t.Fatal(err)
			}
		}
		close(gate)
		flow.Settle()
		b.expectOpen(c.open)
		b.expectSurfaces(c.open)
		if got := count(desk.Calls(), wire.MethodBrowserDeletePane); got != 1 {
			t.Errorf("%q: got %d removals, want 1", c.commands, got)
		}
		b.expectQuietLog()
		flow.Shutdown()
	}
}
