// SPDX-License-Identifier: GPL-3.0-or-later

package vtp_test

import (
	"math"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/vtp"
)

// twoTriangles is a square of 1 m² with a velocity in its corners.
func twoTriangles() vtp.PolyData {
	return vtp.PolyData{
		Points:    [][3]float64{{0, 0, 0}, {1, 0, 0}, {1, 1, 0}, {0, 1, 0}},
		Triangles: [][3]int{{0, 1, 2}, {0, 2, 3}},
		Fields: []vtp.Field{
			{Name: "U", Components: 3, Values: []float64{3, 4, 0, 0, 0, 0, 0, 0, -2, 1, 2, 2}},
			{Name: "p", Components: 1, Values: []float64{-1, 2, 3, 4}},
		},
	}
}

func TestAreaIsTheSumOfTheTriangles(t *testing.T) {
	if got := twoTriangles().Area(); math.Abs(got-1) > 1e-15 {
		t.Errorf("got %g, want 1", got)
	}
	if got := (vtp.PolyData{}).Area(); got != 0 {
		t.Errorf("got %g without triangles, want 0", got)
	}
}

func TestMagnitudeOfAVectorAndAScalar(t *testing.T) {
	for name, want := range map[string][]float64{"U": {5, 0, 2, 3}, "p": {1, 2, 3, 4}} {
		got, err := twoTriangles().Magnitude(name)
		if err != nil || got.Components != 1 || got.Name != "mag("+name+")" || !slices.Equal(got.Values, want) {
			t.Errorf("%s: got %+v and the error %v, want %v", name, got, err, want)
		}
	}
	if _, err := twoTriangles().Magnitude("T"); err == nil || !strings.Contains(err.Error(), `"T"`) {
		t.Errorf("got %v, want an error that names T", err)
	}
	if original := twoTriangles(); original.Fields[1].Values[0] != -1 {
		t.Error("the field itself has changed")
	}
}

func TestLineLengthsGiveOneLengthForEachLine(t *testing.T) {
	tracks := vtp.PolyData{Points: [][3]float64{{0, 0, 0}, {3, 4, 0}, {3, 4, 1}}, Lines: [][]int{{0, 1, 2}, {2}, {1, 2}}}
	if got := tracks.LineLengths(); !slices.Equal(got, []float64{6, 0, 1}) {
		t.Errorf("got %v, want 6, 0, and 1", got)
	}
	if got := tracks.LineLength(); got != 7 {
		t.Errorf("got the sum %g, want 7", got)
	}
}
