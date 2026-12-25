// SPDX-License-Identifier: GPL-3.0-or-later

package picture

import (
	"math"
	"slices"
	"strconv"
)

const (
	// leastRange is the smallest range of the values, as a part of the largest one, that the
	// numbers of the legend can show. The host writes 5 numbers with 4 digits, so with 1 % two
	// neighbours are different by 2 or more in the last digit.
	leastRange = 0.01
	// referenceDigits leaves out the digits that a change of the unit adds.
	referenceDigits = 10
)

// Legible gives differences from the reference when the values change only a little on the way
// through a large pressure, for example by 1 Pa at 101325 Pa. The title then names the
// reference. All other values stay as they are.
//
//	graphics, legend, err := picture.ResultSurface(walls, picture.Legible(shown), picture.Budget)
func Legible(s Shown) Shown {
	if s.Reference == 0 || len(s.Values) == 0 {
		return s
	}
	low, high := slices.Min(s.Values), slices.Max(s.Values)
	if high-low >= leastRange*max(math.Abs(low), math.Abs(high)) {
		return s
	}
	differences := make([]float64, len(s.Values))
	for i, v := range s.Values {
		differences[i] = v - s.Reference
	}
	s.Title += " minus " + referenceText(s.Reference) + " " + s.Unit
	s.Values, s.Reference = differences, 0
	return s
}

func referenceText(value float64) string {
	return strconv.FormatFloat(withDigits(value, referenceDigits), 'f', -1, 64)
}

// withDigits rounds a number to this number of digits.
func withDigits(number float64, digits int) float64 {
	rounded, err := strconv.ParseFloat(strconv.FormatFloat(number, 'g', digits, 64), 64)
	if err != nil { // only an infinite result, which is no number for the window
		return number
	}
	return rounded
}
