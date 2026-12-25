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

	firstRow   = "flow"   // of the tree
	menuFinish = "finish" // in the menu of the first row

	menuKind       = "document"
	partType       = "part"
	openLabel      = "Open Flow workbench"
	finishLabel    = "Finish Flow"
	inspectorWidth = 300 // pixels
)

// The live window does not draw a ribbon of an add-in, so the context menu of the part and the
// header of the inspector start the same commands (ADR-0014).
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
	pane, menu, windowed bool   // the surfaces that can be in the desktop
	inside               bool   // the environment of Flow is the active one
	shut                 bool   // the user closed the inspector
	said                 string // the last message of Flow in the status bar
}

func wasSent(err error) bool { return !errors.Is(err, errNotSent) }

// registration gives the steps of the start. They do not depend on each other. None of them
// shows a surface: a pane that is made here floats over the Home page, or covers the Model
// browser.
func (w *workbench) registration() []func() error {
	return []func() error{w.addMenu, w.addCommands, w.addEnvironment}
}

func (w *workbench) showPane() error {
	_, err := w.link.Client().Browser().SetPane(wire.BrowserPaneSpec{
		ID: treePane, Title: "Flow",
		Nodes: []wire.BrowserNodeSpec{{
			ID: firstRow, Label: "Flow", Expanded: true, Menu: []wire.BrowserMenuItem{{ID: menuFinish, Label: finishLabel}},
			Children: []wire.BrowserNodeSpec{{ID: "empty", Label: "No study yet"}},
		}},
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

// open enters the workbench. Only a part has a flow domain, so without one it shows nothing.
// In an open workbench it shows each surface again, because the user can close the inspector,
// and the button to finish is on it.
func (w *workbench) open() error {
	if w.inside {
		return w.showSurfaces()
	}
	front, found, err := w.link.ActiveDocument()
	if err != nil {
		return err
	}
	if !found || front.Type != partType {
		return w.say("Open a part to use Flow.")
	}
	if err := w.enter(); err != nil {
		return errors.Join(err, w.removeSurfaces())
	}
	return nil
}

// enter makes the surfaces before it activates the environment, because the layout names them.
func (w *workbench) enter() error {
	if err := w.showSurfaces(); err != nil {
		return err
	}
	_, err := w.link.Client().UI().ActivateParallelEnvironment(environmentID)
	w.inside = err == nil
	return err
}

func (w *workbench) showSurfaces() error {
	if err := w.showPane(); err != nil {
		return err
	}
	return w.showInspector()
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
	w.shut = err != nil
	return err
}

// reopenInspector is for a select in the tree: the user wants to see the selected thing.
func (w *workbench) reopenInspector() error {
	if !w.inside || !w.shut {
		return nil
	}
	_, err := w.link.Client().DockableWindows().SetVisible(inspectorWindow, true)
	w.shut = err != nil
	return err
}

// finish leaves the environment only when it is that of Flow, because the host has one call
// that ends the environment of each add-in. After a refused exit the surfaces stay, because
// the button to finish is on one of them.
func (w *workbench) finish() error {
	if w.inside {
		if _, err := w.link.Client().UI().ExitParallelEnvironment(); err != nil {
			return err
		}
		w.inside = false
	}
	return w.clear()
}

// finishWithoutPart ends the workbench after the last part closed. The host keeps the
// environment then.
func (w *workbench) finishWithoutPart() error {
	if !w.inside {
		return nil
	}
	listed, err := w.link.Client().Documents().List()
	if err != nil || slices.ContainsFunc(listed.Documents, func(d wire.DocumentInfo) bool { return d.Type == partType }) {
		return err
	}
	return w.finish()
}

// follow is for a different program, which can also enter or leave the environment of Flow.
// The event can be older than the last command of Flow, so it is only a reason to ask the
// host. The host tells each change, so an event that agrees needs no question.
func (w *workbench) follow(told string) error {
	if (told == environmentID) == w.inside {
		return nil
	}
	active, err := w.isActive()
	if err != nil || active == w.inside {
		return err
	}
	w.inside = active
	if active {
		return w.showSurfaces()
	}
	return w.clear()
}

func (w *workbench) isActive() (bool, error) {
	listed, err := w.link.Client().Ribbon().Environments()
	return slices.ContainsFunc(listed.Environments, func(e wire.EnvironmentInfo) bool { return e.Active && e.ID == environmentID }), err
}

// clear removes all that belongs to the open workbench.
func (w *workbench) clear() error {
	if !w.pane && !w.windowed {
		return nil
	}
	return errors.Join(w.hideResult(), w.removeSurfaces())
}

func (w *workbench) removeSurfaces() error {
	var windowErr, paneErr error
	if w.windowed {
		_, windowErr = w.link.Client().DockableWindows().Delete(inspectorWindow)
		w.windowed = !wasSent(windowErr)
	}
	if w.pane {
		_, paneErr = w.link.Client().Browser().DeletePane(treePane)
		w.pane = !wasSent(paneErr)
	}
	return errors.Join(windowErr, paneErr)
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

// say keeps the text, so that a later success can remove it from the status bar.
func (w *workbench) say(text string) error {
	w.said = text
	return tell(w.link, text)
}

func tell(link hostlink.Link, text string) error {
	_, err := link.Client().Status().SetText(text)
	return err
}

// remove takes each surface out of the desktop. The host removes only those that an add-in
// made on the thread of the host, and Flow makes none there. Commands and the environment
// stay, because the host has no call to remove them.
func (w *workbench) remove() error {
	faults := []error{w.finish(), w.clear()} // the second one is for a refused exit
	if w.menu {
		_, err := w.link.Client().UI().SetContextMenu(AddInID, menuKind, nil)
		faults = append(faults, err)
		w.menu = false
	}
	return errors.Join(faults...)
}
