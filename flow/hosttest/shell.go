// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest

import (
	"fmt"
	"slices"

	"oblikovati.org/api/wire"
)

// menuPlace is one kind of node of the Model browser, and the add-in that has rows there.
type menuPlace struct{ addIn, kind string }

// menuKinds are the nodes with a context menu. The empty kind means all of them.
var menuKinds = []string{"", "document", "feature", "sketch", "body", "workplane", "workaxis", "workpoint"}

// ContextMenu gives the rows of an add-in in the context menu of one kind of node, and nil
// when it has none.
//
//	rows := desk.ContextMenu("com.oblikovati.flow", "document")
func (d *Desk) ContextMenu(addIn, kind string) []wire.ContextMenuItemSpec {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.menus[menuPlace{addIn, kind}]
}

// setContextMenu replaces the rows. An empty list removes them.
func (d *Desk) setContextMenu(args wire.SetContextMenuArgs) error {
	incomplete := func(row wire.ContextMenuItemSpec) bool { return isBlank(row.Label) || isBlank(row.CommandID) }
	if isBlank(args.AddIn) || slices.ContainsFunc(args.Items, incomplete) {
		return fmt.Errorf("addin=%q, items=%v: expected the add-in, and a label and a commandId for each item", args.AddIn, args.Items)
	}
	if !slices.Contains(menuKinds, args.Kind) {
		return fmt.Errorf("kind=%q: expected one of %q", args.Kind, menuKinds)
	}
	place := menuPlace{args.AddIn, args.Kind}
	if len(args.Items) == 0 {
		delete(d.menus, place)
		return nil
	}
	d.menus[place] = args.Items
	return nil
}

// StatusText gives the text of the status bar.
//
//	text := desk.StatusText()
func (d *Desk) StatusText() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.statusText
}

func (d *Desk) setStatusText(args wire.SetStatusTextArgs) error {
	d.statusText = args.Text
	return nil
}
