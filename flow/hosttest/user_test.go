// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest_test

import (
	"slices"
	"testing"

	"oblikovati.org/api/client"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/hosttest"
)

// expectPanic is for a fault of a test, which must not pass without a message.
func expectPanic(t *testing.T, what string, act func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s: got no panic, want one", what)
		}
	}()
	act()
}

func TestUserChoosesARowOfAPane(t *testing.T) {
	desk, c := workbenchDesk(t)
	menu := []wire.BrowserMenuItem{{ID: "finish", Label: "Finish"}, {ID: "copy", Label: "Copy", Disabled: true}}
	rows := []wire.BrowserNodeSpec{{ID: "flow", Label: "Flow", Children: []wire.BrowserNodeSpec{{ID: "study", Label: "Pipe", Menu: menu}}}}
	if err := failure(c.Browser().SetPane(wire.BrowserPaneSpec{ID: "flow.tree", Title: "Flow", Nodes: rows})); err != nil {
		t.Fatal(err)
	}
	var heard []string
	desk.OnEvent(func(raw []byte) { heard = append(heard, string(raw)) })
	desk.SelectNode("flow.tree", "study")
	desk.ChooseNodeMenu("flow.tree", "study", "finish")
	want := []string{
		`{"type":"browser.node","pane":"flow.tree","node":"study","gesture":"select"}`,
		`{"type":"browser.node","pane":"flow.tree","node":"study","gesture":"menu","menuItem":"finish"}`,
	}
	if !slices.Equal(heard, want) {
		t.Errorf("got the events %q, want %q", heard, want)
	}
	expectPanic(t, "a row that is not there", func() { desk.SelectNode("flow.tree", "other") })
	expectPanic(t, "a disabled item", func() { desk.ChooseNodeMenu("flow.tree", "study", "copy") })
}

func TestClosedDocumentGivesItsPlaceToTheOneBefore(t *testing.T) {
	desk, log := hosttest.NewDesk(), &eventLog{}
	first, second, third := desk.AddPart("Pipe", smallPipe()), desk.AddPart("Elbow", smallPipe()), desk.AddAssembly("Pump")
	desk.Activate(first)
	desk.OnEvent(log.hear)
	desk.CloseDocument(second)
	expectEvents(t, log, "document.closed Elbow2")
	desk.CloseDocument(first)
	expectEvents(t, log, "document.closed Pipe1", "document.activated Pump3")
	listed, err := client.New(desk).Documents().List()
	if err != nil || len(listed.Documents) != 1 || listed.Documents[0].ID != third || !listed.Documents[0].Active {
		t.Errorf("got the documents %+v and the error %v, want only the assembly", listed, err)
	}
	desk.CloseDocument(third)
	expectEvents(t, log, "document.closed Pump3")
	expectPanic(t, "a closed document", func() { desk.CloseDocument(first) })
}

func TestDeskListsItsEnvironments(t *testing.T) {
	_, c := workbenchDesk(t)
	for _, id := range []string{"", "com.oblikovati.flow.workbench"} {
		if err := failure(c.UI().ActivateParallelEnvironment(id)); err != nil {
			t.Fatal(err)
		}
		listed, err := c.Ribbon().Environments()
		active := slices.IndexFunc(listed.Environments, func(e wire.EnvironmentInfo) bool { return e.Active })
		if err != nil || len(listed.Environments) != 2 || active < 0 || listed.Environments[active].ID != id {
			t.Errorf("got the environments %+v and the error %v, want %q active", listed.Environments, err, id)
		}
	}
}
