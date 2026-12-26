// SPDX-License-Identifier: GPL-3.0-or-later

package picture

import (
	"math"

	"oblikovati.org/flow/flow/domain"
)

// Reading is the scalar value at the sample point nearest to a requested location,
// without interpolation or extrapolation.
type Reading struct {
	Point     domain.Point
	Value     float64
	DistanceM float64
}

// ReadAt finds the point in layer closest to at (in metres) and returns its scalar value
// and Euclidean distance. It searches the complete sample in layer and returns false when
// layer has no finite point or its value count does not match its point count.
//
//	reading, ok := picture.ReadAt(layer, domain.Point{0.05, 0, 0})
func ReadAt(layer Layer, at domain.Point) (Reading, bool) {
	if len(layer.Shape.Points) == 0 || len(layer.Values) != len(layer.Shape.Points) {
		return Reading{}, false
	}
	best, bestD2 := -1, math.Inf(1)
	for i, pt := range layer.Shape.Points {
		if d2 := squaredDistance(pt, at); isFiniteValue(layer.Values[i]) && d2 < bestD2 {
			best, bestD2 = i, d2
		}
	}
	if best < 0 {
		return Reading{}, false
	}
	return Reading{
		Point:     domain.Point(layer.Shape.Points[best]),
		Value:     layer.Values[best],
		DistanceM: math.Sqrt(bestD2),
	}, true
}

func squaredDistance(a [3]float64, b domain.Point) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return dx*dx + dy*dy + dz*dz
}

func isFiniteValue(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
