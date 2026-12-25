// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/panels"
)

const (
	commandOpen            = "Flow.Open"
	commandDeleteStudy     = "Flow.DeleteStudy"
	commandRemoveCondition = "Flow.RemoveCondition"
)

// flowCommand is one command with its work. The failure is the begin of the message when the
// work has an error.
type flowCommand struct {
	id, name, tooltip string
	panel             string // of the ribbon
	everywhere        bool   // it exists also outside the workbench
	failure           string
	work              func(*studio) error
}

// The live window does not draw a ribbon of an add-in, so the context menu of the part, the
// tree, and the inspector start the same commands (ADR-0014). The panels of the ribbon follow
// the order of the design system.
var flowCommands = []flowCommand{
	{commandOpen, openLabel, "Set up and run a flow study of this part", "Study", true, failedOpen, (*studio).open},
	{panels.CommandNewStudy, "New study", "Add a flow study to this part", "Study", false, "the study cannot be made", (*studio).newStudy},
	{commandDeleteStudy, "Delete study", "Delete the selected study", "Study", false, failedDelete, (*studio).deleteStudy},
	{panels.CommandAddInlet, "Add inlet", "Click a face to let fluid into the domain", "Boundary Conditions", false, failedAdd, (*studio).addInlet},
	{panels.CommandAddOutlet, "Add outlet", "Click a face to let fluid out of the domain", "Boundary Conditions", false, failedAdd, (*studio).addOutlet},
	{commandRemoveCondition, "Remove opening", "Remove the selected inlet or outlet", "Boundary Conditions", false, failedRemove, (*studio).removeOpening},
	{panels.CommandFinish, finishLabel, "Leave the Flow workbench and hide its result", "Exit", false, failedClose, (*studio).finish},
}

// The begin of the messages that a command and a row of the tree have in common.
const (
	failedOpen   = "the workbench cannot open"
	failedClose  = "the workbench cannot close"
	failedDelete = "the study cannot be deleted"
	failedAdd    = "the opening cannot be added"
	failedRemove = "the opening cannot be removed"
	failedShow   = "the studies cannot be shown"
)

func (c flowCommand) spec() wire.CreateCommandArgs {
	spec := wire.CreateCommandArgs{
		ID: c.id, DisplayName: c.name, Tooltip: c.tooltip,
		Tab: "Flow", Category: c.panel, Placement: types.PlacementRibbon, Ribbons: []types.RibbonKey{types.PartRibbon},
	}
	if !c.everywhere {
		spec.EnvironmentID = panels.EnvironmentID
	}
	return spec
}

// menuCommands gives the command of each item in the menus of the tree. The session selects
// the row of the menu first.
var menuCommands = map[string]flowCommand{
	panels.MenuNew:    commandWith(panels.CommandNewStudy),
	panels.MenuFinish: commandWith(panels.CommandFinish),
	panels.MenuDelete: commandWith(commandDeleteStudy),
	panels.MenuRemove: commandWith(commandRemoveCondition),
	panels.MenuCopy:   {failure: "the study cannot be copied", work: (*studio).copyStudy},
}

// commandWith gives a command without work for an unknown ID, which the test of the menus finds.
func commandWith(id string) flowCommand {
	for _, c := range flowCommands {
		if c.id == id {
			return c
		}
	}
	return flowCommand{}
}
