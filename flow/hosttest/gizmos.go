// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest

import (
	"fmt"
	"slices"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
)

// Handles returns a copy of the manipulator handles in group on the active document,
// or nil when no document is active or group is not set.
//
//	handles := desk.Handles("flow.section")
func (d *Desk) Handles(group string) []wire.ManipulatorHandleSpec {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.active == nil {
		return nil
	}
	return cloneHandles(d.active.handles[group])
}

// DragHandle simulates dragging handle in group through steps (in centimetres), sending
// one start event, one move event for each step, and one end event, then updating the
// handle position to the last point. It panics when the group or handle is unknown.
//
//	desk.DragHandle("flow.section", "position", domain.Point{6, 0, 0}, domain.Point{8, 0, 0})
func (d *Desk) DragHandle(group, handle string, steps ...domain.Point) {
	d.change(func() {
		idx := d.mustHandleIndex(group, handle)
		start := d.active.handles[group][idx].Position
		ctx := wire.DragContext{Start: start}
		announce(d, dragEvent(group, handle, "start", start, ctx))
		last := start
		for _, step := range steps {
			last = types.Point{X: step[0], Y: step[1], Z: step[2]}
			announce(d, dragEvent(group, handle, "move", last, ctx))
		}
		d.active.handles[group][idx].Position = last
		announce(d, dragEvent(group, handle, "end", last, ctx))
	})
}

func dragEvent(group, handle, phase string, pos types.Point, ctx wire.DragContext) wire.ManipulatorDragEvent {
	return wire.ManipulatorDragEvent{
		Type: wire.EventManipulatorDrag, Gizmo: group, Handle: handle,
		Phase: phase, Position: pos, Context: ctx,
	}
}

func (d *Desk) mustHandleIndex(group, handle string) int {
	if d.active == nil {
		panic("no active document: expected an open document with manipulator handles")
	}
	handles, ok := d.active.handles[group]
	if !ok {
		panic(fmt.Sprintf("unknown manipulator group %q: expected a group set on the active document", group))
	}
	i := slices.IndexFunc(handles, func(h wire.ManipulatorHandleSpec) bool { return h.ID == handle })
	if i < 0 {
		panic(fmt.Sprintf("unknown handle %q in group %q: expected one of %+v", handle, group, handles))
	}
	return i
}

func (d *Desk) setManipulators(args wire.SetManipulatorsArgs) error {
	part, err := d.view()
	if err != nil {
		return err
	}
	if isBlank(args.ID) {
		return fmt.Errorf("id %q: expected a nonempty manipulator group id", args.ID)
	}
	for i, h := range args.Handles {
		if isBlank(h.ID) {
			return fmt.Errorf("handles[%d].id %q: expected a nonempty handle id", i, h.ID)
		}
	}
	part.handles[args.ID] = cloneHandles(args.Handles)
	return nil
}

func (d *Desk) removeManipulators(args wire.RemoveManipulatorsArgs) error {
	part, err := d.view()
	if err != nil {
		return err
	}
	if _, ok := part.handles[args.ID]; !ok {
		return fmt.Errorf("unknown manipulator group %q: expected a group set on the active document", args.ID)
	}
	delete(part.handles, args.ID)
	return nil
}

func cloneHandles(handles []wire.ManipulatorHandleSpec) []wire.ManipulatorHandleSpec {
	if handles == nil {
		return nil
	}
	copied := slices.Clone(handles)
	for i, h := range copied {
		if h.Direction != nil {
			dir := *h.Direction
			copied[i].Direction = &dir
		}
	}
	return copied
}
