// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"slices"
	"strings"
	"testing"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/hosttest"
)

func TestStartShowsOnlyThePane(t *testing.T) {
	b := newBench(t)
	pane, shown := b.desk.Pane("flow.tree")
	if !shown || pane.Title != "Flow" || len(pane.Nodes) != 1 || pane.Nodes[0].ID != "open" || pane.Nodes[0].Label != "Open Flow workbench" {
		t.Errorf("got the pane %+v, want one node to open the workbench", pane)
	}
	rows := []wire.ContextMenuItemSpec{{Label: "Open Flow workbench", CommandID: "Flow.Open"}}
	if got := b.desk.ContextMenu("com.oblikovati.flow", "document"); !slices.Equal(got, rows) {
		t.Errorf("got the menu rows %v, want %v", got, rows)
	}
	quiet := []string{wire.MethodCommandsList, wire.MethodCommandsCreate, wire.MethodBrowserSetPane, wire.MethodUIRegisterParallelEnvironment, wire.MethodUISetContextMenu}
	for _, method := range b.desk.Calls() {
		if !slices.Contains(quiet, method) {
			t.Errorf("the start called %s, want only %q", method, quiet)
		}
	}
	b.expectOpen(false)
	b.expectQuietLog()
}

func TestStartRegistersOnlyTheMissingCommands(t *testing.T) {
	desk := hosttest.NewDesk()
	if _, err := client.New(desk).Commands().Create(wire.CreateCommandArgs{ID: "Flow.Open", DisplayName: "Open"}); err != nil {
		t.Fatal(err)
	}
	b := startOn(t, desk)
	if got := count(desk.Calls(), wire.MethodCommandsCreate); got != 2 {
		t.Errorf("got %d commands.create, want 1 of the test and 1 of the start", got)
	}
	b.expectQuietLog()
}

// The host cannot remove a command, so the second session of a desktop finds the old ones.
func TestSecondStartRegistersNothingTwice(t *testing.T) {
	first := newBench(t)
	first.flow.Shutdown()
	created := count(first.desk.Calls(), wire.MethodCommandsCreate)
	second := startOn(t, first.desk)
	if got := count(second.desk.Calls(), wire.MethodCommandsCreate); got != created || created != 2 {
		t.Errorf("got %d and then %d commands.create, want 2 and no more", created, got)
	}
	second.command("Flow.Open")
	second.expectOpen(true)
	second.expectQuietLog()
}

func TestOpenAndFinish(t *testing.T) {
	for name, open := range map[string]func(b bench){
		"command": func(b bench) { b.command("Flow.Open") },
		"node":    func(b bench) { b.node("flow.tree", "open", "select") },
		"menu":    func(b bench) { b.command(b.desk.ContextMenu("com.oblikovati.flow", "document")[0].CommandID) },
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			open(b)
			b.expectOpen(true)
			window, exists := b.desk.Window("flow.inspector")
			if !exists || !window.Visible || !slices.Equal(window.HeaderCommandIDs, []string{"Flow.Finish"}) {
				t.Errorf("got the inspector %+v, want a visible one with the button to finish", window)
			}
			b.drawResult()
			b.command("Flow.Finish")
			b.expectOpen(false)
			b.expectResult(false)
			b.expectQuietLog()
		})
	}
}

// The live window does not draw these parts yet, but the contract has them (ADR-0014).
func TestWorkbenchFollowsTheContract(t *testing.T) {
	b := newBench(t)
	b.command("Flow.Open")
	environment, _ := b.desk.Environment()
	if environment.DisplayName != "Flow" || environment.ExitLabel != "Finish Flow" || !slices.Equal(environment.Ribbons, []types.RibbonKey{types.PartRibbon}) {
		t.Errorf("got the environment %+v", environment)
	}
	layout, err := b.host.UI().WorkspaceLayout()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.host.UI().SetWorkspaceLayout(layout); err != nil {
		t.Errorf("the host refuses the layout of the workbench: %v", err)
	}
	listed, err := b.host.Commands().List()
	if err != nil || len(listed.Commands) != 2 {
		t.Fatalf("got the commands %+v and the error %v, want 2", listed, err)
	}
	for _, c := range listed.Commands {
		if c.Tab != "Flow" || c.Category == "" || c.Tooltip == "" {
			t.Errorf("got the command %+v, want one of the tab Flow with a panel and a tooltip", c)
		}
	}
}

// The user can close the window. The next open shows it again.
func TestOpenShowsAClosedWindowAgain(t *testing.T) {
	b := newBench(t)
	b.command("Flow.Open")
	if _, err := b.host.DockableWindows().SetVisible("flow.inspector", false); err != nil {
		t.Fatal(err)
	}
	b.command("Flow.Open")
	if window, _ := b.desk.Window("flow.inspector"); !window.Visible {
		t.Error("the inspector is hidden after Flow.Open")
	}
}

func TestOtherEventsHaveNoEffect(t *testing.T) {
	b := newBench(t)
	from := len(b.desk.Calls())
	for _, raw := range []string{
		`{"type":"command.started","command":"Generative.Open"}`,
		`{"type":"command.ended","command":"Flow.Open","failed":false}`,
		`{"type":"model.changed","document":"Pipe","changes":1}`,
		`{"type":"ui.environmentChanged","environment":0}`,
		`{"type":"future.event","command":"Flow.Open"}`,
		`{}`,
	} {
		b.flow.Notify([]byte(raw))
	}
	b.node("generative.tree", "open", "select")
	b.node("flow.tree", "study/S1", "select")
	b.node("flow.tree", "open", "double") // the first click of the two was the select
	if got := b.desk.Calls()[from:]; len(got) != 0 {
		t.Errorf("got the calls %q, want none", got)
	}
	b.expectQuietLog()
}

func TestDamagedEventIsLogged(t *testing.T) {
	b := newBench(t)
	from := len(b.desk.Calls())
	b.flow.Notify([]byte(`{"type":`))
	b.flow.Notify([]byte(`{"type":"command.started","command":7}`))
	b.flow.Settle()
	if got := b.desk.Calls()[from:]; len(got) != 0 {
		t.Errorf("got the calls %q, want none", got)
	}
	if lines := strings.Count(b.log.String(), "\n"); lines != 2 {
		t.Errorf("got the log %s, want one line for each event", b.log)
	}
}

// The gallery of a later host, or a program, can also enter and leave the environment.
func TestEnvironmentThatADifferentProgramUses(t *testing.T) {
	b := newBench(t)
	if _, err := b.host.UI().ActivateParallelEnvironment("com.oblikovati.flow.workbench"); err != nil {
		t.Fatal(err)
	}
	b.flow.Settle()
	if window, exists := b.desk.Window("flow.inspector"); !exists || !window.Visible {
		t.Errorf("got the inspector %+v, want a visible one", window)
	}
	b.drawResult()
	if _, err := b.host.UI().ExitParallelEnvironment(); err != nil {
		t.Fatal(err)
	}
	b.flow.Settle()
	b.expectResult(false)
}

func TestFinishKeepsTheEnvironmentOfAnotherAddIn(t *testing.T) {
	b := newBench(t)
	b.command("Flow.Open")
	if _, err := b.host.UI().RegisterParallelEnvironment(wire.EnvironmentSpec{ID: "com.x.cam", DisplayName: "CAM"}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.host.UI().ActivateParallelEnvironment("com.x.cam"); err != nil {
		t.Fatal(err)
	}
	b.command("Flow.Finish")
	b.flow.Shutdown()
	if environment, _ := b.desk.Environment(); environment.ID != "com.x.cam" {
		t.Errorf("got the environment %q, want that of the other add-in", environment.ID)
	}
}

// The graphics of a document disappear with it.
func TestFinishWithoutADocument(t *testing.T) {
	b := startOn(t, hosttest.NewDesk())
	b.command("Flow.Open")
	b.command("Flow.Finish")
	b.expectOpen(false)
	b.expectQuietLog()
}

func TestUserSeesWhyTheWorkbenchStaysClosed(t *testing.T) {
	b := newBench(t)
	b.desk.FailNext(wire.MethodUIActivateParallelEnvironment, "no answer")
	b.command("Flow.Open")
	if text := b.desk.StatusText(); !strings.Contains(text, "Flow") || !strings.Contains(text, "no answer") {
		t.Errorf("got the status text %q, want the name of the add-in and the reason", text)
	}
	if !strings.Contains(b.log.String(), "no answer") {
		t.Errorf("got the log %s, want the reason", b.log)
	}
	b.command("Flow.Open")
	b.expectOpen(true)
}

// Without the pane the user cannot open the workbench, so a different fault must not stop it.
func TestFailedRegistrationKeepsThePane(t *testing.T) {
	desk := hosttest.NewDesk()
	desk.FailNext(wire.MethodCommandsList, "no answer")
	b := startOn(t, desk)
	if _, shown := desk.Pane("flow.tree"); !shown {
		t.Error("got no pane")
	}
	if !strings.Contains(b.log.String(), "no answer") {
		t.Errorf("got the log %s, want the reason", b.log)
	}
	b.node("flow.tree", "open", "select")
	b.expectOpen(true)
}
