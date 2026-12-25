// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest

import (
	"errors"
	"fmt"
	"slices"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

var seriesKinds = []types.PlotSeriesKind{
	"", types.PlotSeriesLine, types.PlotSeriesScatter, types.PlotSeriesStep, types.PlotSeriesBar, types.PlotSeriesErrorBand,
}

func checkControls(controls []wire.PanelControlSpec) error {
	for _, c := range controls {
		if err := checkControl(c); err != nil {
			return fmt.Errorf("control %q: %w", c.ID, err)
		}
		if err := checkControls(c.Children); err != nil {
			return err
		}
	}
	return nil
}

func checkControl(c wire.PanelControlSpec) error {
	if c.Kind > types.PanelProgressBar {
		return fmt.Errorf("kind %d: expected a kind from 0 to %d", c.Kind, types.PanelProgressBar)
	}
	if c.Canvas != nil {
		return errors.New("the fake desk does not check a canvas, expected a panel without one")
	}
	if c.Kind != types.PanelPlot || c.Plot == nil {
		return nil
	}
	for _, s := range c.Plot.Series {
		if err := s.Validate(); err != nil { // names the series
			return err
		}
		if err := checkSeries(s); err != nil {
			return fmt.Errorf("series %q: %w", s.ID, err)
		}
	}
	return nil
}

func checkSeries(s wire.PlotSeriesSpec) error {
	if !slices.Contains(seriesKinds, s.Kind) {
		return fmt.Errorf("kind %q: expected one of %q", s.Kind, seriesKinds[1:])
	}
	for _, column := range [][]float64{s.Y, s.YLow, s.YHigh} {
		if len(column) != 0 && len(column) != len(s.X) {
			return fmt.Errorf("%d x, %d y: expected the same number", len(s.X), len(column))
		}
	}
	return nil
}

// withPatch gives the controls with a patch in the control that has its ID.
func withPatch(controls []wire.PanelControlSpec, patch wire.PanelControlSpec) (patched []wire.PanelControlSpec, found bool) {
	return withChange(controls, patch.ID, func(c *wire.PanelControlSpec) { patchControl(c, patch) })
}

// withValue also sets an empty text, which a patch cannot do.
func withValue(controls []wire.PanelControlSpec, id, value string) (changed []wire.PanelControlSpec, found bool) {
	return withChange(controls, id, func(c *wire.PanelControlSpec) { c.Value = value })
}

// withChange changes the first control that has the ID, at each depth. It changes no list in
// place, because a test can hold the window from before.
func withChange(controls []wire.PanelControlSpec, id string, change func(*wire.PanelControlSpec)) (patched []wire.PanelControlSpec, found bool) {
	for i, c := range controls {
		if c.ID == id {
			patched = slices.Clone(controls)
			change(&patched[i])
			return patched, true
		}
		if children, found := withChange(c.Children, id, change); found {
			patched = slices.Clone(controls)
			patched[i].Children = children
			return patched, true
		}
	}
	return nil, false
}

// patchControl copies only the fields that have a value. This is the rule of the host, so a
// patch cannot clear a text and cannot set 0.
func patchControl(target *wire.PanelControlSpec, patch wire.PanelControlSpec) {
	patchTexts(target, patch)
	patchValue(&target.Kind, patch.Kind)
	patchValue(&target.CalloutSeverity, patch.CalloutSeverity)
	patchValue(&target.MaxLogLines, patch.MaxLogLines)
	patchValue(&target.Collapsed, patch.Collapsed)
	patchValue(&target.Progress, patch.Progress)
	patchValue(&target.Min, patch.Min)
	patchValue(&target.Max, patch.Max)
	patchValue(&target.Step, patch.Step)
	patchValue(&target.Enabled, patch.Enabled)
	patchValue(&target.Visible, patch.Visible)
	patchValue(&target.Plot, patch.Plot)
	patchLists(target, patch)
}

func patchTexts(target *wire.PanelControlSpec, patch wire.PanelControlSpec) {
	patchValue(&target.Text, patch.Text)
	patchValue(&target.Title, patch.Title)
	patchValue(&target.Value, patch.Value)
	patchValue(&target.Unit, patch.Unit)
	patchValue(&target.Tooltip, patch.Tooltip)
	patchValue(&target.Placeholder, patch.Placeholder)
	patchValue(&target.ValidationText, patch.ValidationText)
	patchValue(&target.CommandID, patch.CommandID)
}

func patchLists(target *wire.PanelControlSpec, patch wire.PanelControlSpec) {
	patchList(&target.Options, patch.Options)
	patchList(&target.Rows, patch.Rows)
	patchList(&target.Accepts, patch.Accepts)
	patchList(&target.Nodes, patch.Nodes)
	patchList(&target.Children, patch.Children)
	patchList(&target.LogLines, patch.LogLines)
	patchList(&target.TableColumns, patch.TableColumns)
	patchList(&target.TableRows, patch.TableRows)
}

func patchValue[V comparable](target *V, value V) {
	var none V
	if value != none {
		*target = value
	}
}

type listEntry interface {
	string | wire.PanelReferenceRow | wire.TreeNode | wire.PanelControlSpec | wire.LogLineSpec | wire.TableRow
}

func patchList[E listEntry](target *[]E, list []E) {
	if list != nil {
		*target = list
	}
}
