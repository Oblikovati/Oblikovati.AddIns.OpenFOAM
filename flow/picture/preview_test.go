// SPDX-License-Identifier: GPL-3.0-or-later

package picture_test

import (
	"math"
	"slices"
	"testing"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/hosttest"
	"oblikovati.org/flow/flow/picture"
)

func TestDomainPreviewShowsWallsAndInsidePoint(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16)
	surface, err := domain.Assemble(flowtest.PipeStudy(snap), snap)
	if err != nil {
		t.Fatal(err)
	}
	inside := domain.Point{0.05, 0.001, -0.002}
	g := picture.DomainPreview(surface, &inside)

	if g.ClientId != picture.PreviewClient || g.Lane != string(types.GraphicsLanePreview) {
		t.Fatalf("got client=%q lane=%q, want %q and %q", g.ClientId, g.Lane, picture.PreviewClient, types.GraphicsLanePreview)
	}
	expectPreviewTriangles(t, previewNode(t, g.Nodes, "walls"))
	expectPreviewTriangles(t, previewNode(t, g.Nodes, "lids"))
	expectInsideMarker(t, previewNode(t, g.Nodes, "inside"), []float64{5, 0.1, -0.2})

	desk := hosttest.NewDesk()
	desk.AddPart("Pipe", snap)
	if _, err := client.New(desk).Graphics().Set(g); err != nil {
		t.Errorf("host refused DomainPreview graphics: %v", err)
	}
	noInside := picture.DomainPreview(surface, nil)
	if slices.ContainsFunc(noInside.Nodes, func(n wire.GraphicsNode) bool { return n.Id == "inside" }) {
		t.Errorf("got inside node when inside == nil: %+v", noInside.Nodes)
	}
}

func expectPreviewTriangles(t *testing.T, node wire.GraphicsNode) {
	t.Helper()
	if len(node.Primitives) != 1 || node.Primitives[0].Kind != "triangles" || len(node.Primitives[0].Indices) == 0 {
		t.Errorf("got node %q primitives %+v, want triangles", node.Id, node.Primitives)
	}
	if op := node.Primitives[0].Opacity; op <= 0 || op >= 1 {
		t.Errorf("node %q: got opacity %g, want semi-transparent (0, 1)", node.Id, op)
	}
}

func expectInsideMarker(t *testing.T, node wire.GraphicsNode, wantCm []float64) {
	t.Helper()
	if len(node.Primitives) != 2 || node.Primitives[0].Kind != "points" || node.Primitives[1].Kind != "text" || node.Primitives[1].Text != "Inside" {
		t.Fatalf("got inside node %+v, want points + text Inside", node)
	}
	for i := range 3 {
		if math.Abs(node.Primitives[0].Coordinates[i]-wantCm[i]) > 1e-4 || math.Abs(node.Primitives[1].Anchor[i]-wantCm[i]) > 1e-4 {
			t.Errorf("axis %d: got point=%v anchor=%v, want %v cm", i, node.Primitives[0].Coordinates, node.Primitives[1].Anchor, wantCm)
		}
	}
}

func previewNode(t *testing.T, nodes []wire.GraphicsNode, id string) wire.GraphicsNode {
	t.Helper()
	i := slices.IndexFunc(nodes, func(n wire.GraphicsNode) bool { return n.Id == id })
	if i < 0 {
		t.Fatalf("no node %q in %+v", id, nodes)
	}
	return nodes[i]
}
