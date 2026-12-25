// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest

import (
	"fmt"
	"slices"

	"oblikovati.org/api/wire"
)

// SelectNode selects a row of a browser pane, as a click of the user does. It panics for a
// row that is not in the pane.
//
//	desk.SelectNode("flow.tree", "study/SABC/fluid")
func (d *Desk) SelectNode(pane, node string) {
	d.change(func() {
		d.mustHaveNode(pane, node)
		announce(d, wire.BrowserNodeEvent{Type: wire.EventBrowserNode, Pane: pane, Node: node, Gesture: "select"})
	})
}

// ChooseNodeMenu chooses an item in the context menu of a row. It panics for an item that the
// user cannot choose.
//
//	desk.ChooseNodeMenu("flow.tree", "flow", "finish")
func (d *Desk) ChooseNodeMenu(pane, node, item string) {
	d.change(func() {
		menu := d.mustHaveNode(pane, node).Menu
		if !slices.ContainsFunc(menu, func(m wire.BrowserMenuItem) bool { return m.ID == item && !m.Disabled }) {
			panic(fmt.Sprintf("the row %q has the menu %+v, expected the item %q in it", node, menu, item))
		}
		announce(d, wire.BrowserNodeEvent{Type: wire.EventBrowserNode, Pane: pane, Node: node, Gesture: "menu", MenuItem: item})
	})
}

func (d *Desk) mustHaveNode(pane, id string) wire.BrowserNodeSpec {
	node, found := findNode(d.panes[pane].Nodes, id)
	if !found {
		panic(fmt.Sprintf("the pane %q has no row %q, expected one of %+v", pane, id, d.panes[pane].Nodes))
	}
	return node
}

func findNode(nodes []wire.BrowserNodeSpec, id string) (wire.BrowserNodeSpec, bool) {
	for _, n := range nodes {
		if n.ID == id {
			return n, true
		}
		if found, ok := findNode(n.Children, id); ok {
			return found, true
		}
	}
	return wire.BrowserNodeSpec{}, false
}
