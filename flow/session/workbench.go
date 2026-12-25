// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"errors"
	"fmt"
	"slices"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/hostlink"
)

// The names of the parts of Flow in the desktop.
const (
	environmentID   = AddInID + ".workbench"
	treePane        = "flow.tree"
	inspectorWindow = "flow.inspector"
	resultGraphics  = "flow.result"
	resultLegend    = "flow.legend"

	commandOpen   = "Flow.Open"
	commandFinish = "Flow.Finish"

	openNode       = "open"
	menuKind       = "document"
	openLabel      = "Open Flow workbench"
	finishLabel    = "Finish Flow"
	inspectorWidth = 300 // pixels
)

// The live window does not draw a ribbon of an add-in, so the pane, the menu, and the header
// of the inspector start the same commands (ADR-0014).
var flowCommands = []wire.CreateCommandArgs{
	{
		ID: commandOpen, DisplayName: openLabel, Tooltip: "Set up and run a flow study of this part",
		Tab: "Flow", Category: "Study", Placement: types.PlacementRibbon, Ribbons: []types.RibbonKey{types.PartRibbon},
	},
	{
		ID: commandFinish, DisplayName: finishLabel, Tooltip: "Leave the Flow workbench and hide its result",
		Tab: "Flow", Category: "Exit", Placement: types.PlacementRibbon, Ribbons: []types.RibbonKey{types.PartRibbon},
		EnvironmentID: environmentID,
	},
}

// workbench is what the user sees of Flow. A surface counts as shown after each call that went
// to the host, because a call that failed or got no answer can also have an effect.
type workbench struct {
	link                 hostlink.Link
	pane, menu, windowed bool // the surfaces that can be in the desktop
	inside               bool // the environment of Flow is the active one
}

func wasSent(err error) bool { return !errors.Is(err, errNotSent) }

// registration gives the steps of the start. They do not depend on each other.
func (w *workbench) registration() []func() error {
	return []func() error{w.showPane, w.addCommands, w.addEnvironment, w.addMenu}
}

func (w *workbench) showPane() error {
	_, err := w.link.Client().Browser().SetPane(wire.BrowserPaneSpec{
		ID: treePane, Title: "Flow",
		Nodes: []wire.BrowserNodeSpec{{ID: openNode, Label: openLabel, Tooltip: flowCommands[0].Tooltip}},
	})
	w.pane = w.pane || wasSent(err)
	return err
}

// addCommands reads the list first: the host cannot remove a command, and it refuses a second
// one with the same ID. After an earlier session of this desktop, the commands are there.
func (w *workbench) addCommands() error {
	listed, err := w.link.Client().Commands().List()
	if err != nil {
		return fmt.Errorf("list the commands: %w", err)
	}
	var faults []error
	for _, command := range flowCommands {
		if slices.ContainsFunc(listed.Commands, func(c wire.CommandInfo) bool { return c.ID == command.ID }) {
			continue
		}
		_, err := w.link.Client().Commands().Create(command)
		faults = append(faults, err)
	}
	return errors.Join(faults...)
}

func (w *workbench) addEnvironment() error {
	_, err := w.link.Client().UI().RegisterParallelEnvironment(wire.EnvironmentSpec{
		ID: environmentID, DisplayName: "Flow", Description: "Flow studies of a part", ExitLabel: finishLabel,
		Ribbons: []types.RibbonKey{types.PartRibbon},
		Layout: &wire.WorkspaceLayoutSpec{
			EnvironmentID: environmentID, LeftBrowserPaneID: treePane,
			RightWindowIDs: []string{inspectorWindow}, RightActiveID: inspectorWindow, RightWidthPx: inspectorWidth,
		},
	})
	return err
}

func (w *workbench) addMenu() error {
	_, err := w.link.Client().UI().SetContextMenu(AddInID, menuKind, []wire.ContextMenuItemSpec{{Label: openLabel, CommandID: commandOpen}})
	w.menu = w.menu || wasSent(err)
	return err
}

// open shows the window before it activates the environment, because the layout names it.
func (w *workbench) open() error {
	if err := w.showInspector(); err != nil {
		return err
	}
	if _, err := w.link.Client().UI().ActivateParallelEnvironment(environmentID); err != nil {
		return err
	}
	w.inside = true
	return nil
}

func (w *workbench) showInspector() error {
	_, err := w.link.Client().DockableWindows().Set(wire.DockableWindowSpec{
		ID: inspectorWindow, Title: "Flow", Visible: true, Dock: types.DockRight, HeaderCommandIDs: []string{commandFinish},
		Placement: &wire.DockPlacementSpec{
			Slot: types.DockRight, PreferredWidth: inspectorWidth, Startup: types.StartupWithEnvironment, EnvironmentID: environmentID,
		},
		Controls: []wire.PanelControlSpec{client.PanelLabel("empty", "No study is selected.")},
	})
	w.windowed = w.windowed || wasSent(err)
	return err
}

// finish leaves the environment only when it is that of Flow, because the host has one call
// that ends the environment of each add-in.
func (w *workbench) finish() error {
	var exitErr error
	if w.inside {
		_, exitErr = w.link.Client().UI().ExitParallelEnvironment()
		w.inside = exitErr != nil
	}
	return errors.Join(exitErr, w.hideResult())
}

// follow takes the environment from the event of the host. A different program can also enter
// or leave the one of Flow.
func (w *workbench) follow(active string) error {
	before := w.inside
	w.inside = active == environmentID
	if w.inside == before {
		return nil
	}
	if w.inside {
		return w.showInspector()
	}
	return w.hideResult()
}

// hideResult removes the colors and their legend from the active document. The host refuses
// both the graphics of no document and an unknown legend.
func (w *workbench) hideResult() error {
	_, found, err := w.link.ActiveDocument()
	if err != nil || !found {
		return err
	}
	graphics := w.link.Client().Graphics()
	deleteErr := graphics.Delete(resultGraphics)
	listed, err := graphics.Legends()
	if slices.ContainsFunc(listed.Legends, func(l wire.ViewportLegendSpec) bool { return l.ID == resultLegend }) {
		_, err = graphics.DeleteLegend(resultLegend)
	}
	return errors.Join(deleteErr, err)
}

func tell(link hostlink.Link, text string) error {
	_, err := link.Client().Status().SetText(text)
	return err
}

// remove takes each surface out of the desktop. The host removes only those that an add-in
// made on the thread of the host, and Flow makes none there. Commands and the environment
// stay, because the host has no call to remove them.
func (w *workbench) remove() error {
	var faults []error
	if w.windowed {
		faults = append(faults, w.finish())
		_, err := w.link.Client().DockableWindows().Delete(inspectorWindow)
		faults = append(faults, err)
	}
	if w.menu {
		_, err := w.link.Client().UI().SetContextMenu(AddInID, menuKind, nil)
		faults = append(faults, err)
	}
	if w.pane {
		_, err := w.link.Client().Browser().DeletePane(treePane)
		faults = append(faults, err)
	}
	w.windowed, w.menu, w.pane = false, false, false
	return errors.Join(faults...)
}
