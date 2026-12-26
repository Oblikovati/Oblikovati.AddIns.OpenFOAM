// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest

import (
	"errors"
	"fmt"
	"slices"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
)

var graphicsLanes = []string{string(types.GraphicsLanePersistent), string(types.GraphicsLaneOverlay), string(types.GraphicsLanePreview)}

// Graphics gives a group of the active document in centimetres, and false when it has no
// such group.
//
//	group, drawn := desk.Graphics("flow.result")
func (d *Desk) Graphics(client string) (wire.SetClientGraphicsArgs, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.active == nil {
		return wire.SetClientGraphicsArgs{}, false
	}
	group, drawn := d.active.graphics[client]
	return group, drawn
}

// Legends gives the legends of the active document, the oldest first.
//
//	legends := desk.Legends()
func (d *Desk) Legends() []wire.ViewportLegendSpec {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.active == nil {
		return nil
	}
	return slices.Clone(d.active.legends)
}

// view is the document whose graphics the calls change.
func (d *Desk) view() (*openDocument, error) {
	if d.active == nil {
		return nil, errors.New("no document is active: expected an open document")
	}
	return d.active, nil
}

func (d *Desk) setGraphics(args wire.SetClientGraphicsArgs) (wire.SetClientGraphicsResult, error) {
	part, err := d.view()
	if err != nil {
		return wire.SetClientGraphicsResult{}, err
	}
	if args.Lane == "" {
		args.Lane = string(types.GraphicsLanePersistent)
	}
	if err := part.checkGroup(args); err != nil {
		return wire.SetClientGraphicsResult{}, err
	}
	part.graphics[args.ClientId] = args
	result := wire.SetClientGraphicsResult{ClientId: args.ClientId, NodeCount: len(args.Nodes)}
	for _, n := range args.Nodes {
		result.PrimitiveCount += len(n.Primitives)
	}
	return result, nil
}

func (part *openDocument) checkGroup(args wire.SetClientGraphicsArgs) error {
	if err := part.checkNodes(args.Nodes); err != nil {
		return err
	}
	if isBlank(args.ClientId) {
		return fmt.Errorf("clientId %q: expected a nonempty name", args.ClientId)
	}
	if !slices.Contains(graphicsLanes, args.Lane) {
		return fmt.Errorf("lane %q: expected one of %q", args.Lane, graphicsLanes)
	}
	return nil
}

// hasShape tells if the key is that of a body or of a face. The key of a selection, with
// its prefix, is not such a key.
func (part *openDocument) hasShape(key string) bool {
	return slices.ContainsFunc(part.bodies, func(b deskBody) bool {
		return b.key == key || slices.ContainsFunc(b.faces, func(f domain.Face) bool { return f.Key == key })
	})
}

// deleteGraphics is a success for an unknown group.
func (d *Desk) deleteGraphics(args wire.DeleteClientGraphicsArgs) error {
	part, err := d.view()
	if err != nil {
		return err
	}
	delete(part.graphics, args.ClientId)
	return nil
}

func (d *Desk) setLegend(args wire.SetViewportLegendArgs) error {
	part, err := d.view()
	if err != nil {
		return err
	}
	legend := args.Legend
	if err := checkLegend(legend); err != nil {
		return err
	}
	if legend.Placement == "" {
		legend.Placement = types.LegendLowerRight
	}
	if i := part.legendIndex(legend.ID); i >= 0 {
		part.legends[i] = legend
	} else {
		part.legends = append(part.legends, legend)
	}
	return nil
}

func (d *Desk) listLegends(noArguments) (wire.ListViewportLegendsResult, error) {
	part, err := d.view()
	if err != nil {
		return wire.ListViewportLegendsResult{}, err
	}
	return wire.ListViewportLegendsResult{Legends: part.legends}, nil
}

func (part *openDocument) legendIndex(id string) int {
	return slices.IndexFunc(part.legends, func(l wire.ViewportLegendSpec) bool { return l.ID == id })
}

func (d *Desk) deleteLegend(args wire.DeleteViewportLegendArgs) error {
	part, err := d.view()
	if err != nil {
		return err
	}
	i := part.legendIndex(args.ID)
	if i < 0 {
		return fmt.Errorf("id %q: expected a legend of the active document", args.ID)
	}
	part.legends = slices.Delete(part.legends, i, i+1)
	return nil
}

func checkLegend(l wire.ViewportLegendSpec) error {
	if isBlank(l.ID) || isBlank(l.Title) {
		return fmt.Errorf("id %q and title %q: expected both nonempty", l.ID, l.Title)
	}
	if err := checkLegendNumbers(l); err != nil {
		return err
	}
	if !slices.Contains([]types.LegendPlacement{"", types.LegendLowerRight, types.LegendUpperLeft}, l.Placement) {
		return fmt.Errorf("placement %q: expected one of [%q %q]", l.Placement, types.LegendLowerRight, types.LegendUpperLeft)
	}
	if l.MapperName == "" && l.Mapper == nil {
		return errors.New("no color mapper: expected mapperName or mapper")
	}
	return checkMappers(l.MapperName, l.Mapper)
}

func checkLegendNumbers(l wire.ViewportLegendSpec) error {
	if l.Min > l.Max {
		return fmt.Errorf("min %g and max %g: expected finite min <= max", l.Min, l.Max)
	}
	if l.LogScale && l.Min <= 0 {
		return fmt.Errorf("min %g with logScale: expected a positive value", l.Min)
	}
	if l.TickCount < 0 || l.TickCount > 32 {
		return fmt.Errorf("tickCount %d: expected 0 to 32", l.TickCount)
	}
	if l.DiscreteBands < 0 || l.DiscreteBands > 64 {
		return fmt.Errorf("discreteBands %d: expected 0 to 64", l.DiscreteBands)
	}
	return nil
}
