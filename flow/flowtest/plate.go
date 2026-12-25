// SPDX-License-Identifier: GPL-3.0-or-later

package flowtest

import (
	"math"

	"oblikovati.org/flow/flow/domain"
)

// PlateWithHoles is the face "plate": a row of square cells of 10 mm. Each has one round hole
// in its center, with 32 corners. The normal is +z.
//
//	face := flowtest.PlateWithHoles(3, 1) // holes of 6 mm and 2 mm
func PlateWithHoles(radiiMM ...float64) domain.Face {
	face := domain.Face{Key: "plate"}
	for i, radius := range radiiMM {
		addCellWithHole(&face, float64(10*i), radius)
	}
	return face
}

func addCellWithHole(face *domain.Face, centerMM, radiusMM float64) {
	const corners = 32
	first := len(face.Vertices)
	for k := range corners {
		angle := 2*math.Pi*float64(k)/corners - 3*math.Pi/4
		x, y := squareOutline(k, corners/4)
		face.Vertices = append(face.Vertices,
			domain.Point{(centerMM + x) / 1000, y / 1000, 0},
			domain.Point{(centerMM + radiusMM*math.Cos(angle)) / 1000, radiusMM * math.Sin(angle) / 1000, 0})
		a, b := first+2*k, first+2*((k+1)%corners)
		face.Triangles = append(face.Triangles, [3]int{a, b, b + 1}, [3]int{a, b + 1, a + 1})
	}
}

// squareOutline is point k on a square of 10 mm, counterclockwise from the
// lowest corner, with exact coordinates that two adjacent cells share.
func squareOutline(k, perSide int) (x, y float64) {
	along := float64(10*(k%perSide))/float64(perSide) - 5
	return [4]float64{along, 5, -along, -5}[k/perSide], [4]float64{-5, along, 5, -along}[k/perSide]
}

// Saddle is the curved face "saddle" around a rim that is not flat, as at a hole in the side of
// a cylinder. Loop 1 is this rim.
//
//	_, err := domain.LidForLoop(flowtest.Saddle(), 1) // "is not flat"
func Saddle() domain.Face {
	const corners = 16
	face := domain.Face{Key: "saddle"}
	for i := range corners {
		sine, cosine := math.Sincos(2 * math.Pi * float64(i) / corners)
		depth := 0.001 * (cosine*cosine - sine*sine)
		face.Vertices = append(face.Vertices, domain.Point{0, 0.010 * cosine, 0.010 * sine}, domain.Point{depth, 0.004 * cosine, 0.004 * sine})
		a, b := 2*i, 2*((i+1)%corners)
		face.Triangles = append(face.Triangles, [3]int{a, b, b + 1}, [3]int{a, b + 1, a + 1})
	}
	return face
}
