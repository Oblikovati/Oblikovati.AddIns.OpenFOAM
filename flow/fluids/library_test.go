// SPDX-License-Identifier: GPL-3.0-or-later

package fluids_test

import (
	"math"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/fluids"
)

type published struct {
	fluid                string
	celsius              float64
	density, viscosity   float64 // kg/m3 and m2/s
	densityTol, viscoTol float64 // relative
}

// The expected values and where they were read:
//
//   - Water: ITTC Recommended Procedure 7.5-02-01-03 "Fresh Water and Seawater
//     Properties", revision 02 (2011), table 1, https://www.ittc.info/media/7989/75-02-01-03.pdf.
//     This is the second source: the library has the values of the NIST Chemistry WebBook.
//   - Air viscosity: M. L. Huber, A. H. Harvey, "Viscosity of Gases", CRC Handbook,
//     https://tsapps.nist.gov/publication/get_pdf.cfm?pub_id=926439 (from Lemmon and
//     Jacobsen 2004): 18.5 and 23.1 uPa s at 300 and 400 K. This is the
//     second source: the library has the Sutherland formula. The densities are the
//     ideal gas law with R = 287.05 J/(kg K).
//   - Oil: Shell Tellus S2 M 46 technical data sheet, version 3.5 (20.12.2016). The
//     densities away from 15 C are the volume correction of TestOilDensityFollowsTable54D.
var publishedValues = []published{
	{"Water", 2, 999.9430, 1.6736e-6, 1e-4, 1e-2},
	{"Water", 20, 998.2072, 1.0034e-6, 1e-4, 5e-3},
	{"Water", 23, 997.5414, 9.3442e-7, 1e-4, 5e-3},
	{"Water", 40, 992.2164, 6.5785e-7, 1e-4, 1e-3},
	{"Air", 20, 1.204, 1.516e-5, 5e-3, 1e-2},
	{"Air", 26.85, 1.1768, 18.5e-6 / 1.1768, 1e-3, 5e-3},
	{"Air", 126.85, 0.88257, 23.1e-6 / 0.88257, 1e-3, 1.5e-2},
	{"Oil ISO VG 46", 0, 888.386, 580e-6, 1e-6, 1e-9},
	{"Oil ISO VG 46", 40, 863.224, 46e-6, 1e-6, 1e-9},
	{"Oil ISO VG 46", 100, 824.789, 6.7e-6, 1e-6, 1e-9},
}

func near(got, want, relative float64) bool { return math.Abs(got-want) <= relative*want }

func TestAtGivesThePublishedValues(t *testing.T) {
	for _, p := range publishedValues {
		f, err := fluids.At(p.fluid, p.celsius)
		if err != nil || f.Name != p.fluid {
			t.Fatalf("%s at %v: fluid %q, error %v", p.fluid, p.celsius, f.Name, err)
		}
		if !near(f.DensityKgM3, p.density, p.densityTol) || !near(f.KinematicViscosityM2S, p.viscosity, p.viscoTol) {
			t.Errorf("%s at %v: got %v kg/m3 and %v m2/s, want %v and %v",
				p.fluid, p.celsius, f.DensityKgM3, f.KinematicViscosityM2S, p.density, p.viscosity)
		}
	}
}

// Volume correction of API MPMS 11.1 (ASTM D1250), table 54D, lubricating oils: K0 = 0
// and K1 = 0.6278 in metric units (ABB/SpiritIT Flow-X Function Reference). By hand:
//
//	alpha15 = K0/879^2 + K1/879 = 0.6278/879            = 7.142207e-4 1/K
//	dt      = 100 - 15                                  = 85 K
//	alpha15*dt                                          = 0.06070876
//	alpha15*dt*(1 + 0.8*alpha15*dt) = 0.06070876*1.04856701 = 0.06365720
//	VCF     = exp(-0.06365720)                          = 0.9383266
//	density = 879*0.9383266                             = 824.789 kg/m3
func TestOilDensityFollowsTable54D(t *testing.T) {
	for celsius, want := range map[float64]float64{15: 879, 100: 824.789} {
		f, err := fluids.At("Oil ISO VG 46", celsius)
		if err != nil || math.Abs(f.DensityKgM3-want) > 1e-3 {
			t.Errorf("density at %v: got %v (%v), want %v", celsius, f.DensityKgM3, err, want)
		}
	}
}

// ASTM D341 between two data points: y = log10(log10(v + 0.7)) is linear in
// x = log10(T in K), and v = 10^(10^y) - 0.7 in mm2/s. By hand:
//
//	20 C, between 0 C (580) and 40 C (46):
//	  x0, x, x1 = 2.436401, 2.467090, 2.495752    y0, y1 = 0.441530, 0.222539
//	  y = 0.441530 + (0.030689/0.059351)*(-0.218992) = 0.328297
//	  v = 10^(10^0.328297) - 0.7 = 134.07 mm2/s   (a straight line gives 313)
//	70 C, between 40 C (46) and 100 C (6.7):
//	  x0, x, x1 = 2.495752, 2.535484, 2.571883    y0, y1 = 0.222539, -0.060864
//	  y = 0.222539 + (0.039732/0.076131)*(-0.283403) = 0.074635
//	  v = 10^(10^0.074635) - 0.7 = 14.699 mm2/s   (a straight line gives 26.35)
func TestOilViscosityFollowsD341BetweenThePoints(t *testing.T) {
	for celsius, want := range map[float64]float64{20: 134.07e-6, 70: 14.699e-6} {
		f, err := fluids.At("Oil ISO VG 46", celsius)
		if err != nil || !near(f.KinematicViscosityM2S, want, 1e-4) {
			t.Errorf("viscosity at %v: got %v (%v), want %v", celsius, f.KinematicViscosityM2S, err, want)
		}
	}
}

func TestEachFluidIsValidOnItsWholeRange(t *testing.T) {
	for _, name := range fluids.Names() {
		assertValidOnRange(t, name)
	}
}

// assertValidOnRange samples each 0.5 K. The viscosity of a liquid falls with the temperature.
func assertValidOnRange(t *testing.T, name string) {
	t.Helper()
	entry, err := fluids.Describe(name)
	if err != nil {
		t.Fatal(err)
	}
	previous := math.Inf(1)
	for c := entry.MinimumC; c <= entry.MaximumC; c += 0.5 {
		f, err := fluids.At(name, c)
		if err != nil || !(f.DensityKgM3 > 0) || !(f.KinematicViscosityM2S > 0) {
			t.Fatalf("%s at %v: %+v, %v", name, c, f, err)
		}
		if name != "Air" && f.KinematicViscosityM2S >= previous {
			t.Fatalf("%s at %v: viscosity %v does not fall", name, c, f.KinematicViscosityM2S)
		}
		previous = f.KinematicViscosityM2S
	}
}

func TestAtDoesNotExtrapolate(t *testing.T) {
	for _, name := range fluids.Names() {
		assertRefusedOutOfRange(t, name)
	}
}

func assertRefusedOutOfRange(t *testing.T, name string) {
	t.Helper()
	entry, _ := fluids.Describe(name)
	for _, c := range []float64{entry.MinimumC - 0.001, entry.MaximumC + 0.001, math.NaN(), math.Inf(1)} {
		if f, err := fluids.At(name, c); err == nil {
			t.Errorf("%s at %v: got %+v, want an error", name, c, f)
		}
	}
}

func TestAtNamesTheRange(t *testing.T) {
	_, err := fluids.At("Water", 120)
	for _, part := range []string{"Water", "120", "0 to 100"} {
		if err == nil || !strings.Contains(err.Error(), part) {
			t.Fatalf("error %v: want a text with %q", err, part)
		}
	}
}

func TestEachEntryNamesItsSourceAndRange(t *testing.T) {
	want := []fluids.Entry{
		{Name: "Water", Source: "NIST", MinimumC: 0, MaximumC: 100},
		{Name: "Air", Source: "Sutherland", MinimumC: -40, MaximumC: 200},
		{Name: "Oil ISO VG 46", Source: "ASTM D341", MinimumC: 0, MaximumC: 100},
	}
	if got := fluids.Names(); !slices.Equal(got, []string{"Water", "Air", "Oil ISO VG 46"}) {
		t.Fatalf("names %v", got)
	}
	for _, w := range want {
		e, err := fluids.Describe(w.Name)
		if err != nil || e.MinimumC != w.MinimumC || e.MaximumC != w.MaximumC || !strings.Contains(e.Source, w.Source) {
			t.Errorf("%s: %+v, %v", w.Name, e, err)
		}
	}
}

func TestAnUnknownNameIsAnError(t *testing.T) {
	_, atErr := fluids.At("Mercury", 20)
	_, describeErr := fluids.Describe("Mercury")
	for _, err := range []error{atErr, describeErr} {
		if err == nil || !strings.Contains(err.Error(), "Mercury") || !strings.Contains(err.Error(), "Oil ISO VG 46") {
			t.Errorf("error %v: want the name and the known names", err)
		}
	}
}
