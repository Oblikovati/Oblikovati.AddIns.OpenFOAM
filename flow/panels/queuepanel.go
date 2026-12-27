// SPDX-License-Identifier: GPL-3.0-or-later

package panels

import (
	"cmp"
	"fmt"
	"strings"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// waitingControls builds the queue position callout and reorder/cancel buttons for a waiting study.
func waitingControls(run RunView, studyID string) []wire.PanelControlSpec {
	pos, total := run.waitingPosition(studyID)
	up := client.PanelButton("queueUp", "Move up", CommandQueueUp)
	down := client.PanelButton("queueDown", "Move down", CommandQueueDown)
	if pos <= 1 {
		up.Enabled = new(false)
	}
	if pos == 0 || pos >= total {
		down.Enabled = new(false)
	}
	controls := []wire.PanelControlSpec{
		callout("state", waiting.badge, waitingCalloutText(run, pos, total), types.CalloutInfo),
		columns("grid.queue", []float64{1, 1}, up, down),
		client.PanelButton("cancelQueued", "Remove from queue", CommandCancelQueued),
	}
	if run.ClosedRun {
		controls = append(controls, client.PanelButton("stopOther", "Stop the other run", CommandStopOther))
	}
	return controls
}

func waitingCalloutText(run RunView, pos, total int) string {
	base := textWaiting
	if run.ClosedRun {
		base = textClosedRun
	}
	if pos <= 0 || total <= 0 {
		return base
	}
	return fmt.Sprintf("Position %d of %d in the run queue. %s", pos, total, base)
}

// waitingQueueControl builds the monitor label that lists waiting studies in queue order.
// It stays in the control list when empty so PatchOf can update it in place as studies join or move.
func waitingQueueControl(items []QueueItem) wire.PanelControlSpec {
	label := client.PanelLabel("waitingQueue", waitingQueueText(items))
	label.Visible = new(len(items) > 0)
	return label
}

func waitingQueueText(items []QueueItem) string {
	if len(items) == 0 {
		return ""
	}
	parts := make([]string, len(items))
	for i, item := range items {
		parts[i] = fmt.Sprintf("%d. %s", i+1, cmp.Or(item.Name, item.StudyID))
	}
	return "Waiting: " + strings.Join(parts, ", ")
}
