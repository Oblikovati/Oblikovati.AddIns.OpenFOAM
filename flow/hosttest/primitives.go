// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest

import (
	"errors"
	"fmt"
	"slices"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// The live host also refuses numbers that are not finite. JSON has no such numbers, so the
// typed client or the reader of the request refuses them before a check of this file.

var (
	geometryKinds = []string{"lines", "lineStrip", "points", "triangles", "triangleStrip", "triangleFan"}
	lineTypes     = []string{"", "continuous", "dashed", "dotted"}
	pointStyles   = []string{"", "circle", "cross", "dot", "plus", "square"}
)

func (part *openDocument) checkNodes(nodes []wire.GraphicsNode) error {
	known := map[string]bool{}
	for i, n := range nodes {
		if n.Id != "" && known[n.Id] {
			return fmt.Errorf("nodes[%d] %q: expected a different id for each node", i, n.Id)
		}
		known[n.Id] = true
		if err := part.checkNode(n); err != nil {
			return fmt.Errorf("nodes[%d] %q: %w", i, n.Id, err)
		}
	}
	return nil
}

func (part *openDocument) checkNode(n wire.GraphicsNode) error {
	if err := errors.Join(checkTransform(n.Transform), checkOpacity(n.Opacity)); err != nil {
		return err
	}
	if n.ComponentKey != "" {
		return fmt.Errorf("componentKey %q is not supported yet: expected graphics in document coordinates", n.ComponentKey)
	}
	for i, p := range n.Primitives {
		if err := part.checkPrimitive(p); err != nil {
			return fmt.Errorf("primitives[%d] %q: %w", i, p.Kind, err)
		}
	}
	return nil
}

// checkTransform accepts an empty matrix, which means no motion.
func checkTransform(cells []float64) error {
	if len(cells) == 0 {
		return nil
	}
	if len(cells) != 16 {
		return fmt.Errorf("transform with %d cells: expected 16 finite cells, row by row", len(cells))
	}
	if !slices.Equal(cells[12:], []float64{0, 0, 0, 1}) {
		return fmt.Errorf("transform with the last row %v: expected [0, 0, 0, 1]", cells[12:])
	}
	return nil
}

func checkOpacity(opacity float32) error {
	if opacity < 0 || opacity > 1 {
		return fmt.Errorf("opacity %g: expected 0 to 1", opacity)
	}
	return nil
}

func (part *openDocument) checkPrimitive(p wire.GraphicsPrimitive) error {
	for _, err := range []error{checkOpacity(p.Opacity), checkStyles(p), checkColors(p.Color, 0, 1), checkMappers(p.MapperName, p.ColorMapper)} {
		if err != nil {
			return err
		}
	}
	switch p.Kind {
	case "text":
		return checkLabel(p)
	case "surface", "curve":
		return part.checkShape(p)
	case "image":
		return errors.New("not supported yet: the view draws no image")
	}
	if !slices.Contains(geometryKinds, p.Kind) {
		return fmt.Errorf("expected one of %q, \"text\", \"surface\", or \"curve\"", geometryKinds)
	}
	return checkGeometry(p)
}

func checkStyles(p wire.GraphicsPrimitive) error {
	if !slices.Contains(lineTypes, p.LineType) {
		return fmt.Errorf("lineType %q: expected one of %q", p.LineType, lineTypes)
	}
	if !slices.Contains(pointStyles, p.PointStyle) {
		return fmt.Errorf("pointStyle %q: expected one of %q", p.PointStyle, pointStyles)
	}
	if min(p.LineWeight, p.PointSize, p.FontSize) < 0 {
		return fmt.Errorf("lineWeight %g, pointSize %g, fontSize %g: expected 0 or a positive size", p.LineWeight, p.PointSize, p.FontSize)
	}
	if p.LineSpace != 0 && p.LineSpace != types.ScreenSpace {
		return fmt.Errorf("lineSpace %d is not supported yet: expected screen space %d", p.LineSpace, types.ScreenSpace)
	}
	if len(p.TextureCoords) != 0 {
		return errors.New("textureCoords are not supported yet: the view draws no image")
	}
	return nil
}

// checkColors takes the permitted numbers of colors.
func checkColors(cells []float32, counts ...int) error {
	if len(cells)%4 != 0 || !slices.Contains(counts, len(cells)/4) {
		return fmt.Errorf("%d color cells: expected 4 for each color and %v colors", len(cells), counts)
	}
	return checkColorCells(cells)
}

func checkColorCells(cells []float32) error {
	if i := slices.IndexFunc(cells, func(c float32) bool { return c < 0 || c > 1 }); i >= 0 {
		return fmt.Errorf("color cell %g: expected 0 to 1", cells[i])
	}
	return nil
}

// checkMappers accepts no name and no mapper. The desk does not register color mappers.
func checkMappers(name string, mapper *wire.GraphicsColorMapper) error {
	if name != "" && !types.IsBuiltInColormap(name) {
		return fmt.Errorf("mapperName %q: expected a registered or built-in color mapper", name)
	}
	if mapper == nil {
		return nil
	}
	if len(mapper.Values) < 2 || len(mapper.Colors) != 4*len(mapper.Values) {
		return fmt.Errorf("color mapper with %d values and %d color cells: expected 2 or more values and 4 cells for each", len(mapper.Values), len(mapper.Colors))
	}
	if !slices.IsSorted(mapper.Values) {
		return fmt.Errorf("color mapper values %v: expected finite values in ascending order", mapper.Values)
	}
	return checkColorCells(mapper.Colors)
}

func checkLabel(p wire.GraphicsPrimitive) error {
	if p.Behavior != 0 && p.Behavior != types.FrontFacingAndPixelScalingBehavior {
		return fmt.Errorf("behavior %d is not supported yet: expected %d, a label that faces the view with a size in pixels", p.Behavior, types.FrontFacingAndPixelScalingBehavior)
	}
	if len(p.Anchor) != 3 {
		return fmt.Errorf("anchor %v: expected 3 finite coordinates", p.Anchor)
	}
	return nil
}

// checkShape refuses each curve, because a snapshot has no edge keys.
func (part *openDocument) checkShape(p wire.GraphicsPrimitive) error {
	if p.TransientKey != 0 {
		return fmt.Errorf("transientKey %d is not supported yet: expected a bodyKey", p.TransientKey)
	}
	if p.BodyKey == "" {
		return fmt.Errorf("bodyKey %q: expected the reference key of a part of the model", p.BodyKey)
	}
	if p.Kind == "curve" || !part.hasShape(p.BodyKey) {
		return fmt.Errorf("bodyKey [%q]: expected the reference key of a body, face, or edge of the active part", p.BodyKey)
	}
	return nil
}

func checkGeometry(p wire.GraphicsPrimitive) error {
	if len(p.Coordinates)%3 != 0 {
		return fmt.Errorf("%d coordinates: expected 3 finite numbers for each vertex", len(p.Coordinates))
	}
	vertices := len(p.Coordinates) / 3
	if i := slices.IndexFunc(p.Indices, func(index int) bool { return index < 0 || index >= vertices }); i >= 0 {
		return fmt.Errorf("index %d: expected 0 to %d, exclusive", p.Indices[i], vertices)
	}
	corners := cornerCount(p)
	if size := map[string]int{"lines": 2, "triangles": 3}[p.Kind]; size != 0 && corners%size != 0 {
		return fmt.Errorf("%d corners: expected a multiple of %d", corners, size)
	}
	if !slices.Contains([]int{0, 3, 3 * vertices}, len(p.Normals)) {
		return fmt.Errorf("%d normal cells: expected 3, or 3 for each of the %d vertices", len(p.Normals), vertices)
	}
	if !slices.Contains([]int{0, vertices}, len(p.Scalars)) {
		return fmt.Errorf("%d scalars: expected one finite number for each of the %d vertices", len(p.Scalars), vertices)
	}
	return checkVertexColors(p, vertices)
}

// cornerCount is the number of vertices when the primitive has no indices.
func cornerCount(p wire.GraphicsPrimitive) int {
	if len(p.Indices) == 0 {
		return len(p.Coordinates) / 3
	}
	return len(p.Indices)
}

func checkVertexColors(p wire.GraphicsPrimitive, vertices int) error {
	switch types.GraphicsColorBinding(p.ColorBinding) {
	case types.GraphicsColorOverall:
		return checkColors(p.Colors, 0, 1, vertices)
	case types.GraphicsColorPerItem:
		return checkColors(p.Colors, 0, itemCount(p))
	case "", types.GraphicsColorPerVertex:
		return checkColors(p.Colors, 0, vertices)
	}
	return fmt.Errorf("colorBinding %q: expected \"overall\", \"perVertex\", or \"perItem\"", p.ColorBinding)
}

// itemCount is the number of points, line segments, or triangles.
func itemCount(p wire.GraphicsPrimitive) int {
	corners := cornerCount(p)
	switch p.Kind {
	case "lines":
		return corners / 2
	case "lineStrip":
		return max(corners-1, 0)
	case "triangles":
		return corners / 3
	case "triangleStrip", "triangleFan":
		return max(corners-2, 0)
	}
	return corners
}
