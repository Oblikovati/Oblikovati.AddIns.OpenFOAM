// SPDX-License-Identifier: GPL-3.0-or-later

package fluids

import "math"

// airSource names the formulas of airAt and their constants.
const airSource = "Dry air at 101325 Pa. Density: ideal gas law with R = 287.05 J/(kg K). Viscosity: " +
	"Sutherland formula mu = beta T^1.5 / (T + S) with beta = 1.458e-6 kg/(s m K^0.5) and S = 110.4 K, " +
	"U.S. Standard Atmosphere, 1976, equation 51, https://ntrs.nasa.gov/citations/19770009539."

const (
	standardPressurePa  = 101325
	airGasConstantJKgK  = 287.05
	sutherlandBeta      = 1.458e-6 // kg/(s m K^0.5)
	sutherlandConstantK = 110.4
	zeroCelsiusK        = 273.15
)

func airAt(celsius float64) properties {
	kelvin := celsius + zeroCelsiusK
	density := standardPressurePa / (airGasConstantJKgK * kelvin)
	viscosity := sutherlandBeta * math.Pow(kelvin, 1.5) / (kelvin + sutherlandConstantK)
	return properties{densityKgM3: density, kinematicViscosityM2S: viscosity / density}
}
