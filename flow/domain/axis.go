// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import (
	"fmt"
	"math"
)

// Axis is the axis of a face that is a cylinder or a cone, from the CAD kernel. The
// origin is a point of the axis in metres. The direction can have each length that is not
// 0, and each of the two signs.
type Axis struct{ Origin, Direction Point }

// fromCentimetres gives a copy in metres. The direction has no unit.
func (a *Axis) fromCentimetres() *Axis {
	if a == nil {
		return nil
	}
	return &Axis{Origin: metres(a.Origin), Direction: a.Direction}
}

func (a Axis) check() error {
	if offset := a.Origin.length(); math.IsNaN(offset) || math.IsInf(offset, 0) {
		return fmt.Errorf("the origin of the axis is %v, expected finite coordinates", a.Origin)
	}
	if length := a.Direction.length(); !(length > 0) || math.IsInf(length, 0) {
		return fmt.Errorf("the direction of the axis is %v, expected a finite vector that is not 0", a.Direction)
	}
	return nil
}

// tiltFromAxis is the angle in radians between a direction with the length 1 and the axis
// of the face. It is never below the half angle of a cone. The limit of isTilted is also
// good here: a direction with 4 digits passes.
func (f Face) tiltFromAxis(direction Point) float64 {
	axis := f.Axis.Direction.unit()
	away := math.Atan2(direction.cross(axis).length(), math.Abs(direction.dot(axis)))
	tilt := max(away, f.halfAngle())
	if tilt <= flatnessLimit {
		return 0
	}
	return tilt
}

// halfAngle is the angle in radians between the axis of a face and its lines: 0 for a
// cylinder. The host gives the corners of the facets on the CAD surface, also when the
// facets are few or irregular. The places of the corners along the axis and their
// distances from it are thus on one line, and this is the main direction of these points.
func (f Face) halfAngle() float64 {
	axis := f.Axis.Direction.unit()
	var places, radii []float64
	for _, corner := range f.usedCorners() {
		arm := corner.minus(f.Axis.Origin)
		places, radii = append(places, arm.dot(axis)), append(radii, arm.cross(axis).length())
	}
	alongAxis, across := covariance(places, places), covariance(radii, radii)
	return math.Atan2(2*math.Abs(covariance(places, radii)), alongAxis-across) / 2
}

// usedCorners omits the vertices without a triangle, which can be anywhere.
func (f Face) usedCorners() []Point {
	corners := make([]Point, 0, 3*len(f.Triangles))
	for _, t := range f.corners() {
		corners = append(corners, t[0], t[1], t[2])
	}
	return corners
}

func covariance(a, b []float64) float64 {
	meanA, meanB, sum := mean(a), mean(b), 0.0
	for i := range a {
		sum += (a[i] - meanA) * (b[i] - meanB)
	}
	return sum / float64(len(a))
}

func mean(values []float64) float64 {
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}
