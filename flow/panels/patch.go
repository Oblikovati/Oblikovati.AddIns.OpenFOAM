// SPDX-License-Identifier: GPL-3.0-or-later

package panels

import (
	"reflect"

	"oblikovati.org/api/wire"
)

// PatchOf gives the controls of a window that are different from the window before. It is false
// when a patch cannot make the change: the host reads an empty value in a patch as "no change",
// and a patch makes no new control. The caller must then set the full window.
//
//	changed, possible := panels.PatchOf(panels.Monitor(before), panels.Monitor(after))
func PatchOf(before, after wire.DockableWindowSpec) (changed []wire.PanelControlSpec, possible bool) {
	was, is := before.Controls, after.Controls
	before.Controls, after.Controls = nil, nil
	if !reflect.DeepEqual(before, after) {
		return nil, false
	}
	return changedControls(was, is)
}

func changedControls(was, is []wire.PanelControlSpec) (changed []wire.PanelControlSpec, possible bool) {
	if len(was) != len(is) {
		return nil, false
	}
	for i := range is {
		part, ok := changeOf(was[i], is[i])
		if !ok {
			return nil, false
		}
		changed = append(changed, part...)
	}
	return changed, true
}

// changeOf looks into a container, so that a patch has only the parts that changed.
func changeOf(was, is wire.PanelControlSpec) ([]wire.PanelControlSpec, bool) {
	if was.ID != is.ID || losesValue(was, is) {
		return nil, false
	}
	below, isPossible := changedControls(was.Children, is.Children)
	was.Children, is.Children = nil, nil
	if !isPossible || reflect.DeepEqual(was, is) {
		return below, isPossible
	}
	return append(below, is), true
}

// losesValue tells if a field with a value has none any more.
func losesValue(was, is wire.PanelControlSpec) bool {
	before, after := reflect.ValueOf(was), reflect.ValueOf(is)
	for i := range before.NumField() {
		if after.Field(i).IsZero() && !before.Field(i).IsZero() {
			return true
		}
	}
	return false
}
