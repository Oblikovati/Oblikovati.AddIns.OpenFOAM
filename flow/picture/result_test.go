// SPDX-License-Identifier: GPL-3.0-or-later

package picture_test

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/hosttest"
	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/vtp"
)

// bore is the wall of the scripted pipe, along x from 0 to 0.1 m.
func bore(t *testing.T) vtp.PolyData {
	t.Helper()
	shape, err := vtp.Read(strings.NewReader(flowtest.WallFile()))
	if err != nil {
		t.Fatal(err)
	}
	return shape
}

// falling gives each point a pressure that goes from one value at x = 0 to another at x = 0.1 m.
func falling(shape vtp.PolyData, from, to float64) []float64 {
	values := make([]float64, len(shape.Points))
	for i, p := range shape.Points {
		values[i] = from + (to-from)*p[0]/0.1
	}
	return values
}

func pressures() picture.Shown {
	return picture.Shown{Title: "Pressure", Unit: "Pa", Outcome: pipeline.Complete, Study: "Pipe"}
}

func wallLayer(shape vtp.PolyData, values []float64) []picture.Layer {
	return []picture.Layer{{ID: "walls", Shape: shape, Values: values}}
}

func shown(t *testing.T, shape vtp.PolyData, values []float64, s picture.Shown) (wire.SetClientGraphicsArgs, wire.ViewportLegendSpec) {
	t.Helper()
	graphics, legend, err := picture.Result(wallLayer(shape, values), s, picture.Budget)
	if err != nil {
		t.Fatal(err)
	}
	return graphics, legend
}

// gridShape makes a flat square of rows x cols cells (2*rows*cols triangles).
func gridShape(rows, cols int, offsetX float64) (vtp.PolyData, []float64) {
	var shape vtp.PolyData
	var values []float64
	for r := range rows + 1 {
		for c := range cols + 1 {
			shape.Points = append(shape.Points, [3]float64{offsetX + 0.001*float64(c), 0.001 * float64(r), 0})
			values = append(values, float64(r+c))
		}
	}
	stride := cols + 1
	for r := range rows {
		for c := range cols {
			i := r*stride + c
			shape.Triangles = append(shape.Triangles, [3]int{i, i + 1, i + stride + 1}, [3]int{i, i + stride + 1, i + stride})
		}
	}
	return shape, values
}

func TestPictureOfThePressureIsAsBefore(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "pressure.json"))
	if err != nil {
		t.Fatal(err)
	}
	var want struct {
		Graphics wire.SetClientGraphicsArgs `json:"graphics"`
		Legend   wire.ViewportLegendSpec    `json:"legend"`
	}
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	shape := bore(t)
	graphics, legend := shown(t, shape, falling(shape, 5, 1), pressures())
	if graphics.ClientId != want.Graphics.ClientId || graphics.Lane != want.Graphics.Lane {
		t.Errorf("got client %q lane %q, want %q %q", graphics.ClientId, graphics.Lane, want.Graphics.ClientId, want.Graphics.Lane)
	}
	if len(graphics.Nodes) != 1 || graphics.Nodes[0].Id != "walls" || !graphics.Nodes[0].Selectable {
		t.Fatalf("got nodes %+v, want one selectable node with id walls", graphics.Nodes)
	}
	if !reflect.DeepEqual(graphics.Nodes[0].Primitives, want.Graphics.Nodes[0].Primitives) {
		t.Error("primitives differ from plan 2a golden file")
	}
	if !reflect.DeepEqual(legend, want.Legend) {
		t.Errorf("got legend %+v, want %+v", legend, want.Legend)
	}
}

func TestSurfaceIsInCentimetresAndPascal(t *testing.T) {
	shape := bore(t)
	graphics, legend := shown(t, shape, falling(shape, 5, 1), pressures())
	if graphics.ClientId != "flow.result" || graphics.Lane != string(types.GraphicsLaneOverlay) {
		t.Errorf("got the group %q in the lane %q, want flow.result over the part", graphics.ClientId, graphics.Lane)
	}
	surface := primitives(graphics, "triangles")
	if len(surface) != 1 || len(surface[0].Indices) != 3*len(shape.Triangles) {
		t.Fatalf("got %d surfaces, want one with all %d triangles", len(surface), len(shape.Triangles))
	}
	if low, high := span(surface[0].Coordinates, 0); low != 0 || math.Abs(high-10) > 1e-9 {
		t.Errorf("got the surface from %g to %g along x, want 0 to 10 cm", low, high)
	}
	if values := surface[0].Scalars; !slices.EqualFunc(values, falling(shape, 5, 1), func(a, b float64) bool { return math.Abs(a-b) < 1e-6 }) {
		t.Errorf("got the values %v, want those of the points in Pa", values)
	}
	if legend.ID != "flow.legend" || legend.Title != "Pressure, Pipe" || legend.Unit != "Pa" {
		t.Errorf("got the legend %+v, want Pressure, Pipe in Pa", legend)
	}
}

func expectHostAccepts(t *testing.T, graphics wire.SetClientGraphicsArgs, legend wire.ViewportLegendSpec) {
	t.Helper()
	desk := hosttest.NewDesk()
	desk.AddPart("Pipe", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
	host := client.New(desk)
	if _, err := host.Graphics().Set(graphics); err != nil {
		t.Errorf("host refused graphics: %v", err)
	}
	if _, err := host.Graphics().SetLegend(legend); err != nil {
		t.Errorf("host refused legend: %v", err)
	}
}

func TestOneRangeForAllLayers(t *testing.T) {
	walls := bore(t)
	lines, err := vtp.Read(strings.NewReader(flowtest.TracksFile(0.1)))
	if err != nil {
		t.Fatal(err)
	}
	layers := []picture.Layer{
		{ID: "walls", Shape: walls, Values: falling(walls, 2, 1)},
		{ID: "V0001", Shape: lines, Values: []float64{-4, 10, 0}},
	}
	graphics, legend, err := picture.Result(layers, pressures(), picture.Budget)
	if err != nil {
		t.Fatal(err)
	}
	expectSelectableNodes(t, graphics, "walls", "V0001")
	expectCoolWarmRange(t, legend, -10, 10, -4, 10)
	if linePrims := primitives(graphics, "lines"); len(linePrims) != 1 || linePrims[0].MapperName != types.ColormapCoolWarm {
		t.Errorf("got line primitives %+v, want one with coolwarm", linePrims)
	}
	expectHostAccepts(t, graphics, legend)
}

func expectSelectableNodes(t *testing.T, graphics wire.SetClientGraphicsArgs, wantIDs ...string) {
	t.Helper()
	if len(graphics.Nodes) != len(wantIDs) {
		t.Fatalf("got %d nodes, want %d (%v)", len(graphics.Nodes), len(wantIDs), wantIDs)
	}
	for i, want := range wantIDs {
		if n := graphics.Nodes[i]; n.Id != want || !n.Selectable {
			t.Errorf("node %d: got id=%q selectable=%v, want %q true", i, n.Id, n.Selectable, want)
		}
	}
}

func expectCoolWarmRange(t *testing.T, legend wire.ViewportLegendSpec, lo, hi, minVal, peakVal float64) {
	t.Helper()
	if legend.MapperName != types.ColormapCoolWarm || legend.Min != lo || legend.Max != hi {
		t.Errorf("got legend %+v, want coolwarm [%g, %g]", legend, lo, hi)
	}
	if legend.MinValue == nil || *legend.MinValue != minVal || legend.PeakValue == nil || *legend.PeakValue != peakVal {
		t.Errorf("got min/peak %v/%v, want %g/%g", legend.MinValue, legend.PeakValue, minVal, peakVal)
	}
}

func TestBudgetIsSharedInProportion(t *testing.T) {
	large, largeVals := gridShape(30, 50, 0)  // 3000 triangles
	medium, medVals := gridShape(20, 25, 0.5) // 1000 triangles
	layers := []picture.Layer{
		{ID: "walls", Shape: large, Values: largeVals},
		{ID: "V0001", Shape: medium, Values: medVals},
	}
	graphics, legend, err := picture.Result(layers, pressures(), 1000)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(legend.Title, "reduced") {
		t.Errorf("got title %q, want reduced", legend.Title)
	}
	trisA := len(graphics.Nodes[0].Primitives[0].Indices) / 3
	trisB := len(graphics.Nodes[1].Primitives[0].Indices) / 3
	if trisA+trisB > 1000 {
		t.Errorf("got %d + %d = %d triangles, want <= 1000", trisA, trisB, trisA+trisB)
	}
	if trisA <= trisB || trisB < 100 {
		t.Errorf("got %d and %d triangles for 3:1 layers, want proportional shares", trisA, trisB)
	}
}

func TestSmallLayerKeepsAMinimumShare(t *testing.T) {
	huge, hugeVals := gridShape(100, 100, 0) // 20000 triangles
	small, smallVals := gridShape(2, 2, 0.5) // 8 triangles
	layers := []picture.Layer{
		{ID: "walls", Shape: huge, Values: hugeVals},
		{ID: "V0001", Shape: small, Values: smallVals},
	}
	graphics, _, err := picture.Result(layers, pressures(), 400)
	if err != nil {
		t.Fatal(err)
	}
	trisHuge := len(graphics.Nodes[0].Primitives[0].Indices) / 3
	trisSmall := len(graphics.Nodes[1].Primitives[0].Indices) / 3
	if trisSmall != 8 {
		t.Errorf("got %d triangles for small 8-triangle layer, want all 8 kept", trisSmall)
	}
	if trisHuge+trisSmall > 400 {
		t.Errorf("got %d total triangles, want <= 400", trisHuge+trisSmall)
	}
}

func TestLegendBelongsToTheSurface(t *testing.T) {
	shape := bore(t)
	for name, values := range map[string][]float64{types.ColormapViridis: falling(shape, 5, 1), types.ColormapCoolWarm: falling(shape, 5, -1)} {
		graphics, legend := shown(t, shape, values, pressures())
		if surface := primitives(graphics, "triangles")[0]; surface.MapperName != name || legend.MapperName != name || legend.ClientID != graphics.ClientId {
			t.Errorf("got the colors %q, and %q for the group %q in the legend, want %s in both", surface.MapperName, legend.MapperName, legend.ClientID, name)
		}
		expectHostAccepts(t, graphics, legend)
	}
}

func TestCenterOfColorsIsTheReference(t *testing.T) {
	shape := bore(t)
	s := pressures()
	s.Reference = 200
	_, legend := shown(t, shape, falling(shape, 206, 197), s)
	if legend.MapperName != types.ColormapCoolWarm || legend.Min != 194 || legend.Max != 206 {
		t.Errorf("got %s from %g to %g, want obk.coolwarm from 194 to 206 around 200", legend.MapperName, legend.Min, legend.Max)
	}
	if !legend.ShowPeak || legend.PeakValue == nil || *legend.PeakValue != 206 || legend.MinValue == nil || math.Abs(*legend.MinValue-197) > 1e-9 {
		t.Errorf("got the largest value %v and the smallest %v, want 206 and 197 in the legend", legend.PeakValue, legend.MinValue)
	}
}

func TestPressuresOnOneSideHaveTheirOwnRange(t *testing.T) {
	shape := bore(t)
	for _, ends := range [][2]float64{{206, 200}, {200, 190}, {190, 180}} {
		s := pressures()
		s.Reference = 200
		_, legend := shown(t, shape, falling(shape, ends[0], ends[1]), s)
		if legend.MapperName != types.ColormapViridis || legend.Max != ends[0] || math.Abs(legend.Min-ends[1]) > 1e-9 || legend.ShowPeak {
			t.Errorf("got %+v for the values %v, want obk.viridis with their range", legend, ends)
		}
	}
}

func TestEqualPressuresHaveALegend(t *testing.T) {
	shape := bore(t)
	if _, legend := shown(t, shape, falling(shape, 3, 3), pressures()); legend.Min != 3 || legend.Max != 3 {
		t.Errorf("got the range %g to %g, want 3 to 3", legend.Min, legend.Max)
	}
}

func TestNaNIsRefused(t *testing.T) {
	shape := bore(t)
	for _, wrong := range []float64{math.NaN(), math.Inf(1)} {
		values := falling(shape, 5, 1)
		values[7] = wrong
		_, _, err := picture.Result(wallLayer(shape, values), pressures(), picture.Budget)
		if err == nil || !strings.Contains(err.Error(), "point 7") || !strings.Contains(err.Error(), "finite") {
			t.Errorf("got the error %v for the value %g, want one with the point", err, wrong)
		}
	}
}

func TestSurfaceNeedsAShapeWithItsValues(t *testing.T) {
	shape := bore(t)
	if _, _, err := picture.Result(nil, pressures(), picture.Budget); err == nil || !strings.Contains(err.Error(), "0 layers") {
		t.Errorf("got %v for 0 layers, want error", err)
	}
	if _, _, err := picture.Result(wallLayer(shape, []float64{1, 2}), pressures(), picture.Budget); err == nil || !strings.Contains(err.Error(), "2 values") {
		t.Errorf("got the error %v, want one with the number of values", err)
	}
	if _, _, err := picture.Result(wallLayer(vtp.PolyData{}, nil), pressures(), picture.Budget); err == nil || !strings.Contains(err.Error(), "0 triangles") {
		t.Errorf("got the error %v for an empty surface, want one with the number of triangles", err)
	}
}

func TestSurfaceHasNoDigitsThatTheWindowCannotShow(t *testing.T) {
	shape := bore(t)
	vals := falling(shape, 1.0/3, 1.0/7)
	graphics, _ := shown(t, shape, vals, pressures())
	surface := graphics.Nodes[0].Primitives[0]
	for i, got := range slices.Concat(surface.Coordinates, surface.Scalars) {
		if text := strconv.FormatFloat(got, 'e', -1, 64); len(strings.Trim(strings.Split(text, "e")[0], "-")) > len("1.234567") {
			t.Fatalf("number %d is %s, want 7 digits or less", i, text)
		}
	}
	for i, want := range vals {
		if got := surface.Scalars[i]; math.Abs(got-want) > 1e-6*math.Abs(want) {
			t.Fatalf("got the value %g at point %d, want %g", got, i, want)
		}
	}
}
