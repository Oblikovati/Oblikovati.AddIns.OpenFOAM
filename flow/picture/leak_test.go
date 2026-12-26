// SPDX-License-Identifier: GPL-3.0-or-later

package picture_test

import (
	"slices"
	"testing"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/vtp"
)

func TestLeakIsInCentimetres(t *testing.T) {
	path := vtp.PolyData{
		Points: [][3]float64{{0.01, 0, 0}, {0.05, 0.02, 0}, {0.10, 0, 0}},
		Lines:  [][]int{{0, 1, 2}},
	}
	got := picture.Leak(path)
	if got.ClientId != picture.LeakClient || got.Lane != string(types.GraphicsLaneOverlay) {
		t.Fatalf("got client=%q lane=%q, want %q and overlay", got.ClientId, got.Lane, picture.LeakClient)
	}
	if len(got.Nodes) != 1 || len(got.Nodes[0].Primitives) != 3 {
		t.Fatalf("got %+v, want 1 node with line, endpoints, and label", got.Nodes)
	}
	prims := got.Nodes[0].Primitives
	checkLeakLine(t, prims[0], []float64{1, 0, 0, 5, 2, 0, 10, 0, 0}, []int{0, 1, 1, 2})
	checkLeakEnds(t, prims[1], []float64{1, 0, 0, 10, 0, 0})
	checkLeakLabel(t, prims[2], []float64{5, 2, 0})
}

func checkLeakLine(t *testing.T, p wire.GraphicsPrimitive, wantCoords []float64, wantIndices []int) {
	t.Helper()
	if p.Kind != "lines" || p.LineWeight != 3 || p.LineSpace != types.ScreenSpace || p.ColorRole != types.OverlayRoleLoad || !p.OnTop {
		t.Errorf("got line style %+v, want 3px screen-space error line on top", p)
	}
	if !slices.Equal(p.Coordinates, wantCoords) || !slices.Equal(p.Indices, wantIndices) {
		t.Errorf("got line coords=%v indices=%v, want %v and %v", p.Coordinates, p.Indices, wantCoords, wantIndices)
	}
}

func checkLeakEnds(t *testing.T, p wire.GraphicsPrimitive, wantCoords []float64) {
	t.Helper()
	if p.Kind != "points" || p.PointSize <= 0 || p.ColorRole != types.OverlayRoleLoad || !p.OnTop {
		t.Errorf("got ends style %+v, want error points on top", p)
	}
	if !slices.Equal(p.Coordinates, wantCoords) || !slices.Equal(p.Indices, []int{0, 1}) {
		t.Errorf("got ends coords=%v indices=%v, want %v and [0 1]", p.Coordinates, p.Indices, wantCoords)
	}
}

func checkLeakLabel(t *testing.T, p wire.GraphicsPrimitive, wantAnchor []float64) {
	t.Helper()
	if p.Kind != "text" || p.Text != "Leak" || !p.LabelCapsule || !p.OnTop || p.ColorRole != types.OverlayRoleLoad {
		t.Errorf("got label style %+v, want Leak capsule on top", p)
	}
	if !slices.Equal(p.Anchor, wantAnchor) {
		t.Errorf("got label anchor %v, want %v cm", p.Anchor, wantAnchor)
	}
}

func TestLeakTwoPointsAndEmptyPath(t *testing.T) {
	empty := picture.Leak(vtp.PolyData{})
	if empty.ClientId != picture.LeakClient || len(empty.Nodes) != 0 {
		t.Errorf("empty path: got %+v, want no nodes", empty)
	}
	two := picture.Leak(vtp.PolyData{Points: [][3]float64{{0, 0, 0}, {0.10, 0, 0}}})
	if len(two.Nodes) != 1 || len(two.Nodes[0].Primitives) != 3 {
		t.Fatalf("two-point path: got %+v, want 1 node with 3 primitives", two.Nodes)
	}
	checkLeakLine(t, two.Nodes[0].Primitives[0], []float64{0, 0, 0, 10, 0, 0}, []int{0, 1})
	checkLeakLabel(t, two.Nodes[0].Primitives[2], []float64{5, 0, 0})
}

func TestLeakShowsOnlyFirstShortestPath(t *testing.T) {
	// snappyHexMesh writes one polyline per shortestPathSet iteration.
	path := vtp.PolyData{
		Points: [][3]float64{
			{0.01, 0, 0}, {0.05, 0, 0}, {0.10, 0, 0},
			{0.01, 0.002, 0}, {0.05, 0.002, 0}, {0.10, 0.002, 0},
		},
		Lines: [][]int{{0, 1, 2}, {3, 4, 5}},
	}
	got := picture.Leak(path)
	if len(got.Nodes) != 1 {
		t.Fatalf("got %d nodes, want 1", len(got.Nodes))
	}
	prims := got.Nodes[0].Primitives
	checkLeakLine(t, prims[0], []float64{1, 0, 0, 5, 0, 0, 10, 0, 0}, []int{0, 1, 1, 2})
	checkLeakEnds(t, prims[1], []float64{1, 0, 0, 10, 0, 0})
	checkLeakLabel(t, prims[2], []float64{5, 0, 0})
}
