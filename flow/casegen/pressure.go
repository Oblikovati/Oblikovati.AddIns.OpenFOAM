// SPDX-License-Identifier: GPL-3.0-or-later

package casegen

import (
	"math"
	"slices"
	"strconv"

	"oblikovati.org/flow/flow/foamdict"
	"oblikovati.org/flow/flow/study"
)

// KinematicPressure gives the pressure of an incompressible solver in m²/s².
//
//	p := casegen.KinematicPressure(2e5, 998.2)
func KinematicPressure(pa, densityKgM3 float64) float64 { return pa / densityKgM3 }

// PressurePa gives a pressure of an incompressible solver in Pa. It is relative to
// Case.ReferencePressurePa when it comes from a file of the case.
//
//	pa := casegen.PressurePa(200.4, 998.2)
func PressurePa(kinematic, densityKgM3 float64) float64 { return float64(kinematic * densityKgM3) }

// pressureStepsPerPa makes the steps of a relative pressure 1e-9 Pa. This is far below
// each real pressure difference, but above the rounding of the two numbers that are
// subtracted, which is 3e-11 Pa at 2 bar. Equal differences thus give equal digits.
const pressureStepsPerPa = 1e9

// pressureBase changes the pressures of a study into the pressures of its case.
//
// An incompressible flow depends only on pressure differences. With absolute values,
// the drop of a slow flow disappears in the rounding of a high pressure: a pipe with
// 0.07 Pa and an outlet at 2 bar did not converge (OpenFOAM v2512, residual target 1e-6).
type pressureBase struct{ referencePa, densityKgM3 float64 }

func pressureBaseOf(s study.Study) (pressureBase, error) {
	reference, err := referencePressurePa(s)
	return pressureBase{referencePa: reference, densityKgM3: s.Fluid.DensityKgM3}, err
}

// referencePressurePa is the pressure of the first outlet, or of the first total
// pressure inlet when there is no outlet. This is the only place with this rule.
func referencePressurePa(s study.Study) (float64, error) {
	for _, kind := range []study.ConditionKind{study.ConditionPressureOutlet, study.ConditionTotalPressureInlet} {
		i := slices.IndexFunc(s.Conditions, func(c study.Condition) bool { return c.Kind == kind })
		if i >= 0 {
			return s.Conditions[i].SI()
		}
	}
	return 0, nil
}

// relative subtracts in Pa, because the division by the density would round the two
// large numbers again.
func (b pressureBase) relative(pa float64) float64 {
	steps := math.Round((pa - b.referencePa) * pressureStepsPerPa)
	return KinematicPressure(0+steps/pressureStepsPerPa, b.densityKgM3) // 0 and not -0
}

// note is for a person who opens an exported case.
func (b pressureBase) note() ([]byte, error) {
	number := func(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
	return foamdict.Comment(
		"The pressures of this case are relative: p = (pressure - reference pressure) / density",
		"Reference pressure: "+number(b.referencePa)+" Pa",
		"Density: "+number(b.densityKgM3)+" kg/m3",
	)
}
