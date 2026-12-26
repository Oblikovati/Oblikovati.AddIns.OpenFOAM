// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"oblikovati.org/api/wire"
)

// highlightSet is an outline around faces. The sets belong to the window and not to a document,
// and they stay after an add-in ends.
type highlightSet struct {
	color string
	items []string
}

var hexColor = regexp.MustCompile("^#?[0-9a-fA-F]{6}$")

// Highlighted gives the references of a highlight set in their order, and false when the window
// has no such set.
//
//	faces, exists := desk.Highlighted("flow.selection")
func (d *Desk) Highlighted(name string) ([]string, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	set, exists := d.highlights[name]
	return slices.Clone(set.items), exists
}

func (d *Desk) createHighlightSet(args wire.CreateHighlightSetArgs) (wire.HighlightSetInfo, error) {
	name := strings.TrimSpace(args.Name)
	if name == "" {
		return wire.HighlightSetInfo{}, errors.New("name must not be empty")
	}
	if _, exists := d.highlights[name]; exists {
		return wire.HighlightSetInfo{}, fmt.Errorf("highlight set %q already exists", name)
	}
	if !hexColor.MatchString(strings.TrimSpace(args.Color)) {
		return wire.HighlightSetInfo{}, fmt.Errorf("color %q: expected #rrggbb hex string", args.Color)
	}
	d.highlights[name] = highlightSet{color: args.Color}
	return wire.HighlightSetInfo{Name: name, Color: args.Color}, nil
}

// addHighlightItems does not check the references. The live host tells only in the status bar
// that it cannot show one.
func (d *Desk) addHighlightItems(args wire.HighlightSetItemsArgs) (wire.HighlightSetInfo, error) {
	set, exists := d.highlights[args.Name]
	if !exists {
		return wire.HighlightSetInfo{}, unknownHighlightSet(args.Name)
	}
	set.items = append(set.items, args.Refs...)
	slices.Sort(set.items)
	set.items = slices.Compact(set.items)
	d.highlights[args.Name] = set
	return wire.HighlightSetInfo{Name: args.Name, Color: set.color, Count: len(set.items)}, nil
}

func (d *Desk) deleteHighlightSet(args wire.HighlightSetRefArgs) error {
	if _, exists := d.highlights[args.Name]; !exists {
		return unknownHighlightSet(args.Name)
	}
	delete(d.highlights, args.Name)
	return nil
}

func (d *Desk) listHighlightSets(noArguments) (wire.ListHighlightSetsResult, error) {
	var listed []wire.HighlightSetInfo
	for name, set := range d.highlights {
		listed = append(listed, wire.HighlightSetInfo{Name: name, Color: set.color, Count: len(set.items)})
	}
	slices.SortFunc(listed, func(a, b wire.HighlightSetInfo) int { return strings.Compare(a.Name, b.Name) })
	return wire.ListHighlightSetsResult{Sets: listed}, nil
}

func unknownHighlightSet(name string) error { return fmt.Errorf("no highlight set %q", name) }
