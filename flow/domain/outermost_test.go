// SPDX-License-Identifier: GPL-3.0-or-later

package domain_test

import (
	"maps"
	"math"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/study"
)

func TestAngleInnerOpeningHasNoFrontWarning(t *testing.T) {
	snap := flowtest.AngleSnapshot()
	s, _ := withAllOpenings(t, snap)
	rooms := domain.RoomsInFront(s, snap)
	if len(rooms) != 0 {
		t.Errorf("got front rooms %v for AngleSnapshot, want none because the inner opening escapes laterally", rooms)
	}
	if findings := domain.CheckFronts(rooms, surfaceCellM); len(findings) != 0 {
		t.Errorf("got findings %+v for AngleSnapshot, want none", findings)
	}
}

func TestSteppedAndCounterboreStillWarn(t *testing.T) {
	for name, tc := range map[string]struct {
		snap domain.Snapshot
		want []string
	}{
		"stepped":      {flowtest.SteppedSnapshot(32), []string{"10 mm at 60"}},
		"counterbore":  {counterbored(5), []string{"10 mm at 5"}},
		"shallow-bore": {counterbored(1), nil},
		"countersink":  {countersunk(), nil},
	} {
		t.Run(name, func(t *testing.T) {
			s, at := withAllOpenings(t, tc.snap)
			var got []string
			for _, f := range domain.CheckFronts(domain.RoomsInFront(s, tc.snap), surfaceCellM) {
				got = append(got, at[study.PatchID(f.Target)])
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("%s: got warnings on %q, want %q", name, got, tc.want)
			}
		})
	}
}

func TestTiltedOuterRimRuleIsInvariant(t *testing.T) {
	axes := []domain.Point{{0, 0, 1}, {0, 1, 0}, {1, 1, 1}, {-1, 2, 3}}
	parts := map[string]domain.Snapshot{
		"angle":       flowtest.AngleSnapshot(),
		"stepped":     flowtest.SteppedSnapshot(32),
		"counterbore": counterbored(5),
	}
	for name, snap := range parts {
		t.Run(name, func(t *testing.T) {
			s, _ := withAllOpenings(t, snap)
			want := domain.RoomsInFront(s, snap)
			for _, axis := range axes {
				for _, deg := range []float64{7, 23, 45, 72, 90} {
					got := domain.RoomsInFront(s, flowtest.Tilted(snap, axis, deg))
					if !maps.EqualFunc(got, want, isSameLength) {
						t.Errorf("%s tilted %g deg around %v: got %v, want %v", name, deg, axis, got, want)
					}
				}
			}
		})
	}
}

func TestCustomInsidePointInSolidIsRefused(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 32)
	s := flowtest.PipeStudy(snap)
	surface, err := domain.Assemble(s, snap)
	if err != nil {
		t.Fatal(err)
	}
	valid := [3]float64{0.05, 0, 0}
	if err := domain.CheckInsidePoint(s, snap, surface, surfaceCellM, domain.Point(valid)); err != nil {
		t.Fatalf("valid point %v was refused: %v", valid, err)
	}
	s.InsidePointM = &valid
	seeds, err := domain.FindSeeds(s, snap, surfaceCellM)
	if err != nil {
		t.Fatalf("FindSeeds with valid custom point failed: %v", err)
	}
	if seeds.Inside != domain.Point(valid) {
		t.Errorf("got Seeds.Inside=%v, want custom %v", seeds.Inside, valid)
	}

	refused := map[string][3]float64{
		"in solid wall":      {0.05, 0.006, 0},
		"outside box":        {0.05, 0.05, 0},
		"too close to bore":  {0.05, 0.0046, 0},
		"non-finite":         {0.05, math.NaN(), 0},
		"too close to inlet": {0.0002, 0, 0},
	}
	for name, pt := range refused {
		t.Run(name, func(t *testing.T) {
			s.InsidePointM = &pt
			if _, err := domain.FindSeeds(s, snap, surfaceCellM); err == nil {
				t.Errorf("%s (%v): expected refusal, got nil", name, pt)
			}
		})
	}

	// FluidBody expects winding number 1 (inside the body).
	fluidSnap := flowtest.FluidCylinder(0.010, 0.100, 32)
	fs := study.New("SF", "Fluid")
	fs.Domain = study.DomainFluidBody
	fs.BindFace("side")
	fs.AddOpening("end-0", 0)
	fs.AddOpening("end-1", 0)
	fs.InsidePointM = &valid
	if seeds, err := domain.FindSeeds(fs, fluidSnap, surfaceCellM); err != nil || seeds.Inside != domain.Point(valid) {
		t.Errorf("FluidBody valid custom point: got seeds=%+v err=%v", seeds, err)
	}
	outOfBody := [3]float64{0.05, 0.0049, 0.0049} // inside box, outside cylinder
	fs.InsidePointM = &outOfBody
	if _, err := domain.FindSeeds(fs, fluidSnap, surfaceCellM); err == nil || !strings.Contains(err.Error(), "winding") {
		t.Errorf("FluidBody outside cylinder: got err=%v, want winding refusal", err)
	}
}
