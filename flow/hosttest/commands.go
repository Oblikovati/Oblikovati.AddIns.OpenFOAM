// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

const maxIconBytes = 16 * 1024

// commandID has two or more parts with a dot between them. A hyphen is not possible.
var commandID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_]*(\.[A-Za-z0-9][A-Za-z0-9_]*)+$`)

var ribbonKeys = []types.RibbonKey{
	"", types.ZeroDocRibbon, types.PartRibbon, types.AssemblyRibbon, types.DrawingRibbon,
	types.PresentationRibbon, types.IFeaturesRibbon, types.UnknownDocumentRibbon,
}

// listCommands gives only the commands of add-ins. The live host also has its own.
func (d *Desk) listCommands(noArguments) (wire.ListCommandsResult, error) {
	return wire.ListCommandsResult{Commands: d.commands}, nil
}

func (d *Desk) createCommand(args wire.CreateCommandArgs) error {
	if err := checkCommand(args); err != nil {
		return err
	}
	if d.commandIndex(args.ID) >= 0 {
		return fmt.Errorf("command %q: already registered", args.ID)
	}
	d.commands = append(d.commands, wire.CommandInfo{
		ID: args.ID, DisplayName: args.DisplayName, Ribbon: args.Ribbon, Tab: args.Tab, Category: args.Category,
		Environment: args.Environment, Alias: args.Alias, Tooltip: args.Tooltip, TooltipTitle: args.TooltipTitle,
		TooltipExpanded: args.TooltipExpanded, Icon: args.Icon, IconSVG: args.IconSVG, IconSmallSVG: args.IconSmallSVG,
		ButtonStyle: args.ButtonStyle, Placement: args.Placement, Ribbons: args.Ribbons, EnvironmentID: args.EnvironmentID,
		Enabled: true,
	})
	return nil
}

func checkCommand(args wire.CreateCommandArgs) error {
	if isBlank(args.ID) || isBlank(args.DisplayName) {
		return fmt.Errorf("id=%q, displayName=%q: expected both non-empty", args.ID, args.DisplayName)
	}
	for _, key := range append([]types.RibbonKey{args.Ribbon}, args.Ribbons...) {
		if !slices.Contains(ribbonKeys, key) {
			return fmt.Errorf("ribbon %q: expected one of %q", key, ribbonKeys)
		}
	}
	for _, icon := range []string{args.IconSVG, args.IconSmallSVG} {
		if len(icon) > maxIconBytes {
			return fmt.Errorf("icon of %d bytes: expected at most %d bytes", len(icon), maxIconBytes)
		}
	}
	if !commandID.MatchString(args.ID) {
		return fmt.Errorf("command id %q: expected non-empty dotted segments (e.g. \"Sketch.Line\")", args.ID)
	}
	return nil
}

func isBlank(text string) bool { return strings.TrimSpace(text) == "" }

func (d *Desk) commandIndex(id string) int {
	return slices.IndexFunc(d.commands, func(c wire.CommandInfo) bool { return c.ID == id })
}

func (d *Desk) setCommandState(args wire.SetCommandStateArgs) error {
	i := d.commandIndex(args.ID)
	if i < 0 {
		return fmt.Errorf("command %q: not found in catalog", args.ID)
	}
	if args.Enabled != nil {
		d.commands[i].Enabled = *args.Enabled
	}
	if !isBlank(args.DisplayName) {
		d.commands[i].DisplayName = args.DisplayName
	}
	return nil
}

// executeCommand tells the start before it checks the command. The host does the same, so an
// add-in also hears the start of a disabled command.
func (d *Desk) executeCommand(args wire.ExecuteCommandArgs) error {
	announce(d, wire.CommandStartedEvent{Type: wire.EventCommandStarted, Command: args.ID})
	err := d.checkStart(args.ID)
	announce(d, commandEndedEvent{Type: wire.EventCommandEnded, Command: args.ID, Failed: err != nil})
	return err
}

func (d *Desk) checkStart(id string) error {
	i := d.commandIndex(id)
	if i < 0 {
		return fmt.Errorf("command %q: not found in catalog", id)
	}
	if !d.commands[i].Enabled {
		return fmt.Errorf("command %q: currently disabled", id)
	}
	return nil
}
