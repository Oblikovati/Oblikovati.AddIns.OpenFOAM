// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest_test

import (
	"errors"
	"math"
	"strings"
	"testing"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/hosttest"
)

// workbenchDesk has a part, a command, a pane, a window, and a task panel.
func workbenchDesk(t *testing.T) (*hosttest.Desk, *client.Client) {
	t.Helper()
	desk := hosttest.NewDesk()
	desk.AddPart("Pipe", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
	c := client.New(desk)
	controls := []wire.PanelControlSpec{{ID: "group", Kind: types.PanelGroup, Children: []wire.PanelControlSpec{{ID: "speed", Text: "Speed", Value: "1"}}}}
	for _, err := range []error{
		failure(c.Commands().Create(wire.CreateCommandArgs{ID: "Flow.Solve", DisplayName: "Solve"})),
		failure(c.Browser().SetPane(wire.BrowserPaneSpec{ID: "flow.tree", Title: "Flow", Nodes: []wire.BrowserNodeSpec{{ID: "open"}}})),
		failure(c.DockableWindows().Set(wire.DockableWindowSpec{ID: "flow.inspector", Title: "Inspector", Visible: true, Controls: controls})),
		failure(c.TaskPanels().Show(wire.TaskPanelSpec{ID: "flow.opening", Title: "Opening", Controls: controls})),
		failure(c.UI().RegisterParallelEnvironment(wire.EnvironmentSpec{ID: "com.oblikovati.flow.workbench", DisplayName: "Flow"})),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	return desk, c
}

// reply is each result type of the client calls in these tests.
type reply interface {
	wire.OKResult | wire.SetClientGraphicsResult | wire.FacetSetResult | wire.BodyFaceGeometryResult | wire.BodyRangeBoxResult |
		wire.ListDocumentInterestsResult | wire.ShowPromptResult | wire.HighlightSetInfo
}

// failure drops the result of a client call.
func failure[R reply](_ R, err error) error { return err }

// refusal is one rule of the host: the call must fail with the text.
type refusal struct {
	rule, text string
	call       func(c *client.Client) error
}

func TestDeskRefusesWhatTheHostRefuses(t *testing.T) {
	for _, rules := range [][]refusal{commandRefusals(), panelRefusals(), patchRefusals(), layoutRefusals(), pickRefusals(), highlightRefusals(), graphicsRefusals(), legendRefusals(), documentRefusals(), shellRefusals()} {
		for _, r := range rules {
			_, c := workbenchDesk(t)
			if err := r.call(c); err == nil || !strings.Contains(err.Error(), r.text) {
				t.Errorf("%s: got the error %v, want the text %q", r.rule, err, r.text)
			}
		}
	}
}

func commandRefusals() []refusal {
	create := func(rule, text string, args wire.CreateCommandArgs) refusal {
		return refusal{rule, text, func(c *client.Client) error { return failure(c.Commands().Create(args)) }}
	}
	return []refusal{
		create("second command with one ID", "already registered", wire.CreateCommandArgs{ID: "Flow.Solve", DisplayName: "Solve"}),
		create("command ID with a hyphen", "expected non-empty dotted segments", wire.CreateCommandArgs{ID: "Flow.New-Study", DisplayName: "New"}),
		create("command ID without a dot", "expected non-empty dotted segments", wire.CreateCommandArgs{ID: "Solve", DisplayName: "Solve"}),
		create("command ID with an empty part", "expected non-empty dotted segments", wire.CreateCommandArgs{ID: "Flow.", DisplayName: "Solve"}),
		create("command without a name", "expected both non-empty", wire.CreateCommandArgs{ID: "Flow.Stop"}),
		create("unknown ribbon", "expected one of", wire.CreateCommandArgs{ID: "Flow.Stop", DisplayName: "Stop", Ribbon: "Flow"}),
		create("unknown ribbon in the list", "expected one of", wire.CreateCommandArgs{ID: "Flow.Stop", DisplayName: "Stop", Ribbons: []types.RibbonKey{"Part", "Flow"}}),
		create("large icon", "expected at most 16384 bytes", wire.CreateCommandArgs{ID: "Flow.Stop", DisplayName: "Stop", IconSVG: strings.Repeat("x", 16385)}),
		create("large small icon", "expected at most 16384 bytes", wire.CreateCommandArgs{ID: "Flow.Stop", DisplayName: "Stop", IconSmallSVG: strings.Repeat("x", 16385)}),
		{"state of an unknown command", "not found in catalog", func(c *client.Client) error {
			return failure(c.Commands().SetState(wire.SetCommandStateArgs{ID: "Flow.Stop"}))
		}},
	}
}

func panelRefusals() []refusal {
	window := func(rule, text string, w wire.DockableWindowSpec) refusal {
		return refusal{rule, text, func(c *client.Client) error { return failure(c.DockableWindows().Set(w)) }}
	}
	pane := func(rule string, nodes ...wire.BrowserNodeSpec) refusal {
		return refusal{rule, "expected an ID that no other node of the pane has", func(c *client.Client) error {
			return failure(c.Browser().SetPane(wire.BrowserPaneSpec{ID: "p", Title: "P", Nodes: nodes}))
		}}
	}
	control := func(c wire.PanelControlSpec) wire.DockableWindowSpec {
		group := wire.PanelControlSpec{ID: "g", Kind: types.PanelGroup, Children: []wire.PanelControlSpec{c}}
		return wire.DockableWindowSpec{ID: "w", Title: "W", Controls: []wire.PanelControlSpec{group}}
	}
	plot := func(series wire.PlotSeriesSpec) wire.DockableWindowSpec {
		return control(wire.PanelControlSpec{ID: "p", Kind: types.PanelPlot, Plot: &wire.PanelPlotSpec{Series: []wire.PlotSeriesSpec{series}}})
	}
	return []refusal{
		window("window without a title", "expected both with text", wire.DockableWindowSpec{ID: "w"}),
		window("unknown control kind", "expected a kind from 0 to 22", control(wire.PanelControlSpec{ID: "x", Kind: 23})),
		window("plot with different lengths", "expected the same number", plot(wire.PlotSeriesSpec{ID: "s", X: []float64{1, 2}, Y: []float64{1}})),
		window("plot with too few keys", "control \"p\": plot series \"s\": got 1 keys for 2 points", plot(wire.PlotSeriesSpec{ID: "s", X: []float64{1, 2}, Y: []float64{1, 2}, Keys: []string{"a"}})),
		window("unknown series", "expected one of", plot(wire.PlotSeriesSpec{ID: "s", Kind: "pie"})),
		window("canvas", "the fake desk does not check a canvas", control(wire.PanelControlSpec{ID: "c", Kind: types.PanelCanvas2D, Canvas: &wire.PanelCanvas2DSpec{}})),
		pane("two nodes with one ID", wire.BrowserNodeSpec{ID: "a", Children: []wire.BrowserNodeSpec{{ID: "a"}}}),
		pane("node without an ID", wire.BrowserNodeSpec{Label: "A"}),
		{"pane without a title", "expected both with text", func(c *client.Client) error {
			return failure(c.Browser().SetPane(wire.BrowserPaneSpec{ID: "p"}))
		}},
		{"unknown pane", "expected one of", func(c *client.Client) error { return failure(c.Browser().DeletePane("p")) }},
		{"value in an unknown window", "expected one of", func(c *client.Client) error { return failure(c.DockableWindows().SetValue("w", "speed", "1")) }},
		{"value of an unknown control", "expected a control of the window", func(c *client.Client) error {
			return failure(c.DockableWindows().SetValue("flow.inspector", "density", "1"))
		}},
		{"question without a button", "one or more buttons", func(c *client.Client) error {
			return failure(c.Messages().ShowPrompt(wire.ShowPromptArgs{ID: "q", Message: "Delete?"}))
		}},
		{"unknown window", "expected one of", func(c *client.Client) error { return failure(c.DockableWindows().Delete("w")) }},
		{"visibility of an unknown window", "expected one of", func(c *client.Client) error { return failure(c.DockableWindows().SetVisible("w", true)) }},
		{"task panel without a title", "expected both with text", func(c *client.Client) error { return failure(c.TaskPanels().Show(wire.TaskPanelSpec{ID: "t"})) }},
		{"task panel with an unknown control kind", "expected a kind from 0 to 22", func(c *client.Client) error {
			return failure(c.TaskPanels().Show(wire.TaskPanelSpec{ID: "t", Title: "T", Controls: []wire.PanelControlSpec{{Kind: 99}}}))
		}},
		{"update of an unknown task panel", "expected one of", func(c *client.Client) error { return failure(c.TaskPanels().Update(wire.TaskPanelSpec{ID: "t"})) }},
		{"update with an unknown control kind", "expected a kind from 0 to 22", func(c *client.Client) error {
			return failure(c.TaskPanels().Update(wire.TaskPanelSpec{ID: "flow.opening", Controls: []wire.PanelControlSpec{{Kind: 99}}}))
		}},
		{"close of an unknown task panel", "expected one of", func(c *client.Client) error { return failure(c.TaskPanels().Close("t")) }},
	}
}

func patchRefusals() []refusal {
	patch := func(rule, text, window string, controls ...wire.PanelControlSpec) refusal {
		return refusal{rule, text, func(c *client.Client) error { return failure(c.DockableWindows().PatchControls(window, controls)) }}
	}
	return []refusal{
		patch("patch with an unknown control", "expected a control of the window", "flow.inspector", wire.PanelControlSpec{ID: "speed"}, wire.PanelControlSpec{ID: "density"}),
		patch("patch of an unknown window", "expected one of", "w", wire.PanelControlSpec{ID: "speed"}),
		patch("patch of a task panel", "expected one of", "flow.opening", wire.PanelControlSpec{ID: "speed"}),
		patch("patch with an unknown kind", "expected a kind from 0 to 22", "flow.inspector", wire.PanelControlSpec{ID: "speed", Kind: 23}),
	}
}

func layoutRefusals() []refusal {
	layout := func(rule, text string, l wire.WorkspaceLayoutSpec) refusal {
		return refusal{rule, text, func(c *client.Client) error { return failure(c.UI().SetWorkspaceLayout(l)) }}
	}
	return []refusal{
		layout("layout with an unknown window", "expected one of", wire.WorkspaceLayoutSpec{RightWindowIDs: []string{"flow.inspector", "flow.monitor"}}),
		layout("layout with an unknown window below", "expected one of", wire.WorkspaceLayoutSpec{BottomWindowIDs: []string{"flow.monitor"}}),
		layout("layout with an unknown split window", "expected one of", wire.WorkspaceLayoutSpec{ViewportSplitWindowID: "flow.monitor"}),
		layout("layout with an unknown pane", "expected one of", wire.WorkspaceLayoutSpec{LeftBrowserPaneID: "flow.inspector"}),
		layout("layout with a negative size", "expected sizes of zero or more", wire.WorkspaceLayoutSpec{RightWidthPx: -1}),
		layout("layout with a full split", "expected sizes of zero or more", wire.WorkspaceLayoutSpec{ViewportSplitRatio: 1}),
		layout("layout with more views", "expected the single view", wire.WorkspaceLayoutSpec{ViewLayout: types.LayoutFour}),
		{"environment without a name", "expected both non-empty", func(c *client.Client) error {
			return failure(c.UI().RegisterParallelEnvironment(wire.EnvironmentSpec{ID: "x"}))
		}},
		{"unknown environment", "expected a registered parallel environment", func(c *client.Client) error {
			return failure(c.UI().ActivateParallelEnvironment("x"))
		}},
	}
}

func pickRefusals() []refusal {
	pick := func(kind string) refusal {
		return refusal{"pick of the kind " + kind, "expected one of", func(c *client.Client) error {
			return failure(c.Interaction().BeginPick(wire.BeginPickArgs{PickID: "p", Accepts: []string{"face", kind}}))
		}}
	}
	return []refusal{
		pick("edge"), pick("vertex"), pick("loop"), pick("body"),
		{"pick without an ID", "expected a nonempty name", func(c *client.Client) error {
			return failure(c.Interaction().BeginPick(wire.BeginPickArgs{PickID: " "}))
		}},
		{"cancel of a pick that is not active", "expected the active pick", func(c *client.Client) error {
			return failure(c.Interaction().CancelPick("p"))
		}},
	}
}

func highlightRefusals() []refusal {
	create := func(rule, text, name, color string) refusal {
		return refusal{rule, text, func(c *client.Client) error {
			first := failure(c.Model().CreateHighlightSet("walls", "#38bdf8"))
			return errors.Join(first, failure(c.Model().CreateHighlightSet(name, color)))
		}}
	}
	return []refusal{
		create("second set with one name", "already exists", "walls", "#38bdf8"),
		create("set without a name", "must not be empty", " ", "#38bdf8"),
		create("color with a name", "expected #rrggbb", "inlets", "teal"),
		{"faces of an unknown set", "no highlight set", func(c *client.Client) error {
			return failure(c.Model().AddHighlightItems("walls", []string{"face:0a"}))
		}},
		{"delete of an unknown set", "no highlight set", func(c *client.Client) error {
			return failure(c.Model().DeleteHighlightSet("walls"))
		}},
	}
}

// triangle is a valid primitive that a rule changes.
func triangle(change func(p *wire.GraphicsPrimitive)) wire.GraphicsPrimitive {
	p := wire.GraphicsPrimitive{Kind: "triangles", Coordinates: []float64{0, 0, 0, 1, 0, 0, 0, 1, 0}}
	change(&p)
	return p
}

func graphicsRefusals() []refusal {
	nodes := func(rule, text string, nodes ...wire.GraphicsNode) refusal {
		return refusal{rule, text, func(c *client.Client) error {
			return failure(c.Graphics().Set(wire.SetClientGraphicsArgs{ClientId: "flow.result", Nodes: nodes}))
		}}
	}
	shape := func(rule, text string, change func(p *wire.GraphicsPrimitive)) refusal {
		return nodes(rule, text, wire.GraphicsNode{Primitives: []wire.GraphicsPrimitive{triangle(change)}})
	}
	rules := []refusal{
		nodes("two nodes with one ID", "expected a different id for each node", wire.GraphicsNode{Id: "a"}, wire.GraphicsNode{Id: "a"}),
		nodes("node opacity", "expected 0 to 1", wire.GraphicsNode{Opacity: 2}),
		nodes("component key", "not supported yet", wire.GraphicsNode{ComponentKey: "c"}),
		nodes("short matrix", "expected 16 finite cells", wire.GraphicsNode{Transform: []float64{1}}),
		nodes("matrix with a projection", "expected [0, 0, 0, 1]", wire.GraphicsNode{Transform: make([]float64, 16)}),
		{"group without a name", "expected a nonempty name", func(c *client.Client) error { return failure(c.Graphics().Set(wire.SetClientGraphicsArgs{})) }},
		{"unknown lane", "expected one of", func(c *client.Client) error {
			return failure(c.Graphics().Set(wire.SetClientGraphicsArgs{ClientId: "a", Lane: "top"}))
		}},
	}
	for _, r := range primitiveRules {
		rules = append(rules, shape(r.rule, r.text, r.change))
	}
	return rules
}

var primitiveRules = []struct {
	rule, text string
	change     func(p *wire.GraphicsPrimitive)
}{
	{"NaN coordinate", "NaN", func(p *wire.GraphicsPrimitive) { p.Coordinates[0] = math.NaN() }},
	{"infinite scalar", "Inf", func(p *wire.GraphicsPrimitive) { p.Scalars = []float64{0, 0, math.Inf(1)} }},
	{"opacity", "expected 0 to 1", func(p *wire.GraphicsPrimitive) { p.Opacity = -1 }},
	{"unknown kind", "expected one of", func(p *wire.GraphicsPrimitive) { p.Kind = "quads" }},
	{"image", "the view draws no image", func(p *wire.GraphicsPrimitive) { p.Kind = "image" }},
	{"texture", "the view draws no image", func(p *wire.GraphicsPrimitive) { p.TextureCoords = []float64{0, 0} }},
	{"line type", "lineType", func(p *wire.GraphicsPrimitive) { p.LineType = "wavy" }},
	{"point style", "pointStyle", func(p *wire.GraphicsPrimitive) { p.PointStyle = "star" }},
	{"line weight", "expected 0 or a positive size", func(p *wire.GraphicsPrimitive) { p.LineWeight = -1 }},
	{"line space", "expected screen space", func(p *wire.GraphicsPrimitive) { p.LineSpace = types.ModelSpace }},
	{"incomplete vertex", "expected 3 finite numbers for each vertex", func(p *wire.GraphicsPrimitive) { p.Coordinates = p.Coordinates[:8] }},
	{"index outside", "expected 0 to 3, exclusive", func(p *wire.GraphicsPrimitive) { p.Indices = []int{0, 1, 3} }},
	{"negative index", "expected 0 to 3, exclusive", func(p *wire.GraphicsPrimitive) { p.Indices = []int{0, 1, -1} }},
	{"incomplete triangle", "expected a multiple of 3", func(p *wire.GraphicsPrimitive) { p.Indices = []int{0, 1} }},
	{"incomplete line", "expected a multiple of 2", func(p *wire.GraphicsPrimitive) { p.Kind = "lines" }},
	{"normals", "expected 3, or 3 for each", func(p *wire.GraphicsPrimitive) { p.Normals = []float64{0, 0} }},
	{"scalars", "expected one finite number for each", func(p *wire.GraphicsPrimitive) { p.Scalars = []float64{1} }},
	{"mapper name", "expected a registered or built-in color mapper", func(p *wire.GraphicsPrimitive) { p.MapperName = "jet" }},
	{"mapper with 1 value", "expected 2 or more values", func(p *wire.GraphicsPrimitive) {
		p.ColorMapper = &wire.GraphicsColorMapper{Values: []float64{1}, Colors: make([]float32, 4)}
	}},
	{"mapper order", "ascending order", func(p *wire.GraphicsPrimitive) {
		p.ColorMapper = &wire.GraphicsColorMapper{Values: []float64{1, 0}, Colors: make([]float32, 8)}
	}},
	{"mapper color", "expected 0 to 1", func(p *wire.GraphicsPrimitive) {
		p.ColorMapper = &wire.GraphicsColorMapper{Values: []float64{0, 1}, Colors: []float32{0, 0, 0, 0, 0, 0, 0, 255}}
	}},
	{"color cells", "expected 4 for each color", func(p *wire.GraphicsPrimitive) { p.Color = []float32{1, 0, 0} }},
	{"color range", "expected 0 to 1", func(p *wire.GraphicsPrimitive) { p.Color = []float32{255, 0, 0, 1} }},
	{"vertex colors", "expected 4 for each color", func(p *wire.GraphicsPrimitive) { p.Colors = make([]float32, 8) }},
	{"item colors", "expected 4 for each color", func(p *wire.GraphicsPrimitive) { p.ColorBinding, p.Colors = "perItem", make([]float32, 8) }},
	{"color binding", "colorBinding", func(p *wire.GraphicsPrimitive) { p.ColorBinding = "perFace" }},
	{"label without a place", "expected 3 finite coordinates", func(p *wire.GraphicsPrimitive) { p.Kind = "text" }},
	{"label that turns", "a label that faces the view", func(p *wire.GraphicsPrimitive) {
		p.Kind, p.Behavior = "text", types.NoTransformBehaviors
	}},
	{"surface without a key", "expected the reference key", func(p *wire.GraphicsPrimitive) { p.Kind = "surface" }},
	{"surface with a session key", "expected a bodyKey", func(p *wire.GraphicsPrimitive) { p.Kind, p.TransientKey = "surface", 4 }},
	{"surface with a selection text", "of the active part", func(p *wire.GraphicsPrimitive) { p.Kind, p.BodyKey = "surface", "face:end-0" }},
	{"curve on a face", "of the active part", func(p *wire.GraphicsPrimitive) { p.Kind, p.BodyKey = "curve", "end-0" }},
}

func legendRefusals() []refusal {
	legend := func(rule, text string, change func(l *wire.ViewportLegendSpec)) refusal {
		l := wire.ViewportLegendSpec{ID: "flow.legend", Title: "Pressure", MapperName: types.ColormapViridis, Max: 1}
		change(&l)
		return refusal{"legend: " + rule, text, func(c *client.Client) error { return failure(c.Graphics().SetLegend(l)) }}
	}
	return []refusal{
		legend("no title", "expected both nonempty", func(l *wire.ViewportLegendSpec) { l.Title = "" }),
		legend("range", "expected finite min <= max", func(l *wire.ViewportLegendSpec) { l.Min = 2 }),
		legend("log scale", "expected a positive value", func(l *wire.ViewportLegendSpec) { l.LogScale = true }),
		legend("ticks", "tickCount 33: expected 0 to 32", func(l *wire.ViewportLegendSpec) { l.TickCount = 33 }),
		legend("bands", "discreteBands -1: expected 0 to 64", func(l *wire.ViewportLegendSpec) { l.DiscreteBands = -1 }),
		legend("placement", "expected one of", func(l *wire.ViewportLegendSpec) { l.Placement = "center" }),
		legend("no map", "expected mapperName or mapper", func(l *wire.ViewportLegendSpec) { l.MapperName = "" }),
		legend("unknown map", "expected a registered or built-in color mapper", func(l *wire.ViewportLegendSpec) { l.MapperName = "jet" }),
		legend("bad map", "expected 2 or more values", func(l *wire.ViewportLegendSpec) { l.Mapper = &wire.GraphicsColorMapper{} }),
		{"legend: unknown", "expected a legend of the active document", func(c *client.Client) error { return failure(c.Graphics().DeleteLegend("x")) }},
	}
}

func documentRefusals() []refusal {
	interest := func(rule, text string, record types.DocumentInterestRecord) refusal {
		return refusal{rule, text, func(c *client.Client) error { return failure(c.Documents().AddInterest(1, record)) }}
	}
	facets := func(rule, text string, body int, tolerance float64) refusal {
		return refusal{rule, text, func(c *client.Client) error {
			return failure(c.Body().CalculateFacets(wire.CalculateFacetsArgs{BodyIndex: body, Tolerance: tolerance}))
		}}
	}
	face := func(rule, text string, body int, key string) refusal {
		return refusal{rule, text, func(c *client.Client) error {
			return failure(c.Body().FaceGeometry(wire.BodyFaceGeometryArgs{BodyIndex: body, FaceKey: key}))
		}}
	}
	return []refusal{
		interest("record without a name", "expected nonempty client ID and name", types.DocumentInterestRecord{ClientID: "a"}),
		interest("record strength", "expected 0, 68865 or 68866", types.DocumentInterestRecord{ClientID: "a", Name: "b", InterestType: 1}),
		{"records of an unknown document", "document 9: not open", func(c *client.Client) error { return failure(c.Documents().Interests(9)) }},
		{"record of an unknown document", "document 9: not open", func(c *client.Client) error {
			return failure(c.Documents().AddInterest(9, types.DocumentInterestRecord{ClientID: "a", Name: "b"}))
		}},
		{"unknown record", "expected an existing pair", func(c *client.Client) error { return failure(c.Documents().RemoveInterest(1, "a", "b")) }},
		facets("facets without a tolerance", "expected a finite positive length", 0, 0),
		facets("facets of an unknown body", "existing body index 1", 1, 0.1),
		facets("facets of a negative index", "non-negative index", -1, 0.1),
		face("unknown face", "no face with key", 0, "edge"),
		face("face of an unknown body", "0 <= index < 1", 1, "bore"),
		{"box of an unknown body", "existing body index 4", func(c *client.Client) error { return failure(c.Body().RangeBox(wire.BodyRangeBoxArgs{BodyIndex: 4})) }},
	}
}

func TestDeskWithoutADocumentRefusesGeometryAndGraphics(t *testing.T) {
	c := client.New(hosttest.NewDesk())
	for text, err := range map[string]error{
		"part: no active document": failure(c.Body().CalculateFacets(wire.CalculateFacetsArgs{Tolerance: 1})),
		"no document is active":    failure(c.Graphics().Set(wire.SetClientGraphicsArgs{ClientId: "a"})),
		"no active document":       failure(c.Documents().Interests(0)),
	} {
		if err == nil || !strings.Contains(err.Error(), text) {
			t.Errorf("got the error %v, want the text %q", err, text)
		}
	}
}

// The typed client cannot send NaN, but a wrong text can.
func TestDeskRefusesATextThatIsNoRequest(t *testing.T) {
	desk, _ := workbenchDesk(t)
	for method, request := range map[string]string{
		wire.MethodClientGraphicsSet: `{"clientId":"a","nodes":[{"primitives":[{"kind":"points","coordinates":[NaN,0,0]}]}]}`,
		wire.MethodBodyList:          `[]`,
	} {
		if _, err := desk.Call(method, []byte(request)); err == nil || !strings.Contains(err.Error(), "expected its canonical JSON argument object") {
			t.Errorf("%s: got the error %v, want a refused request", method, err)
		}
	}
	if _, err := desk.Call("view.fly", nil); err == nil || !strings.Contains(err.Error(), `"view.fly"`) {
		t.Errorf("got the error %v, want the name of the unknown method", err)
	}
}
