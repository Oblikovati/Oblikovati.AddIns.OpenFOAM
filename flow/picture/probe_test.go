// SPDX-License-Identifier: GPL-3.0-or-later

package picture_test

import (
	"math"
	"testing"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/vtp"
)

func TestReadAtGivesTheNearestPoint(t *testing.T) {
	shape := vtp.PolyData{
		Points: [][3]float64{
			{0.01, 0, 0},
			{0.05, 0.002, 0},
			{0.09, 0, 0},
		},
		Triangles: [][3]int{{0, 1, 2}},
	}
	layer := picture.Layer{ID: "V0001", Shape: shape, Values: []float64{10, 42.5, 90}}

	got, ok := picture.ReadAt(layer, domain.Point{0.05, 0.001, 0})
	if !ok {
		t.Fatal("got ok=false, want true")
	}
	if got.Point != (domain.Point{0.05, 0.002, 0}) {
		t.Errorf("got point %v, want [0.05 0.002 0]", got.Point)
	}
	if got.Value != 42.5 {
		t.Errorf("got value %g, want 42.5 (no interpolation)", got.Value)
	}
	if math.Abs(got.DistanceM-0.001) > 1e-12 {
		t.Errorf("got distance %g m, want 0.001 m", got.DistanceM)
	}
}

func TestReadAtUsesTheCompleteSample(t *testing.T) {
	shape, values := gridShape(20, 20, 0) // 800 triangles, 441 points
	// Give one interior point a distinct value that coarse reduction averages away.
	targetIdx := 10*21 + 10
	values[targetIdx] = 999
	targetPt := domain.Point(shape.Points[targetIdx])

	reducedShape, reducedValues := picture.Reduce(shape, values, 10)
	if len(reducedShape.Triangles) > 10 {
		t.Fatalf("got %d reduced triangles, want <= 10", len(reducedShape.Triangles))
	}
	reducedReading, ok := picture.ReadAt(picture.Layer{ID: "walls", Shape: reducedShape, Values: reducedValues}, targetPt)
	if !ok || reducedReading.Value == 999 {
		t.Fatalf("expected reduced layer to lose exact spike, got %+v (ok=%v)", reducedReading, ok)
	}

	// Reading from the complete layer always gives the exact unreduced point and value.
	completeReading, ok := picture.ReadAt(picture.Layer{ID: "walls", Shape: shape, Values: values}, targetPt)
	if !ok {
		t.Fatal("complete layer ReadAt returned ok=false")
	}
	if completeReading.Value != 999 || completeReading.DistanceM != 0 || completeReading.Point != targetPt {
		t.Errorf("got %+v from complete layer, want exact value 999 at %v with distance 0", completeReading, targetPt)
	}
}

func TestReadAtWithoutPointsIsFalse(t *testing.T) {
	cases := map[string]picture.Layer{
		"empty":     {ID: "walls"},
		"mismatch":  {ID: "walls", Shape: vtp.PolyData{Points: [][3]float64{{0, 0, 0}}}, Values: []float64{1, 2}},
		"nan value": {ID: "walls", Shape: vtp.PolyData{Points: [][3]float64{{0, 0, 0}}}, Values: []float64{math.NaN()}},
	}
	for name, layer := range cases {
		if got, ok := picture.ReadAt(layer, domain.Point{}); ok {
			t.Errorf("%s: got %+v, want false", name, got)
		}
	}
}
