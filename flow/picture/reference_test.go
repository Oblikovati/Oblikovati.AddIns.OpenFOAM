// SPDX-License-Identifier: GPL-3.0-or-later

package picture_test

import (
	"math"
	"slices"
	"testing"

	"oblikovati.org/api/types"

	"oblikovati.org/flow/flow/picture"
)

// The host writes 4 digits, so each number of the legend was 1.013e5.
func TestSmallDifferencesAreFromTheReference(t *testing.T) {
	shape := bore(t)
	for reference, title := range map[float64]string{
		101325:  "Pressure minus 101325\nPa, Pipe",
		-101325: "Pressure minus -101325\nPa, Pipe", // relative to the air around the part, a vacuum
	} {
		vals := falling(shape, reference+1, reference)
		s := pressures()
		s.Reference = reference
		layers, shifted := picture.Legible(wallLayer(shape, vals), s)
		_, legend, err := picture.Result(layers, shifted, picture.Budget)
		if err != nil {
			t.Fatal(err)
		}
		if legend.Title != title || legend.MapperName != types.ColormapViridis {
			t.Errorf("got the legend %+v, want the title %q and the colors of one direction", legend, title)
		}
		if math.Abs(legend.Min) > 1e-9 || math.Abs(legend.Max-1) > 1e-9 {
			t.Errorf("reference %g: got the range %g to %g, want 0 to 1", reference, legend.Min, legend.Max)
		}
		if s.Reference != reference || slices.Max(vals) != reference+1 {
			t.Errorf("got the changed input %+v, want it as before", s)
		}
	}
}

func TestDifferencesHaveTheirCenterAtTheReference(t *testing.T) {
	shape := bore(t)
	s := pressures()
	s.Unit, s.Reference = "bar", 101325.0/1e5
	layers, shifted := picture.Legible(wallLayer(shape, falling(shape, 1.01327, 1.01324)), s)
	_, legend, err := picture.Result(layers, shifted, picture.Budget)
	if err != nil {
		t.Fatal(err)
	}
	if legend.MapperName != types.ColormapCoolWarm || math.Abs(legend.Max-2e-5) > 1e-9 || math.Abs(legend.Min+2e-5) > 1e-9 {
		t.Errorf("got the legend %+v, want two directions of 2e-5 bar", legend)
	}
	if legend.Title != "Pressure minus 1.01325\nbar, Pipe" {
		t.Errorf("got the title %q, want the reference without the digits of a division", legend.Title)
	}
}

func TestLegibleUsesCombinedRange(t *testing.T) {
	shape := bore(t)
	// Each layer alone has range 1 (< 1 % of 101325), but combined they span 101325..104000 (> 1 %).
	wide := []picture.Layer{
		{ID: "walls", Shape: shape, Values: falling(shape, 101326, 101325)},
		{ID: "V0001", Shape: shape, Values: falling(shape, 104000, 103999)},
	}
	s := pressures()
	s.Reference = 101325
	gotLayers, gotShown := picture.Legible(wide, s)
	if gotShown.Reference != 101325 || gotShown.Title != s.Title || !slices.Equal(gotLayers[0].Values, wide[0].Values) {
		t.Errorf("wide combined range was shifted unexpectedly: %+v", gotShown)
	}
	// Combined range is 2 (< 1 % of 101325): both layers are shifted by the same reference.
	narrow := []picture.Layer{
		{ID: "walls", Shape: shape, Values: falling(shape, 101326, 101325)},
		{ID: "V0001", Shape: shape, Values: falling(shape, 101327, 101326)},
	}
	shifted, shownOut := picture.Legible(narrow, s)
	if shownOut.Reference != 0 || shownOut.Title != "Pressure minus 101325 Pa" {
		t.Fatalf("got shown %+v, want shifted title and 0 reference", shownOut)
	}
	if math.Abs(slices.Min(shifted[0].Values)) > 1e-9 || math.Abs(slices.Max(shifted[1].Values)-2) > 1e-9 {
		t.Errorf("got shifted ranges [%g..%g] and [%g..%g], want [0..1] and [1..2]",
			slices.Min(shifted[0].Values), slices.Max(shifted[0].Values), slices.Min(shifted[1].Values), slices.Max(shifted[1].Values))
	}
}

func TestLegibleValuesStay(t *testing.T) {
	shape := bore(t)
	for name, c := range map[string]struct {
		layers []picture.Layer
		s      picture.Shown
	}{
		"a large range":       {wallLayer(shape, falling(shape, 206, 197)), picture.Shown{Reference: 200}},
		"a range of 1 %":      {wallLayer(shape, falling(shape, 200, 198)), picture.Shown{Reference: 198}},
		"no reference":        {wallLayer(shape, falling(shape, 3, 3)), picture.Shown{}},
		"values without data": {nil, picture.Shown{Reference: 5}},
	} {
		gotLayers, gotShown := picture.Legible(c.layers, c.s)
		if gotShown != c.s || len(gotLayers) != len(c.layers) {
			t.Errorf("%s: got %+v, want unchanged", name, gotShown)
		}
	}
}
