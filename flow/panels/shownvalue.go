// SPDX-License-Identifier: GPL-3.0-or-later

package panels

import (
	"cmp"
	"math"
	"strconv"
	"strings"

	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

const litresPerMinute = 60_000 // of 1 m3/s

const (
	usualDigits = 3
	// smallPressure has too many zeros below it for the narrow column of the table.
	smallPressure = 0.001
	// smallError is the flow error in % below which its digits say nothing to the user.
	smallError = 0.0001
)

// pressureUnit is the unit of the legend beside the table. Both keep the unit of the run after a
// change of the study. A run of an older book has none.
func pressureUnit(e studybook.Entry) string {
	return cmp.Or(e.Run.PressureUnit, e.Study.PressureUnit())
}

// shownValue is the number and the unit of a value for the user. The engine gives SI units.
func shownValue(v pipeline.ReportedValue, unitOfPressure string) string {
	switch v.Unit {
	case "m3/s":
		return numberInRow(v.Name, math.Abs(v.Value)*litresPerMinute) + " l/min"
	case "Pa":
		if strings.HasSuffix(v.Name, ".shear") {
			return pressureText(v.Value, "Pa")
		}
		return pressureText(v.Value, unitOfPressure)
	case "N", "N*m":
		if math.Abs(v.Value) > 0 && math.Abs(v.Value) < smallPressure {
			return compact(v.Value, usualDigits) + " " + v.Unit
		}
	}
	return numberInRow(v.Name, v.Value) + " " + v.Unit
}

func numberInRow(name string, number float64) string {
	if name == "massBalance" && math.Abs(number) < smallError {
		return "< " + readable(smallError)
	}
	if math.Abs(number) >= 1000 { // 3 digits would change the number that a user compares
		return strconv.FormatFloat(number, 'f', 0, 64)
	}
	return readable(number)
}

// pressureText has in each unit as many digits as in Pa. With 3 digits, an outlet at 1.01325 bar
// would have 1.01 bar, and the inlet too.
func pressureText(pa float64, unit string) string {
	pascals, err := study.PascalsOf(unit)
	if err != nil { // only a damaged document
		pascals, unit = 1, "Pa"
	}
	return compact(pa/pascals, pascalDigits(pa)) + " " + unit
}

// pascalDigits is 3, or the number of digits before the point.
func pascalDigits(pa float64) int {
	return max(usualDigits, len(strconv.FormatFloat(math.Trunc(math.Abs(pa)), 'f', 0, 64)))
}

// compact gives a small number the form of the legend, for example "6.9e-7" for 0.069 Pa in bar.
func compact(value float64, digits int) string {
	rounded, err := strconv.ParseFloat(numberText(value, digits), 64)
	if err != nil {
		return notKnown
	}
	if rounded == 0 || math.Abs(rounded) >= smallPressure {
		return strconv.FormatFloat(rounded, 'f', -1, 64)
	}
	return strings.Replace(strconv.FormatFloat(rounded, 'e', -1, 64), "e-0", "e-", 1)
}
