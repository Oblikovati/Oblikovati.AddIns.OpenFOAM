// SPDX-License-Identifier: GPL-3.0-or-later

package panels_test

import (
	"strings"
	"testing"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/panels"
)

func waitingView(selected string, items []panels.QueueItem, closedRun bool) panels.View {
	v := viewOf(readyStudy())
	v.Selected = selected
	v.Studies[0].Entry.Study.ID = selected
	v.Row = panels.StudyRow(selected)
	v.Run = panels.RunView{WaitingItems: items, ClosedRun: closedRun}
	for _, item := range items {
		v.Run.Waiting = append(v.Run.Waiting, item.StudyID)
	}
	return v
}

func TestWaitingInspectorShowsQueuePositionAndActions(t *testing.T) {
	items := []panels.QueueItem{
		{StudyID: "S2", Name: "Second"},
		{StudyID: "S3", Name: "Third"},
		{StudyID: "S4", Name: "Fourth"},
	}
	cases := []struct {
		id         string
		wantPos    string
		wantUp     bool
		wantDown   bool
		closedRun  bool
		wantStopOt bool
	}{
		{id: "S2", wantPos: "Position 1 of 3 in the run queue", wantUp: false, wantDown: true},
		{id: "S3", wantPos: "Position 2 of 3 in the run queue", wantUp: true, wantDown: true},
		{id: "S4", wantPos: "Position 3 of 3 in the run queue", wantUp: true, wantDown: false},
		{id: "S2", wantPos: "Position 1 of 3 in the run queue", wantUp: false, wantDown: true, closedRun: true, wantStopOt: true},
	}
	for _, tc := range cases {
		controls := panels.Inspector(waitingView(tc.id, items, tc.closedRun)).Controls
		state := controlOf(t, controls, "state")
		if !strings.Contains(state.Text, tc.wantPos) {
			t.Errorf("%s: got state text %q, want %q", tc.id, state.Text, tc.wantPos)
		}
		assertQueueButton(t, controls, "queueUp", panels.CommandQueueUp, tc.wantUp)
		assertQueueButton(t, controls, "queueDown", panels.CommandQueueDown, tc.wantDown)
		assertQueueButton(t, controls, "cancelQueued", panels.CommandCancelQueued, true)
		if hasStopOther := findControl(controls, "stopOther") != nil; hasStopOther != tc.wantStopOt {
			t.Errorf("%s: stopOther present=%v, want %v", tc.id, hasStopOther, tc.wantStopOt)
		}
	}
}

func assertQueueButton(t *testing.T, controls []wire.PanelControlSpec, id, cmd string, wantEnabled bool) {
	t.Helper()
	btn := controlOf(t, controls, id)
	if btn.CommandID != cmd {
		t.Errorf("%s: got command %q, want %q", id, btn.CommandID, cmd)
	}
	enabled := btn.Enabled == nil || *btn.Enabled
	if enabled != wantEnabled {
		t.Errorf("%s: got enabled=%v, want %v", id, enabled, wantEnabled)
	}
}

func TestWaitingInspectorWorksWithWaitingItemsOnly(t *testing.T) {
	v := viewOf(readyStudy())
	v.Run = panels.RunView{WaitingItems: []panels.QueueItem{{StudyID: "S2", Name: "Second"}, {StudyID: "S1", Name: "Pipe"}}}
	controls := panels.Inspector(v).Controls
	if state := controlOf(t, controls, "state"); !strings.Contains(state.Text, "Position 2 of 2 in the run queue") {
		t.Errorf("got state %q, want position 2 of 2", state.Text)
	}
	assertQueueButton(t, controls, "queueUp", panels.CommandQueueUp, true)
	assertQueueButton(t, controls, "queueDown", panels.CommandQueueDown, false)
}
