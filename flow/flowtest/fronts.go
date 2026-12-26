// SPDX-License-Identifier: GPL-3.0-or-later

package flowtest

import (
	"math"

	"oblikovati.org/flow/flow/domain"
)

// SteppedSnapshot is a turned part of 30 mm with a port of 10 mm from x = 0 to 60 mm, which goes
// into a chamber of 20 mm up to x = 100 mm. The rim of the face "step" is the end of the port and
// not the end of the channel.
//
//	snap := flowtest.SteppedSnapshot(32)
func SteppedSnapshot(segments int) domain.Snapshot {
	face := func(key string, x0, d0, x1, d1 float64) TurnedFace {
		return TurnedFace{Key: key, Corners: []ProfileCorner{{x0, d0}, {x1, d1}}}
	}
	return TurnedSnapshot(segments,
		face("end-0", 0, 10, 0, 30), face("outer", 0, 30, 100, 30), face("end-1", 100, 30, 100, 20),
		face("chamber", 100, 20, 60, 20), face("step", 60, 20, 60, 10), face("port", 60, 10, 0, 10))
}

// AngleSnapshot is an L of 40 mm by 40 mm with legs of 10 mm and a width of 30 mm. A square
// channel of 10 mm goes through the upright leg, from the face "outside" to the face "inside".
// The channel ends at the two faces, but the other leg goes beyond the space in front of "inside".
//
//	snap := flowtest.AngleSnapshot()
func AngleSnapshot() domain.Snapshot {
	outline := []domain.Point{{10, 0, 10}, {10, 0, 40}, {0, 0, 40}, {0, 0, 0}, {40, 0, 0}, {40, 0, 10}}
	return domain.Snapshot{BodyKey: "angle", Faces: []domain.Face{
		flippedFace(plateAround("outside", 0, 0)), plateAround("inside", 10, 10), squareBore("bore", 0, 10),
		plane("top", domain.Point{0, 0, 40}, domain.Point{10, 0, 40}, domain.Point{10, 30, 40}, domain.Point{0, 30, 40}),
		plane("base", domain.Point{10, 0, 10}, domain.Point{40, 0, 10}, domain.Point{40, 30, 10}, domain.Point{10, 30, 10}),
		plane("right", domain.Point{40, 0, 0}, domain.Point{40, 30, 0}, domain.Point{40, 30, 10}, domain.Point{40, 0, 10}),
		plane("bottom", domain.Point{0, 0, 0}, domain.Point{0, 30, 0}, domain.Point{40, 30, 0}, domain.Point{40, 0, 0}),
		plane("front", outline...), flippedFace(plane("back", movedY(outline, 30)...)),
	}}
}

// Tilted turns a part around an axis through the origin. The axis can have each length above 0. A
// part has the same openings in each direction, so each rule about them must give the same answer.
//
//	snap := flowtest.Tilted(flowtest.SteppedSnapshot(32), domain.Point{1, 2, 3}, 30)
func Tilted(snap domain.Snapshot, axis domain.Point, degrees float64) domain.Snapshot {
	faces := make([]domain.Face, len(snap.Faces))
	for i, f := range snap.Faces {
		faces[i] = f
		faces[i].Vertices = make([]domain.Point, len(f.Vertices))
		for j, v := range f.Vertices {
			faces[i].Vertices[j] = turnedAround(axis, degrees*math.Pi/180, v)
		}
	}
	snap.Faces = faces
	return snap
}

// turnedAround uses the formula of Rodrigues.
func turnedAround(axis domain.Point, rad float64, p domain.Point) domain.Point {
	length := math.Hypot(math.Hypot(axis[0], axis[1]), axis[2])
	u := domain.Point{axis[0] / length, axis[1] / length, axis[2] / length}
	along := (u[0]*p[0] + u[1]*p[1] + u[2]*p[2]) * (1 - math.Cos(rad))
	across := domain.Point{u[1]*p[2] - u[2]*p[1], u[2]*p[0] - u[0]*p[2], u[0]*p[1] - u[1]*p[0]}
	var turned domain.Point
	for i := range p {
		turned[i] = p[i]*math.Cos(rad) + across[i]*math.Sin(rad) + u[i]*along
	}
	return turned
}

// plane is a flat face through corners in millimetres, counterclockwise from outside. Each corner
// must see the first one.
func plane(key string, corners ...domain.Point) domain.Face {
	f := domain.Face{Key: key}
	for _, c := range corners {
		f.Vertices = append(f.Vertices, metresOf(c))
	}
	for i := 1; i+1 < len(corners); i++ {
		f.Triangles = append(f.Triangles, [3]int{0, i, i + 1})
	}
	return f
}

func metresOf(mm domain.Point) domain.Point {
	return domain.Point{mm[0] / 1000, mm[1] / 1000, mm[2] / 1000}
}

func movedY(corners []domain.Point, byMM float64) []domain.Point {
	moved := make([]domain.Point, len(corners))
	for i, c := range corners {
		moved[i] = domain.Point{c[0], c[1] + byMM, c[2]}
	}
	return moved
}

func flippedFace(f domain.Face) domain.Face {
	for i, t := range f.Triangles {
		f.Triangles[i] = [3]int{t[0], t[2], t[1]}
	}
	return f
}

// channelCorners are those of the square channel at one place along x, counterclockwise from +x.
func channelCorners(xMM float64) [4]domain.Point {
	return [4]domain.Point{{xMM, 10, 20}, {xMM, 20, 20}, {xMM, 20, 30}, {xMM, 10, 30}}
}

// plateAround is the upright leg around the channel. It looks to +x.
func plateAround(key string, xMM, lowMM float64) domain.Face {
	outer := [4]domain.Point{{xMM, 0, lowMM}, {xMM, 30, lowMM}, {xMM, 30, 40}, {xMM, 0, 40}}
	return squareStrip(key, outer, channelCorners(xMM))
}

func squareBore(key string, fromMM, toMM float64) domain.Face {
	return flippedFace(squareStrip(key, channelCorners(fromMM), channelCorners(toMM)))
}

// squareStrip joins two squares with four flat sides.
func squareStrip(key string, first, second [4]domain.Point) domain.Face {
	f := domain.Face{Key: key}
	for i := range first {
		f.Vertices = append(f.Vertices, metresOf(first[i]), metresOf(second[i]))
		a, b := 2*i, 2*((i+1)%len(first))
		f.Triangles = append(f.Triangles, [3]int{a, b, b + 1}, [3]int{a, b + 1, a + 1})
	}
	return f
}
