// SPDX-License-Identifier: GPL-3.0-or-later

package picture

import (
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
)

// PreviewClient is the graphics group for the flow domain preview and inside-point marker.
const PreviewClient = "flow.preview"

const (
	previewWallOpacity = 0.35
	previewLidOpacity  = 0.45
	insidePointSize    = 8.0
)

// DomainPreview builds semi-transparent viewport graphics for the assembled fluid
// walls and lids, plus a point marker and "Inside" label when inside is non-nil.
// Coordinates are converted from metres to centimetres.
//
//	graphics := picture.DomainPreview(surface, &seeds.Inside)
func DomainPreview(surface domain.Surface, inside *domain.Point) wire.SetClientGraphicsArgs {
	graphics := wire.SetClientGraphicsArgs{ClientId: PreviewClient, Lane: string(types.GraphicsLanePreview)}
	if node, ok := previewSurfaceNode("walls", surface.Regions, false, types.OverlayRoleSupport, previewWallOpacity); ok {
		graphics.Nodes = append(graphics.Nodes, node)
	}
	if node, ok := previewSurfaceNode("lids", surface.Regions, true, types.OverlayRoleToolpathLead, previewLidOpacity); ok {
		graphics.Nodes = append(graphics.Nodes, node)
	}
	if inside != nil {
		graphics.Nodes = append(graphics.Nodes, insidePointNode(*inside))
	}
	return graphics
}

func previewSurfaceNode(id string, regions []domain.Region, wantOpening bool, role types.OverlayColorRole, opacity float32) (wire.GraphicsNode, bool) {
	prim := wire.GraphicsPrimitive{Kind: "triangles", ColorRole: role, Opacity: opacity}
	indexByPoint := map[domain.Point]int{}
	for _, r := range regions {
		if (r.Patch.Kind() == "opening") != wantOpening {
			continue
		}
		appendPreviewTriangles(&prim, indexByPoint, r.Triangles)
	}
	if len(prim.Indices) == 0 {
		return wire.GraphicsNode{}, false
	}
	return wire.GraphicsNode{Id: id, Primitives: []wire.GraphicsPrimitive{prim}}, true
}

func appendPreviewTriangles(prim *wire.GraphicsPrimitive, indexByPoint map[domain.Point]int, triangles [][3]domain.Point) {
	for _, t := range triangles {
		for _, corner := range t {
			idx, seen := indexByPoint[corner]
			if !seen {
				idx = len(indexByPoint)
				indexByPoint[corner] = idx
				prim.Coordinates = append(prim.Coordinates, shortened(centimetres(corner))...)
			}
			prim.Indices = append(prim.Indices, idx)
		}
	}
}

func insidePointNode(p domain.Point) wire.GraphicsNode {
	coords := shortened(centimetres(p))
	dot := wire.GraphicsPrimitive{
		Kind: "points", Coordinates: coords, Indices: []int{0},
		ColorRole: types.OverlayRoleDomain, PointSize: insidePointSize, OnTop: true,
	}
	label := wire.GraphicsPrimitive{
		Kind: "text", Text: "Inside", Anchor: coords,
		FontSize: labelPoints, ColorRole: types.OverlayRoleDomain, LabelCapsule: true, OnTop: true,
	}
	return wire.GraphicsNode{Id: "inside", Primitives: []wire.GraphicsPrimitive{dot, label}}
}
