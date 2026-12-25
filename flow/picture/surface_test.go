// SPDX-License-Identifier: GPL-3.0-or-later

package picture_test

import (
	"math"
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

func pressures(values []float64) picture.Shown {
	return picture.Shown{Title: "Pressure", Unit: "Pa", Outcome: pipeline.Complete, Study: "Pipe", Values: values}
}

func shown(t *testing.T, shape vtp.PolyData, s picture.Shown) (wire.SetClientGraphicsArgs, wire.ViewportLegendSpec) {
	t.Helper()
	graphics, legend, err := picture.ResultSurface(shape, s, picture.Budget)
	if err != nil {
		t.Fatal(err)
	}
	return graphics, legend
}

func TestSurfaceIsInCentimetresAndPascal(t *testing.T) {
	shape := bore(t)
	graphics, legend := shown(t, shape, pressures(falling(shape, 5, 1)))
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

// The host takes the range of the colors from the legend only when it names the same group and
// the same colors.
func TestLegendBelongsToTheSurface(t *testing.T) {
	shape := bore(t)
	for name, values := range map[string][]float64{types.ColormapViridis: falling(shape, 5, 1), types.ColormapCoolWarm: falling(shape, 5, -1)} {
		graphics, legend := shown(t, shape, pressures(values))
		if surface := primitives(graphics, "triangles")[0]; surface.MapperName != name || legend.MapperName != name || legend.ClientID != graphics.ClientId {
			t.Errorf("got the colors %q, and %q for the group %q in the legend, want %s in both", surface.MapperName, legend.MapperName, legend.ClientID, name)
		}
		desk := hosttest.NewDesk()
		desk.AddPart("Pipe", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64))
		host := client.New(desk)
		_, err := host.Graphics().Set(graphics)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := host.Graphics().SetLegend(legend); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCenterOfColorsIsTheReference(t *testing.T) {
	shape := bore(t)
	s := pressures(falling(shape, 206, 197))
	s.Reference = 200
	_, legend := shown(t, shape, s)
	if legend.MapperName != types.ColormapCoolWarm || legend.Min != 194 || legend.Max != 206 {
		t.Errorf("got %s from %g to %g, want obk.coolwarm from 194 to 206 around 200", legend.MapperName, legend.Min, legend.Max)
	}
	// The end of the colors at 194 is no value of the result.
	if !legend.ShowPeak || legend.PeakValue == nil || *legend.PeakValue != 206 || legend.MinValue == nil || math.Abs(*legend.MinValue-197) > 1e-9 {
		t.Errorf("got the largest value %v and the smallest %v, want 206 and 197 in the legend", legend.PeakValue, legend.MinValue)
	}
}

func TestPressuresOnOneSideHaveTheirOwnRange(t *testing.T) {
	shape := bore(t)
	for _, ends := range [][2]float64{{206, 200}, {200, 190}, {190, 180}} {
		s := pressures(falling(shape, ends[0], ends[1]))
		s.Reference = 200
		_, legend := shown(t, shape, s)
		if legend.MapperName != types.ColormapViridis || legend.Max != ends[0] || math.Abs(legend.Min-ends[1]) > 1e-9 || legend.ShowPeak {
			t.Errorf("got %+v for the values %v, want obk.viridis with their range", legend, ends)
		}
	}
}

func TestEqualPressuresHaveALegend(t *testing.T) {
	shape := bore(t)
	if _, legend := shown(t, shape, pressures(falling(shape, 3, 3))); legend.Min != 3 || legend.Max != 3 {
		t.Errorf("got the range %g to %g, want 3 to 3", legend.Min, legend.Max)
	}
}

func TestNaNIsRefused(t *testing.T) {
	shape := bore(t)
	for _, wrong := range []float64{math.NaN(), math.Inf(1)} {
		values := falling(shape, 5, 1)
		values[7] = wrong
		_, _, err := picture.ResultSurface(shape, pressures(values), picture.Budget)
		if err == nil || !strings.Contains(err.Error(), "point 7") || !strings.Contains(err.Error(), "finite") {
			t.Errorf("got the error %v for the value %g, want one with the point", err, wrong)
		}
	}
}

func TestSurfaceNeedsAShapeWithItsValues(t *testing.T) {
	shape := bore(t)
	if _, _, err := picture.ResultSurface(shape, pressures([]float64{1, 2}), picture.Budget); err == nil || !strings.Contains(err.Error(), "2 values") {
		t.Errorf("got the error %v, want one with the number of values", err)
	}
	if _, _, err := picture.ResultSurface(vtp.PolyData{}, pressures(nil), picture.Budget); err == nil || !strings.Contains(err.Error(), "0 triangles") {
		t.Errorf("got the error %v for an empty surface, want one with the number of triangles", err)
	}
}

// The window reads the graphics before it draws the next frame. All digits of 88,000 triangles
// are 4.9 MB, and the window then gave no answer for 0.6 s (measured in the desktop, 2026-12-25).
func TestSurfaceHasNoDigitsThatTheWindowCannotShow(t *testing.T) {
	shape := bore(t)
	s := pressures(falling(shape, 1.0/3, 1.0/7))
	graphics, _ := shown(t, shape, s)
	surface := graphics.Nodes[0].Primitives[0]
	for i, got := range slices.Concat(surface.Coordinates, surface.Scalars) {
		if text := strconv.FormatFloat(got, 'e', -1, 64); len(strings.Trim(strings.Split(text, "e")[0], "-")) > len("1.234567") {
			t.Fatalf("number %d is %s, want 7 digits or less", i, text)
		}
	}
	for i, want := range s.Values {
		if got := surface.Scalars[i]; math.Abs(got-want) > 1e-6*math.Abs(want) {
			t.Fatalf("got the value %g at point %d, want %g", got, i, want)
		}
	}
}
