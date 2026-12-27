// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"math"
	"testing"

	"oblikovati.org/flow/flow/foamlog"
	"oblikovati.org/flow/flow/study"
)

func TestLiveValuesThreeOpenings(t *testing.T) {
	s := study.Study{
		Fluid: study.Fluid{DensityKgM3: 1000},
		Openings: []study.Opening{
			{Patch: "L0001"}, {Patch: "L0002"}, {Patch: "L0003"},
		},
		Conditions: []study.Condition{
			{ID: "in1", Kind: study.ConditionVelocityInlet, Patch: "L0001", Value: study.Quantity{Value: 1, Unit: "m/s"}},
			{ID: "out1", Kind: study.ConditionPressureOutlet, Patch: "L0002", Value: study.Quantity{Value: 0, Unit: "Pa"}},
			{ID: "out2", Kind: study.ConditionPressureOutlet, Patch: "L0003", Value: study.Quantity{Value: 0, Unit: "Pa"}},
		},
	}
	var lv liveValues
	lv.add(s,
		map[study.PatchID][]foamlog.Row{
			"L0001": {{Time: 1, Values: []float64{2e-3}}, {Time: 2, Values: []float64{2.5e-3}}},
			"L0002": {{Time: 1, Values: []float64{0}}, {Time: 2, Values: []float64{0}}},
			"L0003": {{Time: 1, Values: []float64{1e-3}}, {Time: 2, Values: []float64{1.2e-3}}},
		},
		map[study.PatchID][]foamlog.Row{
			"L0001": {{Time: 1, Values: []float64{-2e-6}}, {Time: 2, Values: []float64{-2e-6}}},
			"L0002": {{Time: 1, Values: []float64{1e-6}}, {Time: 2, Values: []float64{1e-6}}},
			"L0003": {{Time: 1, Values: []float64{0.9e-6}}, {Time: 2, Values: []float64{1e-6}}},
		},
	)
	if len(lv.series) != 4 {
		t.Fatalf("got %d series %+v, want 3 opening pressures + flow error", len(lv.series), lv.series)
	}
	wantNames := []string{"At Inlet 1 (Pa)", "At Outlet 1 (Pa)", "At Outlet 2 (Pa)", "Flow error (%)"}
	for i, want := range wantNames {
		if lv.series[i].Name != want {
			t.Errorf("series[%d].Name = %q, want %q", i, lv.series[i].Name, want)
		}
	}
	if math.Abs(lv.series[0].Y[1]-2.5) > 1e-9 || math.Abs(lv.series[3].Y[0]-5) > 1e-9 || lv.series[3].Y[1] > 1e-9 {
		t.Errorf("got values inlet=%v error=%v, want inlet[1]=2.5 error=[5, 0]", lv.series[0].Y, lv.series[3].Y)
	}
}
