// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest_test

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/hosttest"
)

// eventLog keeps the types of the events, and the ID or the document that they name.
type eventLog struct {
	mu   sync.Mutex
	seen []string
}

func (l *eventLog) hear(raw []byte) {
	var event struct {
		Type, Document, PickID string
		ID                     json.RawMessage
		Cancelled              bool
	}
	if err := json.Unmarshal(raw, &event); err != nil {
		panic(err)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seen = append(l.seen, strings.TrimSpace(fmt.Sprint(event.Type, " ", event.Document, event.PickID, string(event.ID))))
}

func (l *eventLog) take() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	seen := l.seen
	l.seen = nil
	return seen
}

func expectEvents(t *testing.T, l *eventLog, want ...string) {
	t.Helper()
	if got := l.take(); !slices.Equal(got, want) {
		t.Errorf("got the events %q, want %q", got, want)
	}
}

func smallPipe() domain.Snapshot { return flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16) }

func TestDeskTellsWhatChanged(t *testing.T) {
	desk, log := hosttest.NewDesk(), &eventLog{}
	desk.OnEvent(log.hear)
	first := desk.AddPart("Pipe", smallPipe())
	expectEvents(t, log, "document.created Pipe1", "document.activated Pipe1")
	second := desk.AddPart("Elbow", smallPipe())
	log.take()
	desk.Activate(first)
	desk.Activate(first)
	expectEvents(t, log, "document.activated Pipe1")
	desk.ReplaceGeometry(second, smallPipe())
	expectEvents(t, log, "model.changed Elbow")

	c := client.New(desk)
	for _, id := range []string{"flow", "flow", ""} {
		if _, err := c.UI().RegisterParallelEnvironment(wire.EnvironmentSpec{ID: "flow", DisplayName: "Flow"}); err != nil {
			t.Fatal(err)
		}
		if _, err := c.UI().ActivateParallelEnvironment(id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.UI().ExitParallelEnvironment(); err != nil {
		t.Fatal(err)
	}
	expectEvents(t, log, `ui.environmentChanged "flow"`, `ui.environmentChanged "flow"`, "ui.environmentChanged")
	for _, pick := range []string{"a", "b"} {
		if _, err := c.Interaction().BeginPick(wire.BeginPickArgs{PickID: pick, Accepts: []string{"face", "surface", "clientGraphics", "pointCloud"}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.Interaction().CancelPick("b"); err != nil {
		t.Fatal(err)
	}
	expectEvents(t, log, "viewport.picked a", "viewport.picked b")
}

func TestReplacedGeometryKeepsTheOtherBodies(t *testing.T) {
	desk := hosttest.NewDesk()
	part := desk.AddPart("Pipe", smallPipe())
	desk.AddSurfaceBody(part, domain.Snapshot{BodyKey: "sheet", Faces: smallPipe().Faces[:1]})
	desk.ReplaceGeometry(part, flowtest.FluidCylinder(0.02, 0.05, 8))
	c := client.New(desk)
	listed, err := c.Body().List()
	if err != nil || len(listed.Bodies) != 2 || listed.Bodies[0].Kind != "surface" || listed.Bodies[0].Solid || listed.Bodies[1].Key != "cylinder" {
		t.Fatalf("got %+v and the error %v, want the sheet and the cylinder", listed.Bodies, err)
	}
	box, err := c.Body().RangeBox(wire.BodyRangeBoxArgs{BodyIndex: 1})
	if err != nil || !slices.Equal(box.Min, []float64{0, -1, -1}) || !slices.Equal(box.Max, []float64{5, 1, 1}) {
		t.Errorf("got the box %v and the error %v, want 5 x 2 x 2 cm", box, err)
	}
}

func TestFaceGeometryHasTheKindOfTheFace(t *testing.T) {
	snap := smallPipe()
	axis := domain.Axis{Direction: domain.Point{1, 0, 0}}
	cone := snap.Faces[0]
	cone.Key, cone.Axis, cone.Vertices = "cone", &axis, slices.Clone(cone.Vertices)
	for i, v := range cone.Vertices {
		cone.Vertices[i] = domain.Point{v[0], v[1] * (1 + v[0]), v[2] * (1 + v[0])}
	}
	snap.Faces[0].Axis = &axis
	snap.Faces = append(snap.Faces, cone)
	desk := hosttest.NewDesk()
	desk.AddPart("Pipe", snap)
	for key, want := range map[string]string{"bore": "cylinder", "cone": "cone", "outer": "bspline", "end-0": "plane", "end-1": "plane"} {
		got, err := client.New(desk).Body().FaceGeometry(wire.BodyFaceGeometryArgs{FaceKey: key})
		if err != nil || got.Surface.Kind != want {
			t.Errorf("%s: got the kind %q and the error %v, want %q", key, got.Surface.Kind, err, want)
		}
	}
}

func TestPlaneHasAPlaceAndANormal(t *testing.T) {
	desk := hosttest.NewDesk()
	desk.AddPart("Pipe", smallPipe())
	got, err := client.New(desk).Body().FaceGeometry(wire.BodyFaceGeometryArgs{FaceKey: "end-1"})
	if err != nil {
		t.Fatal(err)
	}
	plane := got.Surface
	if len(plane.Origin) != 3 || math.Abs(plane.Origin[0]-10) > 1e-9 || len(plane.Axis) != 0 {
		t.Errorf("got the origin %v and the axis %v, want a point at x = 10 cm and no axis", plane.Origin, plane.Axis)
	}
	if len(plane.Normal) != 3 || math.Abs(math.Abs(plane.Normal[0])-1) > 1e-9 {
		t.Errorf("got the normal %v, want the x direction with the length 1", plane.Normal)
	}
}

func TestUndoTakesBackTheLastRecord(t *testing.T) {
	desk, log := hosttest.NewDesk(), &eventLog{}
	part := desk.AddPart("Pipe", smallPipe())
	desk.OnEvent(log.hear)
	documents := client.New(desk).Documents()
	record := types.DocumentInterestRecord{ClientID: "a", Name: "b", ClientData: "1"}
	for _, text := range []string{"1", "2"} {
		record.ClientData = text
		if _, err := documents.AddInterest(part, record); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := documents.RemoveInterest(part, "a", "b"); err != nil {
		t.Fatal(err)
	}
	log.take()
	for _, want := range []string{"2", "1", ""} {
		desk.Undo()
		expectEvents(t, log, "model.changed Pipe")
		got, err := documents.Interests(part)
		if err != nil || (want == "") != (len(got.Interests) == 0) || (want != "" && got.Interests[0].ClientData != want) {
			t.Errorf("got %+v and the error %v, want the data %q", got.Interests, err, want)
		}
	}
	desk.Undo()
	expectEvents(t, log)
}

// speedOf gives the control "speed" of the inspector.
func speedOf(t *testing.T, desk *hosttest.Desk) wire.PanelControlSpec {
	t.Helper()
	window, exists := desk.Window("flow.inspector")
	if !exists {
		t.Fatal("got no window flow.inspector")
	}
	return window.Controls[0].Children[0]
}

func TestPatchChangesOnlyTheFieldsWithAValue(t *testing.T) {
	desk, c := workbenchDesk(t)
	before, _ := desk.Window("flow.inspector")
	enabled := false
	patch := wire.PanelControlSpec{ID: "speed", Value: "2", Kind: types.PanelTextBox, Enabled: &enabled, Options: []string{"a"}, Collapsed: true, Progress: 0.5, MaxLogLines: 7, CalloutSeverity: 1}
	want := patch
	want.Text = "Speed"
	// The second patch is empty. It cannot clear a value: this is a limit of the host.
	for _, controls := range [][]wire.PanelControlSpec{{patch}, {{ID: "speed"}}} {
		if _, err := c.DockableWindows().PatchControls("flow.inspector", controls); err != nil {
			t.Fatal(err)
		}
		if got := speedOf(t, desk); !reflect.DeepEqual(got, want) {
			t.Errorf("got the control %+v, want %+v", got, want)
		}
	}
	if before.Controls[0].Children[0].Value != "1" {
		t.Error("the patch changed the window that a test holds")
	}
}

func TestRefusedPatchChangesNothing(t *testing.T) {
	desk, c := workbenchDesk(t)
	if _, err := c.DockableWindows().PatchControls("flow.inspector", []wire.PanelControlSpec{{ID: "speed", Value: "2"}, {ID: "density"}}); err == nil {
		t.Fatal("got no error for an unknown control")
	}
	if got := speedOf(t, desk); got.Value != "1" {
		t.Errorf("got the value %q, want 1", got.Value)
	}
}

func TestDeskTellsWhenAWindowAppears(t *testing.T) {
	desk, c := workbenchDesk(t)
	log := &eventLog{}
	desk.OnEvent(log.hear)
	for _, visible := range []bool{false, false, true} {
		if _, err := c.DockableWindows().SetVisible("flow.inspector", visible); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.DockableWindows().Delete("flow.inspector"); err != nil {
		t.Fatal(err)
	}
	const changed = `dockableWindow.changed "flow.inspector"`
	expectEvents(t, log, changed, changed, changed)
	if _, exists := desk.Window("flow.inspector"); exists {
		t.Error("got a window after the delete")
	}
}

func TestDeskAcceptsAPlot(t *testing.T) {
	desk, c := workbenchDesk(t)
	plot := wire.PanelPlotSpec{Series: []wire.PlotSeriesSpec{{ID: "p", Kind: types.PlotSeriesLine, X: []float64{1, 2}, Y: []float64{3, 4}}}}
	window := wire.DockableWindowSpec{ID: "flow.monitor", Title: "Monitor", Controls: []wire.PanelControlSpec{{ID: "residuals", Kind: types.PanelPlot, Plot: &plot}}}
	if _, err := c.DockableWindows().Set(window); err != nil {
		t.Fatal(err)
	}
	if got, exists := desk.Window("flow.monitor"); !exists || !reflect.DeepEqual(got, window) {
		t.Errorf("got %+v, want %+v", got, window)
	}
}

func TestDeskKeepsTaskPanelsAndPanes(t *testing.T) {
	desk, c := workbenchDesk(t)
	if _, err := c.TaskPanels().Update(wire.TaskPanelSpec{ID: "flow.opening", WidthPx: 900}); err != nil {
		t.Fatal(err)
	}
	if panel, shown := desk.TaskPanel("flow.opening"); !shown || panel.Title != "Opening" || panel.WidthPx != 360 {
		t.Errorf("got %+v, want the old title and the largest width 360", panel)
	}
	if _, err := c.TaskPanels().Close("flow.opening"); err != nil {
		t.Fatal(err)
	}
	if pane, shown := desk.Pane("flow.tree"); !shown || pane.Nodes[0].ID != "open" {
		t.Errorf("got the pane %+v", pane)
	}
	if _, err := c.Browser().DeletePane("flow.tree"); err != nil {
		t.Fatal(err)
	}
	_, panel := desk.TaskPanel("flow.opening")
	if _, pane := desk.Pane("flow.tree"); panel || pane {
		t.Error("got a panel or a pane after its delete")
	}
}

func TestLeavingTheEnvironmentRestoresTheLayout(t *testing.T) {
	_, c := workbenchDesk(t)
	outside, inside := wire.WorkspaceLayoutSpec{LeftWidthPx: 200}, wire.WorkspaceLayoutSpec{RightWindowIDs: []string{"flow.inspector"}}
	if _, err := c.UI().SetWorkspaceLayout(outside); err != nil {
		t.Fatal(err)
	}
	if _, err := c.UI().RegisterParallelEnvironment(wire.EnvironmentSpec{ID: "flow", DisplayName: "Flow", Layout: &inside}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.UI().ActivateParallelEnvironment("flow"); err != nil {
		t.Fatal(err)
	}
	if layout, err := c.UI().WorkspaceLayout(); err != nil || !slices.Equal(layout.RightWindowIDs, inside.RightWindowIDs) {
		t.Errorf("got the layout %+v and the error %v, want that of the environment", layout, err)
	}
	if _, err := c.UI().ExitParallelEnvironment(); err != nil {
		t.Fatal(err)
	}
	if layout, err := c.UI().WorkspaceLayout(); err != nil || layout.LeftWidthPx != 200 || len(layout.RightWindowIDs) != 0 {
		t.Errorf("got the layout %+v and the error %v, want the one from before", layout, err)
	}
}

func TestDeskKeepsCommands(t *testing.T) {
	_, c := workbenchDesk(t)
	off := false
	for _, state := range []wire.SetCommandStateArgs{{ID: "Flow.Solve", Enabled: &off, DisplayName: "Solve now"}, {ID: "Flow.Solve"}} {
		if _, err := c.Commands().SetState(state); err != nil {
			t.Fatal(err)
		}
	}
	listed, err := c.Commands().List()
	if err != nil || len(listed.Commands) != 1 || listed.Commands[0].ID != "Flow.Solve" || listed.Commands[0].DisplayName != "Solve now" || listed.Commands[0].Enabled {
		t.Errorf("got %+v and the error %v, want one disabled command with the new name", listed.Commands, err)
	}
}

func TestDeskAcceptsEachPrimitiveOfTheHost(t *testing.T) {
	desk, c := workbenchDesk(t)
	primitives := []wire.GraphicsPrimitive{
		{Kind: "surface", BodyKey: "end-0", ColorToken: types.TokenChromeDanger}, {Kind: "surface", BodyKey: "pipe"},
		{Kind: "text", Text: "in", Anchor: []float64{0, 0, 0}},
		{Kind: "lines", Coordinates: make([]float64, 12), ColorBinding: "perItem", Colors: make([]float32, 8)},
		{Kind: "lineStrip", Coordinates: make([]float64, 9), ColorBinding: "perItem", Colors: make([]float32, 8)},
		{Kind: "triangleFan", Coordinates: make([]float64, 12), ColorBinding: "perItem", Colors: make([]float32, 8)},
		{Kind: "triangles", Coordinates: make([]float64, 9), Indices: []int{0, 1, 2, 2, 1, 0}, ColorBinding: "perItem", Colors: make([]float32, 8)},
		{Kind: "points", Coordinates: make([]float64, 6), ColorBinding: "perItem", Colors: make([]float32, 8)},
		{Kind: "points", Coordinates: make([]float64, 6), ColorBinding: "overall", Colors: make([]float32, 4)},
		{Kind: "triangles", Coordinates: make([]float64, 9), Scalars: []float64{1, 2, 3}, MapperName: types.ColormapViridis},
	}
	identity := []float64{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
	result, err := c.Graphics().Set(wire.SetClientGraphicsArgs{ClientId: "flow.result", Nodes: []wire.GraphicsNode{{Transform: identity, Primitives: primitives}}})
	if err != nil || result.NodeCount != 1 || result.PrimitiveCount != len(primitives) {
		t.Fatalf("got %+v and the error %v", result, err)
	}
	if group, drawn := desk.Graphics("flow.result"); !drawn || len(group.Nodes[0].Primitives) != len(primitives) || group.Lane != "persistent" {
		t.Errorf("got %+v, want all primitives in the persistent lane", group)
	}
}

// drawnDesk has one empty group and one legend in the document 1.
func drawnDesk(t *testing.T) (*hosttest.Desk, *client.Client) {
	t.Helper()
	desk, c := workbenchDesk(t)
	if _, err := c.Graphics().Set(wire.SetClientGraphicsArgs{ClientId: "flow.result"}); err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"Speed", "Pressure"} {
		if _, err := c.Graphics().SetLegend(wire.ViewportLegendSpec{ID: "flow.legend", Title: title, MapperName: types.ColormapViridis}); err != nil {
			t.Fatal(err)
		}
	}
	return desk, c
}

func expectPicture(t *testing.T, desk *hosttest.Desk, group bool, legends int) {
	t.Helper()
	if _, drawn := desk.Graphics("flow.result"); drawn != group || len(desk.Legends()) != legends {
		t.Errorf("got a group: %v, and the legends %+v; want %v and %d", drawn, desk.Legends(), group, legends)
	}
}

func TestGraphicsBelongToTheActiveDocument(t *testing.T) {
	desk, _ := drawnDesk(t)
	expectPicture(t, desk, true, 1)
	if legend := desk.Legends()[0]; legend.Title != "Pressure" || legend.Placement != types.LegendLowerRight {
		t.Errorf("got the legend %+v, want the title Pressure at the lower right", legend)
	}
	desk.AddPart("Elbow", smallPipe())
	expectPicture(t, desk, false, 0)
	desk.Activate(1)
	expectPicture(t, desk, true, 1)
}

func TestDeskDeletesGraphics(t *testing.T) {
	desk, c := drawnDesk(t)
	for range 2 { // the delete of an unknown group is a success
		if err := c.Graphics().Delete("flow.result"); err != nil {
			t.Fatal(err)
		}
	}
	expectPicture(t, desk, false, 1)
	if _, err := c.Graphics().DeleteLegend("flow.legend"); err != nil {
		t.Fatal(err)
	}
	expectPicture(t, desk, false, 0)
}

func TestEmptyDeskShowsNothing(t *testing.T) {
	desk := hosttest.NewDesk()
	desk.Undo()
	if _, shown := desk.Graphics("a"); shown || desk.Legends() != nil || len(desk.Calls()) != 0 {
		t.Error("got graphics, legends, or calls on a new desk")
	}
}

func TestFailNextFailsOneCall(t *testing.T) {
	desk, _ := workbenchDesk(t)
	desk.FailNext(wire.MethodBodyList, "first")
	desk.FailNext(wire.MethodBodyList, "second")
	from := len(desk.Calls())
	for _, want := range []string{"first", "second", ""} {
		_, err := client.New(desk).Body().List()
		if (want == "") != (err == nil) || (err != nil && err.Error() != want) {
			t.Errorf("got the error %v, want %q", err, want)
		}
	}
	if got := desk.Calls()[from:]; !slices.Equal(got, []string{"body.list", "body.list", "body.list"}) {
		t.Errorf("got the calls %q, want 3 times body.list", got)
	}
}

func TestDeskPanicsForAnUnknownDocument(t *testing.T) {
	for name, act := range map[string]func(*hosttest.Desk){
		"activate": func(d *hosttest.Desk) { d.Activate(3) },
		"replace":  func(d *hosttest.Desk) { d.ReplaceGeometry(3, smallPipe()) },
		"surface":  func(d *hosttest.Desk) { d.AddSurfaceBody(3, smallPipe()) },
	} {
		t.Run(name, func(t *testing.T) {
			desk := hosttest.NewDesk()
			defer func() {
				if text := fmt.Sprint(recover()); !strings.Contains(text, "document 3") {
					t.Errorf("got %q, want a panic that names the document 3", text)
				}
				desk.AddPart("Pipe", smallPipe()) // the desk is not locked
			}()
			act(desk)
		})
	}
}

// An event function can call the desk. The next event waits until the function returns.
func TestEventFunctionCanCallTheDesk(t *testing.T) {
	desk, log := hosttest.NewDesk(), &eventLog{}
	c := client.New(desk)
	inside := false
	desk.OnEvent(func(raw []byte) {
		if inside {
			t.Errorf("got the event %s before the function returned", raw)
		}
		inside = true
		defer func() { inside = false }()
		log.hear(raw)
		if strings.Contains(string(raw), wire.EventDocumentCreated) {
			if _, err := c.Documents().AddInterest(0, types.DocumentInterestRecord{ClientID: "a", Name: "b"}); err != nil {
				t.Error(err)
			}
		}
	})
	desk.AddPart("Pipe", smallPipe())
	expectEvents(t, log, "document.created Pipe1", "document.activated Pipe1", "model.changed Pipe")
}

func TestDeskAnswersConcurrentCalls(t *testing.T) {
	desk, log := hosttest.NewDesk(), &eventLog{}
	part := desk.AddPart("Pipe", smallPipe())
	desk.OnEvent(log.hear)
	c := client.New(desk)
	var workers sync.WaitGroup
	for i := range 8 {
		workers.Go(func() {
			for range 20 {
				_, saved := c.Documents().AddInterest(part, types.DocumentInterestRecord{ClientID: "a", Name: fmt.Sprint(i)})
				_, read := c.Body().CalculateFacets(wire.CalculateFacetsArgs{Tolerance: 0.1})
				if saved != nil || read != nil {
					t.Error(saved, read)
				}
			}
		})
	}
	workers.Wait()
	if events, calls := log.take(), desk.Calls(); len(events) != 160 || len(calls) != 320 {
		t.Errorf("got %d events and %d calls, want 160 and 320", len(events), len(calls))
	}
}
