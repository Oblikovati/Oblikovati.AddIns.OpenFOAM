// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest

import (
	"fmt"
	"slices"

	"oblikovati.org/api/wire"
)

var pickKinds = []string{"face", "surface", "clientGraphics", "pointCloud"}

// beginPick ends the pick before it, because the window has one pick for all add-ins.
func (d *Desk) beginPick(args wire.BeginPickArgs) error {
	if isBlank(args.PickID) {
		return fmt.Errorf("pickId %q: expected a nonempty name", args.PickID)
	}
	for _, kind := range args.Accepts {
		if !slices.Contains(pickKinds, kind) {
			return fmt.Errorf("accepts %q: expected one of %q, because the viewport draws no other pickable kind", kind, pickKinds)
		}
	}
	d.endPick()
	d.pick = &args
	return nil
}

func (d *Desk) cancelPick(args wire.CancelPickArgs) error {
	if d.pick == nil {
		return fmt.Errorf("pickId %q: expected the active pick, but no pick is active", args.PickID)
	}
	if d.pick.PickID != args.PickID {
		return fmt.Errorf("pickId %q: expected the active pick %q", args.PickID, d.pick.PickID)
	}
	d.endPick()
	return nil
}

func (d *Desk) endPick() {
	if d.pick == nil {
		return
	}
	announce(d, wire.ViewportPickedEvent{Type: wire.EventViewportPicked, PickID: d.pick.PickID, Cancelled: true})
	d.pick = nil
}
