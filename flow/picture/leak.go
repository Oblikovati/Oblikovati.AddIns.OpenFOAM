// SPDX-License-Identifier: GPL-3.0-or-later

package picture

import (
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/vtp"
)

// LeakClient is the graphics group for the leak path of a failed mesh.
const LeakClient = "flow.leak"

const (
	leakLineWidth = 3.0
	leakPointSize = 8.0
)

// Leak returns the overlay graphics for a leak path in centimetres: a 3-pixel
// error-colored line, a point marker at each end, and a "Leak" label capsule.
// When snappyHexMesh writes multiple parallel paths from repeated iterations,
// Leak shows the first (shortest) path so the open end stays clear.
//
//	graphics := picture.Leak(path)
func Leak(path vtp.PolyData) wire.SetClientGraphicsArgs {
	graphics := wire.SetClientGraphicsArgs{ClientId: LeakClient, Lane: string(types.GraphicsLaneOverlay)}
	track := primaryLeakTrack(path)
	if len(track) == 0 {
		return graphics
	}
	graphics.Nodes = []wire.GraphicsNode{{
		Id: "leak",
		Primitives: []wire.GraphicsPrimitive{
			leakLinePrimitive(track),
			leakEndPrimitive(track),
			leakLabelPrimitive(leakLabelAnchor(track)),
		},
	}}
	return graphics
}

// primaryLeakTrack returns the points of the first continuous leak path.
// snappyHexMesh runs shortestPathSet for up to 50 iterations, writing one
// disconnected polyline per iteration; taking the first track avoids a dense
// bundle of parallel lines across the same opening.
func primaryLeakTrack(path vtp.PolyData) [][3]float64 {
	if len(path.Points) == 0 {
		return nil
	}
	indices := firstLineIndices(path)
	track := make([][3]float64, len(indices))
	for i, idx := range indices {
		track[i] = path.Points[idx]
	}
	return track
}

func firstLineIndices(path vtp.PolyData) []int {
	if indices := joinedFirstLine(path.Lines); len(indices) > 0 {
		return indices
	}
	indices := make([]int, len(path.Points))
	for i := range path.Points {
		indices[i] = i
	}
	return indices
}

func joinedFirstLine(lines [][]int) []int {
	var indices []int
	for _, line := range lines {
		if len(line) == 0 {
			continue
		}
		if len(indices) == 0 {
			indices = append(indices, line...)
			continue
		}
		if line[0] != indices[len(indices)-1] {
			break
		}
		indices = append(indices, line[1:]...)
	}
	return indices
}

func leakLinePrimitive(track [][3]float64) wire.GraphicsPrimitive {
	coords := make([]float64, 0, len(track)*3)
	indices := make([]int, 0, max(len(track)-1, 0)*2)
	for i, p := range track {
		coords = append(coords, shortened(centimetres(p))...)
		if i > 0 {
			indices = append(indices, i-1, i)
		}
	}
	return wire.GraphicsPrimitive{
		Kind:        "lines",
		Coordinates: coords,
		Indices:     indices,
		ColorRole:   types.OverlayRoleLoad,
		LineWeight:  leakLineWidth,
		LineSpace:   types.ScreenSpace,
		OnTop:       true,
	}
}

func leakEndPrimitive(track [][3]float64) wire.GraphicsPrimitive {
	first, last := track[0], track[len(track)-1]
	coords := append(shortened(centimetres(first)), shortened(centimetres(last))...)
	return wire.GraphicsPrimitive{
		Kind:        "points",
		Coordinates: coords,
		Indices:     []int{0, 1},
		ColorRole:   types.OverlayRoleLoad,
		PointSize:   leakPointSize,
		OnTop:       true,
	}
}

func leakLabelAnchor(track [][3]float64) domain.Point {
	if len(track) == 2 {
		a, b := track[0], track[1]
		return domain.Point{(a[0] + b[0]) / 2, (a[1] + b[1]) / 2, (a[2] + b[2]) / 2}
	}
	return track[len(track)/2]
}

func leakLabelPrimitive(anchor domain.Point) wire.GraphicsPrimitive {
	return wire.GraphicsPrimitive{
		Kind:         "text",
		Text:         "Leak",
		Anchor:       shortened(centimetres(anchor)),
		FontSize:     labelPoints,
		ColorRole:    types.OverlayRoleLoad,
		LabelCapsule: true,
		OnTop:        true,
	}
}
