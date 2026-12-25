// SPDX-License-Identifier: GPL-3.0-or-later

package fluids

import "math"

// oilSource names the data sheet of the oil, the form between its viscosity points, and
// the volume correction of its density.
const oilSource = "Shell Tellus S2 M 46 (ISO 3448 grade VG 46), technical data sheet v3.5 of 20.12.2016, " +
	"typical values of this product: 580, 46, and 6.7 mm2/s at 0, 40, and 100 C (ASTM D445), 879 kg/m3 at 15 C (ISO 12185). " +
	"Between two viscosity points: ASTM D341, log log(v + 0.7) = A - B log T. Density at other temperatures: " +
	"API MPMS 11.1 (ASTM D1250) table 54D, lubricating oils, K0 = 0 and K1 = 0.6278 in metric units, " +
	"read in the ABB/SpiritIT Flow-X Function Reference Manual (CM/FlowX/FR-EN)."

const (
	oilDensity15KgM3 = 879
	oilReferenceC    = 15
	// The constants of table 54D for lubricating oils. K0 is 0 for this group.
	lubricantK0 = 0.0
	lubricantK1 = 0.6278
)

type oilPoint struct {
	celsius, viscosityMM2S float64
}

// oilPoints are the viscosities of the data sheet, in the order of the temperature.
var oilPoints = []oilPoint{{0, 580}, {40, 46}, {100, 6.7}}

// oilAt uses the ASTM D341 line through the two points that enclose celsius, so each
// published point is exact. At checked that celsius is between the first and last point.
func oilAt(celsius float64) properties {
	low, high := oilPoints[0], oilPoints[1]
	if celsius > high.celsius {
		low, high = oilPoints[1], oilPoints[2]
	}
	x, x0, x1 := logKelvin(celsius), logKelvin(low.celsius), logKelvin(high.celsius)
	y0, y1 := walther(low.viscosityMM2S), walther(high.viscosityMM2S)
	y := y0 + (x-x0)/(x1-x0)*(y1-y0)
	viscosity := math.Pow(10, math.Pow(10, y)) - 0.7
	return properties{densityKgM3: oilDensity(celsius), kinematicViscosityM2S: viscosity * 1e-6}
}

// oilDensity corrects the density of 15 C with the volume correction factor of table 54D.
func oilDensity(celsius float64) float64 {
	alpha15 := lubricantK0/(oilDensity15KgM3*oilDensity15KgM3) + lubricantK1/oilDensity15KgM3
	expansion := alpha15 * (celsius - oilReferenceC)
	return oilDensity15KgM3 * math.Exp(-expansion*(1+0.8*expansion))
}

// walther is the left side of the ASTM D341 equation for a viscosity in mm2/s.
func walther(viscosityMM2S float64) float64 {
	return math.Log10(math.Log10(viscosityMM2S + 0.7))
}

func logKelvin(celsius float64) float64 {
	return math.Log10(celsius + zeroCelsiusK)
}
