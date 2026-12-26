// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest_test

import (
	"encoding/json"
	"strings"
	"testing"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/hosttest"
)

func TestManipulatorSetRemoveAndIsolation(t *testing.T) {
	desk := hosttest.NewDesk()
	first := desk.AddPart("Pipe", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
	host := client.New(desk)

	handle := wire.ManipulatorHandleSpec{
		ID:        "position",
		Position:  types.Point{X: 5, Y: 0, Z: 0},
		Direction: &types.UnitVector{X: 1, Y: 0, Z: 0},
		Label:     "Mid",
		RadiusPx:  12,
	}
	if _, err := host.Manipulators().Set("flow.section", []wire.ManipulatorHandleSpec{handle}); err != nil {
		t.Fatalf("set handles: %v", err)
	}
	got := desk.Handles("flow.section")
	if len(got) != 1 || got[0].ID != "position" || got[0].Position != handle.Position {
		t.Fatalf("got handles %+v, want [%+v]", got, handle)
	}

	// Second document has its own handles and refuses removing doc 1's group.
	desk.AddPart("Other", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
	if got := desk.Handles("flow.section"); len(got) != 0 {
		t.Errorf("got handles %+v on second document, want none", got)
	}
	if _, err := host.Manipulators().Remove("flow.section"); err == nil || !strings.Contains(err.Error(), "flow.section") {
		t.Errorf("got %v removing unknown group on doc 2, want error naming flow.section", err)
	}

	// Back on first document, handle is still there until removed.
	desk.Activate(first)
	if len(desk.Handles("flow.section")) != 1 {
		t.Fatal("handle lost after switching back to first document")
	}
	if _, err := host.Manipulators().Remove("flow.section"); err != nil {
		t.Fatalf("remove handles: %v", err)
	}
	if len(desk.Handles("flow.section")) != 0 {
		t.Error("handle remained after Remove")
	}
	if _, err := host.Manipulators().Remove("flow.section"); err == nil {
		t.Error("second Remove succeeded, want refusal for unknown group")
	}
}

func TestManipulatorRefusesBlankIDs(t *testing.T) {
	desk := hosttest.NewDesk()
	desk.AddPart("Pipe", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
	host := client.New(desk)

	if _, err := host.Manipulators().Set("  ", []wire.ManipulatorHandleSpec{{ID: "position"}}); err == nil {
		t.Error("blank group id was accepted")
	}
	if _, err := host.Manipulators().Set("flow.section", []wire.ManipulatorHandleSpec{{ID: ""}}); err == nil {
		t.Error("blank handle id was accepted")
	}
}

func TestDragHandleSendsStartMovesAndEnd(t *testing.T) {
	desk := hosttest.NewDesk()
	desk.AddPart("Pipe", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
	host := client.New(desk)

	var events []wire.ManipulatorDragEvent
	desk.OnEvent(func(raw []byte) {
		var e wire.ManipulatorDragEvent
		if err := json.Unmarshal(raw, &e); err == nil && e.Type == wire.EventManipulatorDrag {
			events = append(events, e)
		}
	})
	_, err := host.Manipulators().Set("flow.section", []wire.ManipulatorHandleSpec{
		{ID: "position", Position: types.Point{X: 5}, Direction: &types.UnitVector{X: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}

	desk.DragHandle("flow.section", "position", domain.Point{6, 0, 0}, domain.Point{8, 0, 0})
	if len(events) != 4 {
		t.Fatalf("got %d drag events %+v, want 4 (start, move, move, end)", len(events), events)
	}
	wantPhases := []string{"start", "move", "move", "end"}
	wantX := []float64{5, 6, 8, 8}
	for i := range wantPhases {
		if events[i].Phase != wantPhases[i] || events[i].Position.X != wantX[i] || events[i].Gizmo != "flow.section" || events[i].Handle != "position" {
			t.Errorf("event[%d] = %+v, want phase %q at X=%v", i, events[i], wantPhases[i], wantX[i])
		}
	}
	if pos := desk.Handles("flow.section")[0].Position; pos.X != 8 {
		t.Errorf("got settled handle position %+v, want X=8", pos)
	}
}
