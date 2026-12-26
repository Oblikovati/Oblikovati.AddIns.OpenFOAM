// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest

import (
	"fmt"
	"slices"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
)

// ClickGraphic clicks a selectable client graphics node of the active document at a point
// in centimetres. A single-object pick ends after the click. It panics when no active pick
// accepts clientGraphics, when no document is active, or when the client or selectable node
// does not exist.
//
//	desk.ClickGraphic("flow.result", "V0001", domain.Point{5, 0, 0})
func (d *Desk) ClickGraphic(client, node string, at domain.Point) {
	d.change(func() {
		if d.pick == nil || len(d.pick.Accepts) != 0 && !slices.Contains(d.pick.Accepts, "clientGraphics") {
			panic(fmt.Sprintf("click on graphic %q/%q meets pick %+v, expected one that accepts clientGraphics", client, node, d.pick))
		}
		d.mustHaveSelectableNode(client, node)
		announce(d, wire.ViewportPickedEvent{
			Type:             wire.EventViewportPicked,
			PickID:           d.pick.PickID,
			Point:            at,
			ClientGraphicsID: client,
			NodeID:           node,
		})
		if !d.pick.Multi {
			d.pick = nil
		}
	})
}

func (d *Desk) mustHaveSelectableNode(client, node string) {
	if d.active == nil {
		panic(fmt.Sprintf("click on graphic %q/%q: no active document, expected an open document", client, node))
	}
	group, ok := d.active.graphics[client]
	if !ok {
		panic(fmt.Sprintf("click on graphic %q/%q: client %q is not drawn on the active document", client, node, client))
	}
	i := slices.IndexFunc(group.Nodes, func(n wire.GraphicsNode) bool { return n.Id == node })
	if i < 0 {
		panic(fmt.Sprintf("click on graphic %q/%q: client %q has no node %q", client, node, client, node))
	}
	if !group.Nodes[i].Selectable {
		panic(fmt.Sprintf("click on graphic %q/%q: node %q is not selectable", client, node, node))
	}
}
