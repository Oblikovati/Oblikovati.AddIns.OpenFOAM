// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest

import (
	"fmt"
	"slices"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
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

// Picking gives the pick that waits for the user, and false when there is none.
//
//	pick, active := desk.Picking()
func (d *Desk) Picking() (wire.BeginPickArgs, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.pick == nil {
		return wire.BeginPickArgs{}, false
	}
	return *d.pick, true
}

// ClickFace clicks a face of the active part in the view. A pick of one object ends without a
// cancel. It panics when no pick accepts a face, or when the part has no such face.
//
//	desk.ClickFace("0a1b2c")
func (d *Desk) ClickFace(key string) {
	d.change(func() {
		if d.pick == nil || len(d.pick.Accepts) != 0 && !slices.Contains(d.pick.Accepts, "face") {
			panic(fmt.Sprintf("the click on the face %q meets the pick %+v, expected one that accepts a face", key, d.pick))
		}
		picked := d.mustHaveFace(key)
		picked.Type, picked.PickID = wire.EventViewportPicked, d.pick.PickID
		announce(d, picked)
		if !d.pick.Multi {
			d.pick = nil
		}
	})
}

// mustHaveFace gives the event of a click on the first triangle of a face.
func (d *Desk) mustHaveFace(key string) wire.ViewportPickedEvent {
	part, err := d.activePart()
	if err != nil {
		panic(fmt.Sprintf("click on the face %q: %v, expected an active part", key, err))
	}
	for _, b := range part.bodies {
		i := slices.IndexFunc(b.faces, func(f domain.Face) bool { return f.Key == key })
		if i >= 0 {
			point, normal := firstTriangle(b.faces[i])
			return wire.ViewportPickedEvent{BodyKey: b.key, FaceKey: key, Point: point, Normal: normal}
		}
	}
	panic(fmt.Sprintf("the active part has no face %q, expected one of its bodies", key))
}

func firstTriangle(f domain.Face) (center, normal domain.Point) {
	t := f.Triangles[0]
	corners := []domain.Point{f.Vertices[t[0]], f.Vertices[t[1]], f.Vertices[t[2]]}
	for _, corner := range corners {
		for axis := range center {
			center[axis] += corner[axis] / 3
		}
	}
	normal, _ = planeNormal(domain.Face{Vertices: corners, Triangles: [][3]int{{0, 1, 2}}})
	return center, normal
}

// PressEscape ends the active pick, as the key does. The key closes no task panel.
//
//	desk.PressEscape()
func (d *Desk) PressEscape() { d.change(d.endPick) }

func (d *Desk) endPick() {
	if d.pick == nil {
		return
	}
	announce(d, wire.ViewportPickedEvent{Type: wire.EventViewportPicked, PickID: d.pick.PickID, Cancelled: true})
	d.pick = nil
}
