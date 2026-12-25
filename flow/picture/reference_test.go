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
		s := pressures(falling(shape, reference+1, reference))
		s.Reference = reference
		_, legend := shown(t, shape, picture.Legible(s))
		if legend.Title != title || legend.MapperName != types.ColormapViridis {
			t.Errorf("got the legend %+v, want the title %q and the colors of one direction", legend, title)
		}
		if math.Abs(legend.Min) > 1e-9 || math.Abs(legend.Max-1) > 1e-9 {
			t.Errorf("reference %g: got the range %g to %g, want 0 to 1", reference, legend.Min, legend.Max)
		}
		if s.Reference != reference || slices.Max(s.Values) != reference+1 {
			t.Errorf("got the changed input %+v, want it as before", s)
		}
	}
}

func TestDifferencesHaveTheirCenterAtTheReference(t *testing.T) {
	shape := bore(t)
	s := pressures(falling(shape, 1.01327, 1.01324))
	s.Unit, s.Reference = "bar", 101325.0/1e5
	_, legend := shown(t, shape, picture.Legible(s))
	if legend.MapperName != types.ColormapCoolWarm || math.Abs(legend.Max-2e-5) > 1e-9 || math.Abs(legend.Min+2e-5) > 1e-9 {
		t.Errorf("got the legend %+v, want two directions of 2e-5 bar", legend)
	}
	if legend.Title != "Pressure minus 1.01325\nbar, Pipe" {
		t.Errorf("got the title %q, want the reference without the digits of a division", legend.Title)
	}
}

func TestLegibleValuesStay(t *testing.T) {
	shape := bore(t)
	for name, s := range map[string]picture.Shown{
		"a large range":       {Values: falling(shape, 206, 197), Reference: 200},
		"a range of 1 %":      {Values: falling(shape, 200, 198), Reference: 198},
		"no reference":        {Values: falling(shape, 3, 3)},
		"values without data": {Reference: 5},
	} {
		if got := picture.Legible(s); got.Title != s.Title || got.Reference != s.Reference || !slices.Equal(got.Values, s.Values) {
			t.Errorf("%s: got %+v, want the values as they are", name, got)
		}
	}
}
