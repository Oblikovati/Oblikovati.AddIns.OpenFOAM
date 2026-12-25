// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// registerEnvironment replaces an environment with the same ID. As in the live host, it does
// not check the layout.
func (d *Desk) registerEnvironment(args wire.RegisterParallelEnvironmentArgs) error {
	spec := args.Environment
	if isBlank(spec.ID) || isBlank(spec.DisplayName) {
		return fmt.Errorf("id=%q, displayName=%q: expected both non-empty", spec.ID, spec.DisplayName)
	}
	d.environments[spec.ID] = spec
	return nil
}

func (d *Desk) activateEnvironment(args wire.ActivateParallelEnvironmentArgs) error {
	id := strings.TrimSpace(args.ID)
	if id == "" {
		return d.exitEnvironment(noArguments{})
	}
	spec, known := d.environments[id]
	if !known {
		return fmt.Errorf("id %q: expected a registered parallel environment", id)
	}
	if d.environment == "" {
		d.layoutBefore = d.layout
	}
	if spec.Layout != nil {
		d.layout = *spec.Layout
	}
	d.enter(id)
	return nil
}

// exitEnvironment is a success without an effect when no environment is active.
func (d *Desk) exitEnvironment(noArguments) error {
	if d.environment == "" {
		return nil
	}
	d.layout = d.layoutBefore
	d.enter("")
	return nil
}

// listEnvironments gives the base environment of the host and then those of the add-ins.
func (d *Desk) listEnvironments(noArguments) (wire.ListEnvironmentsResult, error) {
	listed := []wire.EnvironmentInfo{{Name: "Base", Active: d.environment == ""}}
	for _, id := range slices.Sorted(maps.Keys(d.environments)) {
		spec := d.environments[id]
		listed = append(listed, wire.EnvironmentInfo{ID: id, Name: spec.DisplayName, ExitLabel: spec.ExitLabel, Ribbons: spec.Ribbons, Active: id == d.environment})
	}
	return wire.ListEnvironmentsResult{Environments: listed}, nil
}

func (d *Desk) enter(id string) {
	d.environment = id
	announce(d, wire.EnvironmentChangedEvent{Type: wire.EventEnvironmentChanged, ID: id})
}

// Environment gives the active environment, and false when the user is in none.
//
//	environment, active := desk.Environment()
func (d *Desk) Environment() (wire.EnvironmentSpec, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	spec, active := d.environments[d.environment]
	return spec, active
}

func (d *Desk) getLayout(noArguments) (wire.WorkspaceLayoutSpec, error) { return d.layout, nil }

func (d *Desk) setLayout(args wire.SetWorkspaceLayoutArgs) error {
	if err := d.checkLayout(args.Layout); err != nil {
		return err
	}
	d.layout = args.Layout
	return nil
}

func (d *Desk) checkLayout(l wire.WorkspaceLayoutSpec) error {
	if l.ViewLayout != types.LayoutSingle {
		return fmt.Errorf("viewLayout %d: expected the single view", l.ViewLayout)
	}
	if ratio := l.ViewportSplitRatio; min(l.LeftWidthPx, l.RightWidthPx, l.BottomHeightPx) < 0 || !(ratio >= 0 && ratio < 1) {
		return fmt.Errorf("sizes [%d %d %d], viewportSplitRatio %g: expected sizes of zero or more and a ratio from 0 to below 1",
			l.LeftWidthPx, l.RightWidthPx, l.BottomHeightPx, ratio)
	}
	for _, id := range slices.Concat(l.RightWindowIDs, l.BottomWindowIDs, []string{l.ViewportSplitWindowID}) {
		if err := checkLayoutPanel(id, d.windows); err != nil {
			return err
		}
	}
	return checkLayoutPanel(l.LeftBrowserPaneID, d.panes)
}

// checkLayoutPanel accepts an empty ID, which means no panel.
func checkLayoutPanel[P panel](id string, shown map[string]P) error {
	if id == "" {
		return nil
	}
	return checkShown(id, shown)
}
