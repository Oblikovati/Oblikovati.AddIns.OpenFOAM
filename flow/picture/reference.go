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

// Legible shifts all layers by the reference when the combined range across all layers is
// below 1 % of the largest magnitude, for example 1 Pa at 101325 Pa. The title then names the
// reference. Inputs are not mutated.
//
//	shifted, shown := picture.Legible(layers, shown)
func Legible(layers []Layer, s Shown) ([]Layer, Shown) {
	if s.Reference == 0 {
		return layers, s
	}
	low, high, ok := combinedRange(layers)
	if !ok || high-low >= leastRange*max(math.Abs(low), math.Abs(high)) {
		return layers, s
	}
	shifted := shiftLayers(layers, s.Reference)
	s.Title += " minus " + referenceText(s.Reference) + " " + s.Unit
	s.Reference = 0
	return shifted, s
}

func combinedRange(layers []Layer) (low, high float64, ok bool) {
	for _, layer := range layers {
		if len(layer.Values) == 0 {
			continue
		}
		lo, hi := slices.Min(layer.Values), slices.Max(layer.Values)
		if !ok {
			low, high, ok = lo, hi, true
			continue
		}
		low, high = min(low, lo), max(high, hi)
	}
	return low, high, ok
}

func shiftValues(values []float64, reference float64) []float64 {
	diff := make([]float64, len(values))
	for i, v := range values {
		diff[i] = v - reference
	}
	return diff
}

func legibleValues(values []float64, s Shown) ([]float64, Shown) {
	if s.Reference == 0 || len(values) == 0 {
		return values, s
	}
	lo, hi := slices.Min(values), slices.Max(values)
	if hi-lo >= leastRange*max(math.Abs(lo), math.Abs(hi)) {
		return values, s
	}
	ref := s.Reference
	s.Title += " minus " + referenceText(ref) + " " + s.Unit
	s.Reference = 0
	return shiftValues(values, ref), s
}

func shiftLayers(layers []Layer, reference float64) []Layer {
	shifted := make([]Layer, len(layers))
	for i, layer := range layers {
		layer.Values = shiftValues(layer.Values, reference)
		shifted[i] = layer
	}
	return shifted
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
