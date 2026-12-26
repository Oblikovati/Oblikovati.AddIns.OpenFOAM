// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/hosttest"
	"oblikovati.org/flow/flow/panels"
)

// flowCommands is the number of the commands of Flow.
const flowCommands = 33

func TestStartRegistersOnlyTheMissingCommands(t *testing.T) {
	desk := hosttest.NewDesk()
	if _, err := client.New(desk).Commands().Create(wire.CreateCommandArgs{ID: "Flow.Open", DisplayName: "Open"}); err != nil {
		t.Fatal(err)
	}
	b := startOn(t, desk)
	if got := count(desk.Calls(), wire.MethodCommandsCreate); got != 1+flowCommands-1 {
		t.Errorf("got %d commands.create, want 1 of the test and %d of the start", got, flowCommands-1)
	}
	b.expectQuietLog()
}

// The host cannot remove a command, so the second session of a desktop finds the old ones.
func TestSecondStartRegistersNothingTwice(t *testing.T) {
	first := newBench(t)
	first.flow.Shutdown()
	created := count(first.desk.Calls(), wire.MethodCommandsCreate)
	second := startOn(t, first.desk)
	if got := count(second.desk.Calls(), wire.MethodCommandsCreate); got != created || created != flowCommands {
		t.Errorf("got %d and then %d commands.create, want %d and no more", created, got, flowCommands)
	}
	second.command("Flow.Open")
	second.expectOpen(true)
	second.expectQuietLog()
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
}

func TestRibbonHasThePanelsOfTheFeature(t *testing.T) {
	b := newBench(t)
	listed, err := b.host.Commands().List()
	if err != nil || len(listed.Commands) != flowCommands {
		t.Fatalf("got the commands %+v and the error %v, want %d", listed, err, flowCommands)
	}
	var ribbon []string
	for _, c := range listed.Commands {
		if c.Tooltip == "" {
			t.Errorf("got the command %+v, want a tooltip", c)
		}
		if c.Placement != types.PlacementRibbon {
			continue
		}
		if c.Tab != "Flow" || !slices.Equal(c.Ribbons, []types.RibbonKey{types.PartRibbon}) {
			t.Errorf("got the command %+v, want one of the tab Flow of a part", c)
		}
		if !slices.Contains(ribbon, c.Category) {
			ribbon = append(ribbon, c.Category)
		}
	}
	// F01.1 has these names. The panel for the fluid has no command yet.
	if want := []string{"Study", "Boundary Conditions", "Mesh", "Solve", "Results & Probes", "Finish"}; !slices.Equal(ribbon, want) {
		t.Errorf("got the panels %q in the ribbon, want %q", ribbon, want)
	}
}

// These commands repair one state that a panel shows. In the ribbon they would do nothing most of the time.
func TestRecoveryCommandsAreNotInTheRibbon(t *testing.T) {
	b := newBench(t)
	listed, err := b.host.Commands().List()
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	for _, c := range listed.Commands {
		if c.Placement != types.PlacementPanelAction {
			continue
		}
		actions = append(actions, c.ID)
		if c.Tab != "" || c.Category != "" || len(c.Ribbons) != 0 || c.EnvironmentID != panels.EnvironmentID {
			t.Errorf("got the command %+v, want one of the workbench without a place in the ribbon", c)
		}
	}
	slices.Sort(actions)
	want := []string{
		panels.CommandCancelQueued, panels.CommandQueueDown, panels.CommandQueueUp,
		panels.CommandResetInsidePoint, panels.CommandRunRefusedMesh, panels.CommandShowCause, panels.CommandStopOther, panels.CommandUseFound,
	}
	if !slices.Equal(actions, want) {
		t.Errorf("got the commands %q for buttons, want %q", actions, want)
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
		`{"type":"browser.node","pane":"flow.tree","node":"empty","gesture":"select"}`,
		`{"type":"future.event","command":"Flow.Open"}`,
		`{}`,
	} {
		b.flow.Notify([]byte(raw))
	}
	b.flow.Settle()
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

// A pane at the start floats over the ribbon while the Home page is there, and it covers the
// Model browser while a document is open (ADR-0014).
func TestStartShowsNothing(t *testing.T) {
	b := newBench(t)
	rows := []wire.ContextMenuItemSpec{{Label: "Open Flow workbench", CommandID: "Flow.Open"}}
	if got := b.desk.ContextMenu("com.oblikovati.flow", "document"); !slices.Equal(got, rows) {
		t.Errorf("got the menu rows %v, want %v", got, rows)
	}
	quiet := []string{wire.MethodCommandsList, wire.MethodCommandsCreate, wire.MethodUIRegisterParallelEnvironment, wire.MethodUISetContextMenu}
	for _, method := range b.desk.Calls() {
		if !slices.Contains(quiet, method) {
			t.Errorf("the start called %s, want only %q", method, quiet)
		}
	}
	b.expectSurfaces(false)
	b.expectQuietLog()
}

func TestOpenShowsTheWorkbench(t *testing.T) {
	for name, command := range map[string]func(b bench) string{
		"command": func(bench) string { return "Flow.Open" },
		"menu":    func(b bench) string { return b.desk.ContextMenu("com.oblikovati.flow", "document")[0].CommandID },
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			b.command(command(b))
			b.expectOpen(true)
			b.expectSurfaces(true)
			if row, shown := b.row("empty"); !shown || row.Label != "No study yet" {
				t.Errorf("got the row %+v, want No study yet", row)
			}
			if window, _ := b.desk.Window("flow.inspector"); !window.Visible || !slices.Equal(window.HeaderCommandIDs, []string{"Flow.Finish"}) {
				t.Errorf("got the inspector %+v, want a visible one with the button to finish", window)
			}
			b.expectQuietLog()
		})
	}
}

func TestOpenNeedsAPart(t *testing.T) {
	assembly := hosttest.NewDesk()
	assembly.AddPart("Pipe", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
	assembly.AddAssembly("Pump")
	for name, desk := range map[string]*hosttest.Desk{"no document": hosttest.NewDesk(), "an assembly in front": assembly} {
		t.Run(name, func(t *testing.T) {
			b := startOn(t, desk)
			b.command("Flow.Open")
			b.expectOpen(false)
			b.expectSurfaces(false)
			if text := desk.StatusText(); text != "Open a part to use Flow." {
				t.Errorf("got the status text %q", text)
			}
			b.command("Flow.Finish")
			b.expectQuietLog()
		})
	}
}

func TestOpenTwice(t *testing.T) {
	b := newBench(t)
	b.command("Flow.Open")
	b.command("Flow.Open")
	b.expectOpen(true)
	b.expectSurfaces(true)
	if got := count(b.desk.Calls(), wire.MethodUIActivateParallelEnvironment); got != 1 {
		t.Errorf("got %d activations, want 1: a new one sets the layout of the user back", got)
	}
	b.expectQuietLog()
}

// The window has a control to close the inspector, and the button to finish is on it.
func TestOpenShowsClosedSurfacesAgain(t *testing.T) {
	b := newBench(t)
	b.command("Flow.Open")
	_, err := b.host.DockableWindows().SetVisible("flow.inspector", false)
	_, paneErr := b.host.Browser().DeletePane("flow.tree")
	if err := errors.Join(err, paneErr); err != nil {
		t.Fatal(err)
	}
	b.desk.AddAssembly("Pump") // also with a different document in front, the user can finish
	b.command("Flow.Open")
	b.expectSurfaces(true)
	if window, _ := b.desk.Window("flow.inspector"); !window.Visible {
		t.Error("the inspector is closed after Flow.Open")
	}
	b.command("Flow.Finish")
	b.expectOpen(false)
	b.expectQuietLog()
}

func TestOpenComesBackFromAnotherEnvironment(t *testing.T) {
	b := newBench(t)
	b.command("Flow.Open")
	_, err := b.host.UI().RegisterParallelEnvironment(wire.EnvironmentSpec{ID: "com.x.cam", DisplayName: "CAM"})
	_, activateErr := b.host.UI().ActivateParallelEnvironment("com.x.cam")
	if err := errors.Join(err, activateErr); err != nil {
		t.Fatal(err)
	}
	b.command("Flow.Open")
	b.expectOpen(true)
	b.expectSurfaces(true)
}

func TestFinishRemovesTheSurfaces(t *testing.T) {
	b := newBench(t)
	b.command("Flow.Open")
	b.drawResult()
	b.command("Flow.Finish")
	b.expectOpen(false)
	b.expectSurfaces(false)
	b.expectResult(false)
	if b.desk.ContextMenu("com.oblikovati.flow", "document") == nil {
		t.Error("the way into the workbench is not there any more")
	}
	b.expectQuietLog()
}

func TestOpenAfterFinish(t *testing.T) {
	b := newBench(t)
	for range 2 {
		b.command("Flow.Open")
		b.expectOpen(true)
		b.expectSurfaces(true)
		b.command("Flow.Finish")
		b.expectSurfaces(false)
	}
	b.expectQuietLog()
}

// When the host refuses the exit, the button to finish must stay.
func TestRefusedFinishKeepsTheSurfaces(t *testing.T) {
	b := newBench(t)
	b.command("Flow.Open")
	b.desk.FailNext(wire.MethodUIExitParallelEnvironment, "no answer")
	b.command("Flow.Finish")
	b.expectSurfaces(true)
	b.command("Flow.Finish")
	b.expectOpen(false)
	b.expectSurfaces(false)
}

// The gallery of a later host, or a program, can also enter and leave the environment.
func TestEnvironmentThatADifferentProgramUses(t *testing.T) {
	b := newBench(t)
	if _, err := b.host.UI().ActivateParallelEnvironment("com.oblikovati.flow.workbench"); err != nil {
		t.Fatal(err)
	}
	b.flow.Settle()
	b.expectSurfaces(true)
	b.drawResult()
	if _, err := b.host.UI().ExitParallelEnvironment(); err != nil {
		t.Fatal(err)
	}
	b.flow.Settle()
	b.expectResult(false)
	b.expectSurfaces(false)
}

func TestFailedOpenLeavesNothing(t *testing.T) {
	for _, method := range []string{wire.MethodBrowserSetPane, wire.MethodDockableWindowsSet, wire.MethodUIActivateParallelEnvironment} {
		t.Run(method, func(t *testing.T) {
			b := newBench(t)
			b.desk.FailNext(method, "no answer")
			b.command("Flow.Open")
			b.expectOpen(false)
			b.expectSurfaces(false)
			if text := b.desk.StatusText(); !strings.HasPrefix(text, "Flow: ") || !strings.HasSuffix(text, "no answer") {
				t.Errorf("got the status text %q, want the name of the add-in and the reason in one line", text)
			}
			if !strings.Contains(b.log.String(), "no answer") {
				t.Errorf("got the log %s, want the reason", b.log)
			}
			b.command("Flow.Open")
			b.expectOpen(true)
			b.expectSurfaces(true)
		})
	}
}

// The row is the only way into the workbench, so a different fault must not stop it.
func TestFailedRegistrationKeepsTheMenu(t *testing.T) {
	desk := hosttest.NewDesk()
	desk.FailNext(wire.MethodCommandsList, "no answer")
	b := startOn(t, desk)
	if desk.ContextMenu("com.oblikovati.flow", "document") == nil {
		t.Error("got no menu row")
	}
	if !strings.Contains(b.log.String(), "no answer") {
		t.Errorf("got the log %s, want the reason", b.log)
	}
}
