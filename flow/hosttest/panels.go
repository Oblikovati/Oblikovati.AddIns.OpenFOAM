// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest

import (
	"fmt"
	"maps"
	"slices"

	"oblikovati.org/api/wire"
)

// panel is each part of the window that an add-in names by an ID.
type panel interface {
	wire.BrowserPaneSpec | wire.DockableWindowSpec | wire.TaskPanelSpec
}

func checkShown[P panel](id string, shown map[string]P) error {
	if _, known := shown[id]; !known {
		return fmt.Errorf("panel %q: expected one of %q", id, slices.Sorted(maps.Keys(shown)))
	}
	return nil
}

func checkNames(id, title string) error {
	if isBlank(id) || isBlank(title) {
		return fmt.Errorf("id %q, title %q: expected both with text", id, title)
	}
	return nil
}

func lookUp[P panel](d *Desk, id string, shown map[string]P) (P, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	found, known := shown[id]
	return found, known
}

// Pane gives a browser pane, and false when no such pane exists.
//
//	pane, shown := desk.Pane("flow.tree")
func (d *Desk) Pane(id string) (wire.BrowserPaneSpec, bool) { return lookUp(d, id, d.panes) }

// Window gives a dockable window with the patches until now. A window that is not visible
// also exists.
//
//	window, exists := desk.Window("flow.inspector")
func (d *Desk) Window(id string) (wire.DockableWindowSpec, bool) { return lookUp(d, id, d.windows) }

// TaskPanel gives an open task panel, and false when no such panel is open.
//
//	panel, open := desk.TaskPanel("flow.opening")
func (d *Desk) TaskPanel(id string) (wire.TaskPanelSpec, bool) { return lookUp(d, id, d.taskPanels) }

func (d *Desk) setPane(args wire.SetBrowserPaneArgs) error {
	if err := checkNames(args.Pane.ID, args.Pane.Title); err != nil {
		return err
	}
	if err := checkNodeIDs(args.Pane.Nodes, map[string]bool{}); err != nil {
		return err
	}
	d.panes[args.Pane.ID] = args.Pane
	return nil
}

func checkNodeIDs(nodes []wire.BrowserNodeSpec, known map[string]bool) error {
	for _, n := range nodes {
		if isBlank(n.ID) || known[n.ID] {
			return fmt.Errorf("node %q with the label %q: expected an ID that no other node of the pane has", n.ID, n.Label)
		}
		known[n.ID] = true
		if err := checkNodeIDs(n.Children, known); err != nil {
			return err
		}
	}
	return nil
}

func (d *Desk) deletePane(args wire.DeleteBrowserPaneArgs) error {
	if err := checkShown(args.ID, d.panes); err != nil {
		return err
	}
	delete(d.panes, args.ID)
	return nil
}

func (d *Desk) setWindow(args wire.SetDockableWindowArgs) error {
	window := args.Window
	if err := checkNames(window.ID, window.Title); err != nil {
		return err
	}
	if err := checkControls(window.Controls); err != nil {
		return err
	}
	d.storeWindow(window)
	return nil
}

// storeWindow sends an event only when the window appears or disappears.
func (d *Desk) storeWindow(window wire.DockableWindowSpec) {
	wasVisible := d.windows[window.ID].Visible
	d.windows[window.ID] = window
	if wasVisible != window.Visible {
		announce(d, wire.DockableWindowChangedEvent{Type: wire.EventDockableWindowChanged, ID: window.ID, Visible: window.Visible})
	}
}

func (d *Desk) setWindowVisible(args wire.SetDockableWindowVisibleArgs) error {
	if err := checkShown(args.ID, d.windows); err != nil {
		return err
	}
	window := d.windows[args.ID]
	window.Visible = args.Visible
	d.storeWindow(window)
	return nil
}

func (d *Desk) deleteWindow(args wire.DeleteDockableWindowArgs) error {
	if err := d.setWindowVisible(wire.SetDockableWindowVisibleArgs{ID: args.ID, Visible: false}); err != nil {
		return err
	}
	delete(d.windows, args.ID)
	return nil
}

// patchWindow changes nothing when one control is unknown. It does not patch task panels.
func (d *Desk) patchWindow(args wire.PatchDockableWindowControlsArgs) error {
	if err := checkControls(args.Controls); err != nil {
		return err
	}
	if err := checkShown(args.WindowId, d.windows); err != nil {
		return err
	}
	window := d.windows[args.WindowId]
	for _, patch := range args.Controls {
		patched, found := withPatch(window.Controls, patch)
		if !found {
			return fmt.Errorf("window %q: control %q: expected a control of the window", args.WindowId, patch.ID)
		}
		window.Controls = patched
	}
	d.windows[args.WindowId] = window
	return nil
}

// setWindowValue stores the value and tells it, as for each key of the user. The host does
// not check the value.
func (d *Desk) setWindowValue(args wire.SetDockableWindowValueArgs) error {
	if err := checkShown(args.WindowId, d.windows); err != nil {
		return err
	}
	window := d.windows[args.WindowId]
	changed, found := withValue(window.Controls, args.ControlId, args.Value)
	if !found {
		return fmt.Errorf("window %q: control %q: expected a control of the window", args.WindowId, args.ControlId)
	}
	window.Controls = changed
	d.windows[args.WindowId] = window
	announce(d, wire.PanelValueChangedEvent{Type: wire.EventPanelValueChanged, WindowId: args.WindowId, ControlId: args.ControlId, Value: args.Value})
	return nil
}

func (d *Desk) showTaskPanel(args wire.ShowTaskPanelArgs) error {
	if err := checkNames(args.Panel.ID, args.Panel.Title); err != nil {
		return err
	}
	return d.storeTaskPanel(args.Panel)
}

// updateTaskPanel replaces all but an empty title.
func (d *Desk) updateTaskPanel(args wire.UpdateTaskPanelArgs) error {
	if err := checkShown(args.Panel.ID, d.taskPanels); err != nil {
		return err
	}
	if isBlank(args.Panel.Title) {
		args.Panel.Title = d.taskPanels[args.Panel.ID].Title
	}
	return d.storeTaskPanel(args.Panel)
}

func (d *Desk) storeTaskPanel(panel wire.TaskPanelSpec) error {
	if err := checkControls(panel.Controls); err != nil {
		return err
	}
	if panel.WidthPx != 0 {
		panel.WidthPx = min(max(panel.WidthPx, 264), 360)
	}
	d.taskPanels[panel.ID] = panel
	return nil
}

func (d *Desk) closeTaskPanel(args wire.CloseTaskPanelArgs) error {
	if err := checkShown(args.ID, d.taskPanels); err != nil {
		return err
	}
	delete(d.taskPanels, args.ID)
	return nil
}
