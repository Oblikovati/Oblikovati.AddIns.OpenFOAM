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
	panel             string // of the ribbon, or "" for a command that only a button in a panel starts
	everywhere        bool   // it exists also outside the workbench
	failure           string
	work              func(*studio) error
}

// The live window does not draw a ribbon of an add-in, so the context menu of the part, the
// tree, and the inspector start the same commands (ADR-0014). The panels of the ribbon follow
// the order and the names of F01.1.
var flowCommands = []flowCommand{
	{commandOpen, openLabel, "Set up and run a flow study of this part", "Study", true, failedOpen, (*studio).open},
	{panels.CommandNewStudy, "New study", "Add a flow study to this part", "Study", false, "the study cannot be made", (*studio).newStudy},
	{panels.CommandPreviewDomain, "Preview domain", "Show the flow domain and inside point in the view", "Study", false, failedPreview, (*studio).previewDomain},
	{panels.CommandHidePreview, "Hide preview", "Remove the flow domain preview from the view", "Study", false, failedPreview, (*studio).hidePreview},
	{panels.CommandResetInsidePoint, "Reset inside point", "Use the automatic inside point again", "", false, failedPreview, (*studio).resetInsidePoint},
	{commandDeleteStudy, "Delete study", "Delete the selected study", "Study", false, failedDelete, (*studio).deleteStudy},
	{panels.CommandAddInlet, "Add inlet", "Click a face to let fluid into the domain", "Boundary Conditions", false, failedAdd, (*studio).addInlet},
	{panels.CommandAddOutlet, "Add outlet", "Click a face to let fluid out of the domain", "Boundary Conditions", false, failedAdd, (*studio).addOutlet},
	{panels.CommandAddWallCondition, "Add wall condition", "Click faces to set a slip, moving, or rotating wall", "Boundary Conditions", false, failedWall, (*studio).addWallCondition},
	{commandRemoveCondition, "Remove opening", "Remove the selected opening or wall condition", "Boundary Conditions", false, failedRemove, (*studio).removeCondition},
	{panels.CommandShowMesh, "Show mesh", "Show the mesh edges and any bad faces in the view", "Mesh", false, failedMeshView, (*studio).showMesh},
	{panels.CommandHideMesh, "Hide mesh", "Remove the mesh from the view", "Mesh", false, failedMeshView, (*studio).hideMesh},
	{panels.CommandAddLocalMesh, "Add local size", "Click faces to set a finer mesh size", "Mesh", false, failedLocalMesh, (*studio).addLocalMesh},
	{panels.CommandRemoveLocalMesh, "Remove local size", "Remove the selected local mesh size", "Mesh", false, failedRemoveLocalMesh, (*studio).removeLocalMesh},
	{panels.CommandRunRefusedMesh, "Run with this mesh", "Permit the refused mesh and run the study", "", false, failedSolve, (*studio).askRunRefusedMesh},
	{panels.CommandSolve, "Solve", "Run the selected study", "Solve", false, failedSolve, (*studio).solve},
	{panels.CommandContinue, "Continue", "Continue the last run without re-meshing", "Solve", false, failedSolve, (*studio).continueRun},
	{panels.CommandStop, "Stop", "Stop the run and keep its results", "Solve", false, failedStop, (*studio).stop},
	{panels.CommandStopOther, "Stop the other run", "Stop the run of a closed document and keep its results", "", false, failedStop, (*studio).stopOther},
	{panels.CommandQueueUp, "Move up", "Move the selected waiting study earlier in the run queue", "", false, failedQueue, (*studio).queueUp},
	{panels.CommandQueueDown, "Move down", "Move the selected waiting study later in the run queue", "", false, failedQueue, (*studio).queueDown},
	{panels.CommandCancelQueued, "Remove from queue", "Remove the selected waiting study from the run queue", "", false, failedQueue, (*studio).cancelQueued},
	{panels.CommandShowCause, "Show the cause", "Select what the last run names as its cause", "", false, failedShow, (*studio).showCause},
	{panels.CommandUseFound, "Use the found result", "Put the result on this computer into the study", "", false, failedResult, (*studio).useFound},
	{panels.CommandShow, "Show results", "Show the results of the last run", "Results & Probes", false, failedPressure, (*studio).showPressure},
	{panels.CommandHide, "Hide results", "Remove the results and their legend from the view", "Results & Probes", false, failedPressure, (*studio).hideResult},
	{panels.CommandAddSection, "Add section", "Add a section plane through the fluid", "Results & Probes", false, failedSection, (*studio).addSection},
	{panels.CommandAddStreamlines, "Add streamlines", "Add streamlines from the selected opening", "Results & Probes", false, failedStream, (*studio).addStreamlines},
	{panels.CommandAddStreamPoint, "Streamlines from point", "Click a section to start streamlines from a point or a line", "Results & Probes", false, failedStream, (*studio).addStreamPoint},
	{panels.CommandAddProbe, "Read a value", "Click a wall, section, or streamline to read its value", "Results & Probes", false, failedProbe, (*studio).addProbe},
	{panels.CommandAddForce, "Add force", "Click faces to calculate fluid forces and moments", "Results & Probes", false, failedForce, (*studio).addForce},
	{panels.CommandRemoveView, "Remove view", "Remove the selected result view", "Results & Probes", false, failedRemoveView, (*studio).removeView},
	{panels.CommandFinish, finishLabel, "Leave the Flow workbench and hide its result", "Finish", false, failedClose, (*studio).finish},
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
		Placement: types.PlacementPanelAction,
	}
	if c.panel != "" {
		spec.Placement, spec.Ribbons = types.PlacementRibbon, []types.RibbonKey{types.PartRibbon}
		spec.Tab, spec.Category = "Flow", c.panel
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
	panels.MenuRemove: {failure: failedRemove, work: (*studio).removeRow},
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
