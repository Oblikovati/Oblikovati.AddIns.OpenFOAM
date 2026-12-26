// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest

import (
	"encoding/json"
	"fmt"

	"oblikovati.org/api/wire"
)

// answer serves one method of the host.
type answer func(d *Desk, method string, req []byte) ([]byte, error)

var methods = map[string]answer{
	wire.MethodDocumentsList:           answers((*Desk).listDocuments),
	wire.MethodDocumentsListInterests:  answers((*Desk).listInterests),
	wire.MethodDocumentsAddInterest:    does((*Desk).addInterest),
	wire.MethodDocumentsRemoveInterest: does((*Desk).removeInterest),

	wire.MethodBodyList:            answers((*Desk).listBodies),
	wire.MethodBodyRangeBox:        answers((*Desk).rangeBox),
	wire.MethodBodyCalculateFacets: answers((*Desk).calculateFacets),
	wire.MethodBodyFaceGeometry:    answers((*Desk).faceGeometry),

	wire.MethodCommandsList:     answers((*Desk).listCommands),
	wire.MethodCommandsCreate:   does((*Desk).createCommand),
	wire.MethodCommandsExecute:  does((*Desk).executeCommand),
	wire.MethodCommandsSetState: does((*Desk).setCommandState),

	wire.MethodUIRegisterParallelEnvironment: does((*Desk).registerEnvironment),
	wire.MethodUIActivateParallelEnvironment: does((*Desk).activateEnvironment),
	wire.MethodUIExitParallelEnvironment:     does((*Desk).exitEnvironment),
	wire.MethodUIListEnvironments:            answers((*Desk).listEnvironments),
	wire.MethodUISetWorkspaceLayout:          does((*Desk).setLayout),
	wire.MethodUIGetWorkspaceLayout:          answers((*Desk).getLayout),
	wire.MethodUISetContextMenu:              does((*Desk).setContextMenu),
	wire.MethodStatusSetText:                 does((*Desk).setStatusText),

	wire.MethodBrowserSetPane:               does((*Desk).setPane),
	wire.MethodBrowserDeletePane:            does((*Desk).deletePane),
	wire.MethodDockableWindowsSet:           does((*Desk).setWindow),
	wire.MethodDockableWindowsSetVisible:    does((*Desk).setWindowVisible),
	wire.MethodDockableWindowsSetValue:      does((*Desk).setWindowValue),
	wire.MethodDockableWindowsPatchControls: does((*Desk).patchWindow),
	wire.MethodDockableWindowsDelete:        does((*Desk).deleteWindow),
	wire.MethodTaskPanelShow:                does((*Desk).showTaskPanel),
	wire.MethodTaskPanelUpdate:              does((*Desk).updateTaskPanel),
	wire.MethodTaskPanelClose:               does((*Desk).closeTaskPanel),

	wire.MethodPromptsShow:    answers((*Desk).showPrompt),
	wire.MethodModelSelection: answers((*Desk).selected),

	wire.MethodModelHighlightSetCreate:   answers((*Desk).createHighlightSet),
	wire.MethodModelHighlightSetAddItems: answers((*Desk).addHighlightItems),
	wire.MethodModelHighlightSetDelete:   does((*Desk).deleteHighlightSet),
	wire.MethodModelHighlightSetList:     answers((*Desk).listHighlightSets),

	wire.MethodClientGraphicsSet:          answers((*Desk).setGraphics),
	wire.MethodClientGraphicsDelete:       does((*Desk).deleteGraphics),
	wire.MethodClientGraphicsSetLegend:    does((*Desk).setLegend),
	wire.MethodClientGraphicsDeleteLegend: does((*Desk).deleteLegend),
	wire.MethodClientGraphicsListLegends:  answers((*Desk).listLegends),

	wire.MethodInteractionBeginPick:  does((*Desk).beginPick),
	wire.MethodInteractionCancelPick: does((*Desk).cancelPick),

	wire.MethodManipulatorsSet:    does((*Desk).setManipulators),
	wire.MethodManipulatorsRemove: does((*Desk).removeManipulators),
}

type noArguments struct{}

// request is each argument type that the desk reads.
type request interface {
	noArguments |
		wire.ListDocumentInterestsArgs | wire.AddDocumentInterestArgs | wire.RemoveDocumentInterestArgs |
		wire.BodyRangeBoxArgs | wire.CalculateFacetsArgs | wire.BodyFaceGeometryArgs |
		wire.CreateCommandArgs | wire.SetCommandStateArgs | wire.ExecuteCommandArgs |
		wire.RegisterParallelEnvironmentArgs | wire.ActivateParallelEnvironmentArgs | wire.SetWorkspaceLayoutArgs |
		wire.SetContextMenuArgs | wire.SetStatusTextArgs |
		wire.SetBrowserPaneArgs | wire.DeleteBrowserPaneArgs |
		wire.SetDockableWindowArgs | wire.SetDockableWindowVisibleArgs | wire.SetDockableWindowValueArgs | wire.PatchDockableWindowControlsArgs | wire.DeleteDockableWindowArgs |
		wire.ShowTaskPanelArgs | wire.UpdateTaskPanelArgs | wire.CloseTaskPanelArgs |
		wire.SetClientGraphicsArgs | wire.DeleteClientGraphicsArgs | wire.SetViewportLegendArgs | wire.DeleteViewportLegendArgs |
		wire.BeginPickArgs | wire.CancelPickArgs | wire.ShowPromptArgs |
		wire.CreateHighlightSetArgs | wire.HighlightSetItemsArgs | wire.HighlightSetRefArgs |
		wire.SetManipulatorsArgs | wire.RemoveManipulatorsArgs
}

// reply is each result type that the desk writes.
type reply interface {
	wire.OKResult |
		wire.ListDocumentsResult | wire.ListDocumentInterestsResult |
		wire.BodyListResult | wire.BodyRangeBoxResult | wire.FacetSetResult | wire.BodyFaceGeometryResult |
		wire.ListCommandsResult | wire.WorkspaceLayoutSpec | wire.ListEnvironmentsResult | wire.SetClientGraphicsResult | wire.ListViewportLegendsResult |
		wire.ShowPromptResult | wire.SelectionResult | wire.HighlightSetInfo | wire.ListHighlightSetsResult
}

// answers makes an answer from a method of the desk that gives a result.
func answers[Q request, R reply](act func(*Desk, Q) (R, error)) answer {
	return func(d *Desk, method string, raw []byte) ([]byte, error) {
		args, err := decode[Q](raw)
		if err != nil {
			return nil, fmt.Errorf("method %q request %q: expected its canonical JSON argument object: %w", method, raw, err)
		}
		result, err := act(d, args)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", method, err)
		}
		return json.Marshal(result)
	}
}

// does makes an answer from a method of the desk that only succeeds or fails.
func does[Q request](act func(*Desk, Q) error) answer {
	return answers(func(d *Desk, args Q) (wire.OKResult, error) {
		return wire.OKResult{OK: true}, act(d, args)
	})
}

// decode accepts an empty request, because some methods have no arguments.
func decode[Q request](raw []byte) (Q, error) {
	var args Q
	if len(raw) == 0 {
		return args, nil
	}
	err := json.Unmarshal(raw, &args)
	return args, err
}
