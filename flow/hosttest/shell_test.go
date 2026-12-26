// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest_test

import (
	"slices"
	"strings"
	"testing"

	"oblikovati.org/api/client"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/hosttest"
)

// The host sends the start of each command, also of one that it then refuses.
func TestDeskTellsTheStartOfARefusedCommand(t *testing.T) {
	desk, c := workbenchDesk(t)
	log := &eventLog{}
	desk.OnEvent(log.hear)
	if _, err := c.Commands().Execute("Flow.Solve"); err != nil {
		t.Fatal(err)
	}
	off := false
	if _, err := c.Commands().SetState(wire.SetCommandStateArgs{ID: "Flow.Solve", Enabled: &off}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"Flow.Solve", "Flow.Stop"} {
		if _, err := c.Commands().Execute(id); err == nil {
			t.Errorf("got no error for the command %s, which is disabled or unknown", id)
		}
	}
	expectEvents(t, log, "command.started", "command.ended", "command.started", "command.ended", "command.started", "command.ended")
}

func TestDeskKeepsTheContextMenuOfEachAddIn(t *testing.T) {
	desk, c := workbenchDesk(t)
	rows := []wire.ContextMenuItemSpec{{Label: "Solve", CommandID: "Flow.Solve"}}
	if _, err := c.UI().SetContextMenu("flow", "document", rows); err != nil {
		t.Fatal(err)
	}
	if got := desk.ContextMenu("flow", "document"); !slices.Equal(got, rows) || desk.ContextMenu("other", "document") != nil {
		t.Errorf("got the rows %v, want %v only for the add-in flow", got, rows)
	}
	if _, err := c.UI().SetContextMenu("flow", "document", nil); err != nil {
		t.Fatal(err)
	}
	if got := desk.ContextMenu("flow", "document"); got != nil {
		t.Errorf("got the rows %v after an empty list, want none", got)
	}
}

func TestDeskHasOneActiveEnvironment(t *testing.T) {
	desk, c := workbenchDesk(t)
	if spec, active := desk.Environment(); active {
		t.Errorf("got the environment %q before an activation", spec.ID)
	}
	if _, err := c.UI().ActivateParallelEnvironment("com.oblikovati.flow.workbench"); err != nil {
		t.Fatal(err)
	}
	if spec, active := desk.Environment(); !active || spec.DisplayName != "Flow" {
		t.Errorf("got the environment %+v, want Flow", spec)
	}
}

func TestDeskKeepsTheStatusText(t *testing.T) {
	desk, c := workbenchDesk(t)
	if _, err := c.Status().SetText("Solving"); err != nil || desk.StatusText() != "Solving" {
		t.Errorf("got the text %q and the error %v, want Solving", desk.StatusText(), err)
	}
}

func TestDeskListsTheLegendsOfTheActiveDocument(t *testing.T) {
	_, c := drawnDesk(t)
	if listed, err := c.Graphics().Legends(); err != nil || len(listed.Legends) != 1 || listed.Legends[0].ID != "flow.legend" {
		t.Errorf("got %+v and the error %v, want the legend flow.legend", listed, err)
	}
	if _, err := client.New(hosttest.NewDesk()).Graphics().Legends(); err == nil {
		t.Error("got no error without a document")
	}
}

func shellRefusals() []refusal {
	menu := func(rule, text, addIn, kind string, row wire.ContextMenuItemSpec) refusal {
		return refusal{rule, text, func(c *client.Client) error {
			return failure(c.UI().SetContextMenu(addIn, kind, []wire.ContextMenuItemSpec{row}))
		}}
	}
	row := wire.ContextMenuItemSpec{Label: "Solve", CommandID: "Flow.Solve"}
	return []refusal{
		menu("menu without an add-in", "expected the add-in", " ", "document", row),
		menu("menu row without a command", "a commandId for each item", "flow", "document", wire.ContextMenuItemSpec{Label: "Solve"}),
		menu("menu of an unknown node kind", "expected one of", "flow", "face", row),
		{"start of an unknown command", "not found in catalog", func(c *client.Client) error { return failure(c.Commands().Execute("Flow.Stop")) }},
		{"start of a disabled command", "disabled", func(c *client.Client) error {
			off := false
			if err := failure(c.Commands().SetState(wire.SetCommandStateArgs{ID: "Flow.Solve", Enabled: &off})); err != nil {
				return err
			}
			return failure(c.Commands().Execute("Flow.Solve"))
		}},
	}
}

func TestDeskHasAnAssemblyWithoutBodies(t *testing.T) {
	desk := hosttest.NewDesk()
	id := desk.AddAssembly("Pump")
	c := client.New(desk)
	listed, err := c.Documents().List()
	if err != nil || len(listed.Documents) != 1 || listed.Documents[0].Type != "assembly" || listed.Documents[0].ID != id {
		t.Errorf("got the documents %+v and the error %v, want one assembly", listed, err)
	}
	if _, err := c.Body().List(); err == nil || !strings.Contains(err.Error(), "expected a part") {
		t.Errorf("got the error %v, want one for the bodies of an assembly", err)
	}
}
