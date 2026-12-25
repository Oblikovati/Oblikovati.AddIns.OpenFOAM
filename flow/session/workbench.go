// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"errors"
	"fmt"
	"reflect"
	"slices"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/hostlink"
	"oblikovati.org/flow/flow/panels"
)

// The names of the parts of Flow in the desktop that no panel names.
const (
	resultGraphics = "flow.result"
	resultLegend   = "flow.legend"

	menuKind    = "document"
	partType    = "part"
	openLabel   = "Open Flow workbench"
	finishLabel = "Finish Flow"
)

// workbench is what the user sees of Flow. A surface counts as shown after each call that went
// to the host, because a call that failed or got no answer can also have an effect.
type workbench struct {
	link                 hostlink.Link
	pane, menu, windowed bool   // the surfaces that can be in the desktop
	inside               bool   // the environment of Flow is the active one
	shut                 bool   // the user closed the inspector
	said                 string // the last message of Flow in the status bar

	tree          wire.BrowserPaneSpec // what the surfaces must show
	inspector     wire.DockableWindowSpec
	sentTree      wire.BrowserPaneSpec // what the host has, or empty when that is not known
	sentInspector wire.DockableWindowSpec

	drawings
	monitorWindow
}

func wasSent(err error) bool { return !errors.Is(err, errNotSent) }

// registration gives the steps of the start. They do not depend on each other. None of them
// shows a surface: a pane that is made here floats over the Home page, or covers the Model
// browser.
func (w *workbench) registration() []func() error {
	return []func() error{w.addMenu, w.addCommands, w.addEnvironment}
}

// fill sets the content of the surfaces. It sends nothing.
func (w *workbench) fill(v panels.View) { w.tree, w.inspector = panels.Tree(v), panels.Inspector(v) }

// show sends what is different from the content of the host.
func (w *workbench) show(v panels.View) error {
	w.fill(v)
	if !w.inside {
		return nil
	}
	return errors.Join(w.showPane(), w.showInspector())
}

func (w *workbench) showPane() error {
	if w.pane && reflect.DeepEqual(w.tree, w.sentTree) {
		return nil
	}
	_, err := w.link.Client().Browser().SetPane(w.tree)
	w.pane = w.pane || wasSent(err)
	w.sentTree = wire.BrowserPaneSpec{}
	if err == nil {
		w.sentTree = w.tree
	}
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
		if slices.ContainsFunc(listed.Commands, func(c wire.CommandInfo) bool { return c.ID == command.id }) {
			continue
		}
		_, err := w.link.Client().Commands().Create(command.spec())
		faults = append(faults, err)
	}
	return errors.Join(faults...)
}

func (w *workbench) addEnvironment() error {
	_, err := w.link.Client().UI().RegisterParallelEnvironment(wire.EnvironmentSpec{
		ID: panels.EnvironmentID, DisplayName: "Flow", Description: "Flow studies of a part", ExitLabel: finishLabel,
		Ribbons: []types.RibbonKey{types.PartRibbon},
		Layout: &wire.WorkspaceLayoutSpec{
			EnvironmentID: panels.EnvironmentID, LeftBrowserPaneID: panels.TreePane,
			RightWindowIDs: []string{panels.InspectorWindow}, RightActiveID: panels.InspectorWindow, RightWidthPx: panels.InspectorWidth,
		},
	})
	return err
}

func (w *workbench) addMenu() error {
	_, err := w.link.Client().UI().SetContextMenu(AddInID, menuKind, []wire.ContextMenuItemSpec{{Label: openLabel, CommandID: commandOpen}})
	w.menu = w.menu || wasSent(err)
	return err
}

// open enters the workbench with this content. In an open workbench it shows each surface
// again, because the user can close the inspector, and the button to finish is on it.
func (w *workbench) open(v panels.View) error {
	w.fill(v)
	if w.inside {
		return w.showSurfaces()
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
	_, err := w.link.Client().UI().ActivateParallelEnvironment(panels.EnvironmentID)
	w.inside = err == nil
	return err
}

// showSurfaces sends all, also when Flow sent the same before: a different program can have
// removed a surface.
func (w *workbench) showSurfaces() error {
	w.sentTree, w.sentInspector, w.shut = wire.BrowserPaneSpec{}, wire.DockableWindowSpec{}, false
	w.sentMonitor, w.unwatched = wire.DockableWindowSpec{}, false
	if err := w.showPane(); err != nil {
		return err
	}
	return w.showInspector()
}

// showInspector does nothing for a window that the user closed: a new content would open it.
func (w *workbench) showInspector() error {
	if w.shut || w.windowed && reflect.DeepEqual(w.inspector, w.sentInspector) {
		return nil
	}
	_, err := w.link.Client().DockableWindows().Set(w.inspector)
	w.windowed = w.windowed || wasSent(err)
	w.sentInspector = wire.DockableWindowSpec{}
	if err == nil {
		w.sentInspector = w.inspector
	}
	return err
}

// changedByUser tells if a control is in the window. The host now has a text there that Flow did
// not send, so the next content goes out in any case.
func (w *workbench) changedByUser(control string) bool {
	if !w.inside || !hasControl(w.inspector.Controls, control) {
		return false
	}
	w.sentInspector = wire.DockableWindowSpec{}
	return true
}

func hasControl(controls []wire.PanelControlSpec, id string) bool {
	return slices.ContainsFunc(controls, func(c wire.PanelControlSpec) bool { return c.ID == id || hasControl(c.Children, id) })
}

// reopenInspector is for a select in the tree: the user wants to see the selected thing.
func (w *workbench) reopenInspector() {
	if w.shut {
		w.shut, w.sentInspector = false, wire.DockableWindowSpec{}
	}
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

// follow is for a different program, which can also enter or leave the environment of Flow. It
// tells if the environment was entered, and the caller then fills the surfaces. The event can
// be older than the last command of Flow, so it is only a reason to ask the host. The host
// tells each change, so an event that agrees needs no question.
func (w *workbench) follow(told string) (entered bool, err error) {
	if (told == panels.EnvironmentID) == w.inside {
		return false, nil
	}
	active, err := w.isActive()
	if err != nil || active == w.inside {
		return false, err
	}
	w.inside = active
	if active {
		return true, nil
	}
	return false, w.clear()
}

// hasPart tells if a part is open, also behind a different document.
func (w *workbench) hasPart() (bool, error) {
	listed, err := w.link.Client().Documents().List()
	return slices.ContainsFunc(listed.Documents, func(d wire.DocumentInfo) bool { return d.Type == partType }), err
}

func (w *workbench) isActive() (bool, error) {
	listed, err := w.link.Client().Ribbon().Environments()
	return slices.ContainsFunc(listed.Environments, func(e wire.EnvironmentInfo) bool { return e.Active && e.ID == panels.EnvironmentID }), err
}

// clear removes all that belongs to the open workbench.
func (w *workbench) clear() error {
	if !w.pane && !w.windowed && !w.watched {
		return nil
	}
	return errors.Join(w.clearDrawings(), w.hideResult(), w.removeSurfaces())
}

func (w *workbench) removeSurfaces() error {
	var windowErr, paneErr error
	if w.windowed {
		_, windowErr = w.link.Client().DockableWindows().Delete(panels.InspectorWindow)
		w.windowed = !wasSent(windowErr)
	}
	if w.pane {
		_, paneErr = w.link.Client().Browser().DeletePane(panels.TreePane)
		w.pane = !wasSent(paneErr)
	}
	return errors.Join(windowErr, paneErr, w.removeMonitor())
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
