// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest_test

import (
	"encoding/json"
	"math"
	"slices"
	"testing"

	"oblikovati.org/api/client"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/hosttest"
)

// lastEvent keeps the last event of one type.
func lastEvent[E wire.ViewportPickedEvent | wire.PanelValueChangedEvent | wire.TaskPanelClosedEvent](t *testing.T, desk *hosttest.Desk) *E {
	event := new(E)
	desk.OnEvent(func(raw []byte) {
		*event = *new(E)
		if err := json.Unmarshal(raw, event); err != nil {
			t.Error(err)
		}
	})
	return event
}

func beginPick(t *testing.T, c *client.Client, args wire.BeginPickArgs) {
	t.Helper()
	if _, err := c.Interaction().BeginPick(args); err != nil {
		t.Fatal(err)
	}
}

func TestClickOnAFaceAnswersThePick(t *testing.T) {
	desk, c := workbenchDesk(t)
	got := lastEvent[wire.ViewportPickedEvent](t, desk)
	expectPanic(t, "a click without a pick", func() { desk.ClickFace("end-1") })
	beginPick(t, c, wire.BeginPickArgs{PickID: "p", Accepts: []string{"face"}, Multi: true})
	for range 2 { // the pick stays
		desk.ClickFace("end-1")
	}
	if got.PickID != "p" || got.Cancelled || got.BodyKey != "pipe" || got.FaceKey != "end-1" || math.Abs(got.Point[0]-10) > 1e-9 || math.Abs(got.Normal[0]-1) > 1e-9 {
		t.Errorf("got the event %+v, want the face end-1 at x = 10 cm", got)
	}
	expectPanic(t, "a face that is not there", func() { desk.ClickFace("end-9") })
	desk.PressEscape()
	if _, active := desk.Picking(); active || !got.Cancelled || got.PickID != "p" {
		t.Errorf("got the event %+v (active: %v), want the end of the pick", got, active)
	}
}

func TestPickOfOneObjectEndsWithTheClick(t *testing.T) {
	desk, c := workbenchDesk(t)
	got := lastEvent[wire.ViewportPickedEvent](t, desk)
	beginPick(t, c, wire.BeginPickArgs{PickID: "p"})
	if pick, active := desk.Picking(); !active || pick.PickID != "p" {
		t.Errorf("got the pick %+v (active: %v), want p", pick, active)
	}
	desk.ClickFace("bore")
	if _, active := desk.Picking(); active || got.Cancelled {
		t.Errorf("got the event %+v (active: %v), want an end without a cancel", got, active)
	}
	beginPick(t, c, wire.BeginPickArgs{PickID: "p", Accepts: []string{"pointCloud"}})
	expectPanic(t, "a pick of a different kind", func() { desk.ClickFace("bore") })
	desk.AddAssembly("Pump")
	beginPick(t, c, wire.BeginPickArgs{PickID: "p"})
	expectPanic(t, "a face of an assembly", func() { desk.ClickFace("bore") })
}

func TestUserAnswersATaskPanel(t *testing.T) {
	desk, c := workbenchDesk(t)
	typed := lastEvent[wire.PanelValueChangedEvent](t, desk)
	desk.TypeInTaskPanel("flow.opening", "speed", "2")
	if typed.WindowId != "flow.opening" || typed.ControlId != "speed" || typed.Value != "2" {
		t.Errorf("got the event %+v, want the value 2 of the speed", typed)
	}
	if panel, _ := desk.TaskPanel("flow.opening"); panel.Controls[0].Children[0].Value != "2" {
		t.Errorf("got the panel %+v, want the value 2 in it", panel)
	}
	expectPanic(t, "a control that is not there", func() { desk.TypeInTaskPanel("flow.opening", "other", "2") })
	if _, err := c.TaskPanels().Update(wire.TaskPanelSpec{ID: "flow.opening", OKDisabled: true}); err != nil {
		t.Fatal(err)
	}
	expectPanic(t, "a disabled OK", func() { desk.EndTaskPanel("flow.opening", true) })
	closed := lastEvent[wire.TaskPanelClosedEvent](t, desk)
	desk.EndTaskPanel("flow.opening", false)
	if _, open := desk.TaskPanel("flow.opening"); open || closed.ID != "flow.opening" || closed.Accepted {
		t.Errorf("got the event %+v (open: %v), want a closed panel without an OK", closed, open)
	}
	expectPanic(t, "a closed panel", func() { desk.EndTaskPanel("flow.opening", false) })
}

func TestHighlightSetsStayInTheWindow(t *testing.T) {
	desk, c := workbenchDesk(t)
	model := c.Model()
	if _, err := model.CreateHighlightSet("walls", "#38bdf8"); err != nil {
		t.Fatal(err)
	}
	for _, faces := range [][]string{{"face:0b", "face:0a"}, {"face:0a"}} {
		if set, err := model.AddHighlightItems("walls", faces); err != nil || set.Count != 2 {
			t.Errorf("got the set %+v and the error %v, want 2 faces", set, err)
		}
	}
	desk.AddPart("Elbow", smallPipe()) // the sets belong to no document
	if got, exists := desk.Highlighted("walls"); !exists || !slices.Equal(got, []string{"face:0a", "face:0b"}) {
		t.Errorf("got the faces %q (exists: %v)", got, exists)
	}
	if listed, err := model.HighlightSets(); err != nil || len(listed.Sets) != 1 || listed.Sets[0].Name != "walls" {
		t.Errorf("got the sets %+v and the error %v, want one", listed, err)
	}
	if _, err := model.DeleteHighlightSet("walls"); err != nil {
		t.Error(err)
	}
	if _, exists := desk.Highlighted("walls"); exists {
		t.Error("the set is there after its end")
	}
}
