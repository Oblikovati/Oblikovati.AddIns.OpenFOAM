// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest_test

import (
	"encoding/json"
	"testing"

	"oblikovati.org/api/client"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/hosttest"
)

func TestClickGraphicDeliversPickEvent(t *testing.T) {
	desk := hosttest.NewDesk()
	desk.AddPart("Pipe", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
	host := client.New(desk)

	_, err := host.Graphics().Set(wire.SetClientGraphicsArgs{
		ClientId: "flow.result",
		Nodes: []wire.GraphicsNode{
			{Id: "V0001", Selectable: true, Primitives: []wire.GraphicsPrimitive{{Kind: "points", Coordinates: []float64{5, 0, 0}}}},
			{Id: "walls", Selectable: true, Primitives: []wire.GraphicsPrimitive{{Kind: "points", Coordinates: []float64{0, 0, 0}}}},
			{Id: "static", Selectable: false, Primitives: []wire.GraphicsPrimitive{{Kind: "points", Coordinates: []float64{1, 0, 0}}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	var events []wire.ViewportPickedEvent
	desk.OnEvent(func(raw []byte) {
		var e wire.ViewportPickedEvent
		if err := json.Unmarshal(raw, &e); err == nil && e.Type == wire.EventViewportPicked {
			events = append(events, e)
		}
	})

	if _, err := host.Interaction().BeginPick(wire.BeginPickArgs{
		PickID: "flow.stream", Accepts: []string{"clientGraphics"}, Multi: true,
	}); err != nil {
		t.Fatal(err)
	}

	desk.ClickGraphic("flow.result", "V0001", domain.Point{5, 0.2, 0})
	if len(events) != 1 {
		t.Fatalf("got %d pick events, want 1", len(events))
	}
	got := events[0]
	if got.PickID != "flow.stream" || got.ClientGraphicsID != "flow.result" || got.NodeID != "V0001" || got.Point != [3]float64{5, 0.2, 0} {
		t.Errorf("got event %+v, want flow.stream on flow.result/V0001 at [5 0.2 0]", got)
	}
	if _, active := desk.Picking(); !active {
		t.Error("multi pick ended after first click")
	}
}

func TestClickGraphicSingleEndsPickAndPanicsOnInvalidTarget(t *testing.T) {
	desk := hosttest.NewDesk()
	desk.AddPart("Pipe", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
	host := client.New(desk)

	_, err := host.Graphics().Set(wire.SetClientGraphicsArgs{
		ClientId: "flow.result",
		Nodes: []wire.GraphicsNode{
			{Id: "V0001", Selectable: true, Primitives: []wire.GraphicsPrimitive{{Kind: "points", Coordinates: []float64{5, 0, 0}}}},
			{Id: "plain", Selectable: false, Primitives: []wire.GraphicsPrimitive{{Kind: "points", Coordinates: []float64{1, 0, 0}}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := host.Interaction().BeginPick(wire.BeginPickArgs{
		PickID: "once", Accepts: []string{"clientGraphics"},
	}); err != nil {
		t.Fatal(err)
	}
	for name, act := range map[string]func(){
		"unknown client": func() { desk.ClickGraphic("other", "V0001", domain.Point{}) },
		"unknown node":   func() { desk.ClickGraphic("flow.result", "missing", domain.Point{}) },
		"non-selectable": func() { desk.ClickGraphic("flow.result", "plain", domain.Point{}) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("%s did not panic", name)
				}
			}()
			act()
		})
	}
	desk.ClickGraphic("flow.result", "V0001", domain.Point{5, 0, 0})
	if _, active := desk.Picking(); active {
		t.Error("single pick stayed active after click")
	}
}
