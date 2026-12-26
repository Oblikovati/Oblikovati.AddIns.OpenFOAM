// SPDX-License-Identifier: GPL-3.0-or-later

package fluids

import "slices"

// waterSource names where waterTable was read.
const waterSource = "NIST Chemistry WebBook, SRD 69, fluid C7732185 (density: IAPWS-95, viscosity: IAPWS 2008), " +
	"https://webbook.nist.gov/chemistry/fluid/, at 101325 Pa. The row of 0 C is the value of 0.01 C. " +
	"The row of 100 C is the saturated liquid at 101418 Pa, because water boils at 99.97 C at 101325 Pa."

type waterRow struct {
	celsius, densityKgM3, viscosityUPaS float64 // viscosity: dynamic, in 1e-6 Pa s
}

// waterTable has one row for each 5 K, in the order of the temperature.
var waterTable = []waterRow{
	{0, 999.8438, 1791.132},
	{5, 999.9666, 1518.173},
	{10, 999.7025, 1305.900},
	{15, 999.1026, 1137.568},
	{20, 998.2072, 1001.596},
	{25, 997.0476, 890.023},
	{30, 995.6495, 797.222},
	{35, 994.0333, 719.126},
	{40, 992.2164, 652.729},
	{45, 990.2129, 595.769},
	{50, 988.0350, 546.516},
	{55, 985.6931, 503.625},
	{60, 983.1958, 466.035},
	{65, 980.5508, 432.903},
	{70, 977.7646, 403.548},
	{75, 974.8429, 377.416},
	{80, 971.7904, 354.051},
	{85, 968.6114, 333.076},
	{90, 965.3096, 314.175},
	{95, 961.8879, 297.085},
	{100, 958.3491, 281.582},
}

// waterAt interpolates linearly between two rows. At checked that celsius is in the table.
func waterAt(celsius float64) properties {
	i := max(1, slices.IndexFunc(waterTable, func(r waterRow) bool { return r.celsius >= celsius }))
	low, high := waterTable[i-1], waterTable[i]
	share := (celsius - low.celsius) / (high.celsius - low.celsius)
	density := low.densityKgM3 + share*(high.densityKgM3-low.densityKgM3)
	viscosity := 1e-6 * (low.viscosityUPaS + share*(high.viscosityUPaS-low.viscosityUPaS))
	return properties{densityKgM3: density, kinematicViscosityM2S: viscosity / density}
}
