// SPDX-License-Identifier: GPL-3.0-or-later

package picture_test

import (
	"math"
	"testing"

	"oblikovati.org/api/types"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/vtp"
)

func gridEdges(count int) vtp.PolyData {
	points := make([][3]float64, 0, 2*count)
	edges := make([][2]int, 0, count)
	for i := range count {
		x := float64(i) * 0.001 // 0 to (count-1) mm
		points = append(points, [3]float64{x, 0, 0}, [3]float64{x, 0.001, 0})
		edges = append(edges, [2]int{2 * i, 2*i + 1})
	}
	return vtp.PolyData{Points: points, Edges: edges}
}

func expectEdgesNearX(t *testing.T, coords []float64, wantXCm, tolCm float64) {
	t.Helper()
	for i := 0; i < len(coords); i += 3 {
		if math.Abs(coords[i]-wantXCm) > tolCm {
			t.Errorf("kept edge at x=%g cm, want within %g cm of %g cm", coords[i], tolCm, wantXCm)
		}
	}
}

func TestLargeMeshShowsTheNearestEdges(t *testing.T) {
	mesh := gridEdges(100)
	focus := domain.Point{0.050, 0.0005, 0} // at edge 50 (50 mm)
	graphics, partial := picture.Mesh(mesh, nil, &focus, 10)
	if !partial || graphics.ClientId != picture.MeshClient || graphics.Lane != string(types.GraphicsLaneOverlay) {
		t.Fatalf("got partial=%v client=%q lane=%q", partial, graphics.ClientId, graphics.Lane)
	}
	lines := graphics.Nodes[0].Primitives[0]
	if lines.Kind != "lines" || len(lines.Indices) != 20 {
		t.Fatalf("got %q with %d indices, want lines with 20 indices (10 edges)", lines.Kind, len(lines.Indices))
	}
	expectEdgesNearX(t, lines.Coordinates, 5.0, 0.61)

	// Without focus, it focuses on the first bad face.
	bad := []pipeline.BadFaces{{
		Set: "nonOrthoFaces",
		Shape: vtp.PolyData{
			Points:    [][3]float64{{0.080, 0, 0}, {0.081, 0, 0}, {0.080, 0.001, 0}},
			Triangles: [][3]int{{0, 1, 2}},
		},
	}}
	graphicsBad, partialBad := picture.Mesh(mesh, bad, nil, 10)
	if !partialBad || len(graphicsBad.Nodes) != 2 {
		t.Fatalf("got partial=%v nodes=%d, want true and 2 nodes", partialBad, len(graphicsBad.Nodes))
	}
	expectEdgesNearX(t, graphicsBad.Nodes[0].Primitives[0].Coordinates, 8.0, 0.7)
	badNode := graphicsBad.Nodes[1]
	if len(badNode.Primitives) != 2 || badNode.Primitives[0].Kind != "triangles" ||
		badNode.Primitives[0].ColorRole != types.OverlayRoleLoad || badNode.Primitives[1].Text != "nonOrthoFaces" {
		t.Errorf("bad face node = %+v, want red triangles and label nonOrthoFaces", badNode)
	}
}

func TestMeshShowsBadPointsWhenNoTriangles(t *testing.T) {
	mesh := gridEdges(4)
	bad := []pipeline.BadFaces{{
		Set: "zeroVolumeCells",
		Shape: vtp.PolyData{
			Points: [][3]float64{{0.05, 0, 0}, {0.06, 0, 0}},
		},
	}}
	graphics, partial := picture.Mesh(mesh, bad, nil, picture.Budget)
	if partial || len(graphics.Nodes) != 2 {
		t.Fatalf("got partial=%v nodes=%d, want false and 2", partial, len(graphics.Nodes))
	}
	badNode := graphics.Nodes[1]
	if len(badNode.Primitives) != 2 || badNode.Primitives[0].Kind != "points" ||
		badNode.Primitives[0].ColorRole != types.OverlayRoleLoad || badNode.Primitives[1].Text != "zeroVolumeCells" {
		t.Errorf("bad point node = %+v, want red points and label zeroVolumeCells", badNode)
	}
}
