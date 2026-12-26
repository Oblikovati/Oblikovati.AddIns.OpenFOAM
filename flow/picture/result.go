// SPDX-License-Identifier: GPL-3.0-or-later

package picture

import (
	"fmt"
	"math"
	"slices"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/studybook"
	"oblikovati.org/flow/flow/vtp"
)

// ResultClient is the group with the colors of a result.
const ResultClient = "flow.result"

// Budget is the largest number of triangles and line segments for all results together (ADR-0016).
const Budget = 50_000

// Layer is one view with its geometry and one scalar value for each point.
type Layer struct {
	ID     string
	Shape  vtp.PolyData
	Values []float64 // one value for each point
}

// Shown describes the result displayed across all layers. Reference is in Unit and is the
// middle of a diverging colormap when values lie on both sides of it.
type Shown struct {
	Title, Unit string // of the quantity
	Outcome     pipeline.Outcome
	Freshness   studybook.Freshness // of the run
	Study       string              // its name
	Reference   float64
	BadMesh     bool
}

// Result gives the colors of all visible layers and their shared legend. The two belong
// together: the host takes the color range from the legend. The numbers of the legend come
// from the unreduced values across all layers.
//
//	graphics, legend, err := picture.Result(layers, shown, picture.Budget)
func Result(layers []Layer, s Shown, budget int) (wire.SetClientGraphicsArgs, wire.ViewportLegendSpec, error) {
	if err := checkLayers(layers); err != nil {
		return wire.SetClientGraphicsArgs{}, wire.ViewportLegendSpec{}, err
	}
	counts, total := countItems(layers)
	legend := Legend(allValues(layers), s, total > budget)
	shares := shareBudget(counts, budget)
	graphics := wire.SetClientGraphicsArgs{ClientId: ResultClient, Lane: string(types.GraphicsLaneOverlay)}
	for i, layer := range layers {
		graphics.Nodes = append(graphics.Nodes, layerNode(layer, shares[i], legend.MapperName))
	}
	return graphics, legend, nil
}

func checkLayers(layers []Layer) error {
	if len(layers) == 0 {
		return fmt.Errorf("got 0 layers, expected one or more")
	}
	for _, layer := range layers {
		if err := checkLayer(layer); err != nil {
			return err
		}
	}
	return nil
}

// checkLayer refuses empty geometry and non-finite values before the host gets them.
func checkLayer(l Layer) error {
	if len(l.Shape.Triangles) == 0 && len(l.Shape.Lines) == 0 {
		return fmt.Errorf("layer %q has %d points, 0 triangles, and 0 lines, expected one or more", l.ID, len(l.Shape.Points))
	}
	if len(l.Values) != len(l.Shape.Points) {
		return fmt.Errorf("layer %q has %d values for %d points, expected one for each point", l.ID, len(l.Values), len(l.Shape.Points))
	}
	for i, v := range l.Values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("layer %q: the value at point %d is %v, expected a finite number", l.ID, i, v)
		}
	}
	return nil
}

func countItems(layers []Layer) (counts []int, total int) {
	counts = make([]int, len(layers))
	for i, l := range layers {
		counts[i] = len(l.Shape.Triangles) + lineSegments(l.Shape.Lines)
		total += counts[i]
	}
	return counts, total
}

func lineSegments(lines [][]int) int {
	segments := 0
	for _, line := range lines {
		segments += max(len(line)-1, 0)
	}
	return segments
}

func allValues(layers []Layer) []float64 {
	total := 0
	for _, l := range layers {
		total += len(l.Values)
	}
	all := make([]float64, 0, total)
	for _, l := range layers {
		all = append(all, l.Values...)
	}
	return all
}

func shareBudget(counts []int, budget int) []int {
	total := 0
	for _, c := range counts {
		total += c
	}
	if total <= budget {
		return slices.Clone(counts)
	}
	if len(counts) == 1 {
		return []int{max(budget, 0)}
	}
	return divideBudget(counts, total, max(budget, 0))
}

// divideBudget splits budget proportionally while keeping a minimum share for small layers.
func divideBudget(counts []int, total, budget int) []int {
	floor := max(1, budget/(10*len(counts)))
	shares, pinned := make([]int, len(counts)), make([]bool, len(counts))
	remaining, pool := budget, total
	for i, c := range counts {
		need := min(c, floor)
		if int(int64(budget)*int64(c)/int64(total)) < need && remaining >= need {
			shares[i], pinned[i] = need, true
			remaining -= need
			pool -= c
		}
	}
	for i, c := range counts {
		if !pinned[i] && pool > 0 {
			shares[i] = max(min(c, 1), int(int64(remaining)*int64(c)/int64(pool)))
		}
	}
	return shares
}

func layerNode(l Layer, budget int, mapper string) wire.GraphicsNode {
	var prims []wire.GraphicsPrimitive
	if len(l.Shape.Triangles) > 0 {
		shape, values := Reduce(l.Shape, l.Values, budget)
		prims = append(prims, coloredTriangles(shape, values, mapper))
		budget = max(budget-len(shape.Triangles), 0)
	}
	if len(l.Shape.Lines) > 0 {
		prims = append(prims, coloredLines(l.Shape, l.Values, mapper, budget))
	}
	return wire.GraphicsNode{Id: l.ID, Selectable: true, Primitives: prims}
}

func coloredTriangles(p vtp.PolyData, values []float64, colors string) wire.GraphicsPrimitive {
	surface := wire.GraphicsPrimitive{Kind: "triangles", Scalars: shortened(values), MapperName: colors}
	for _, point := range p.Points {
		surface.Coordinates = append(surface.Coordinates, shortened(centimetres(point))...)
	}
	for _, corners := range p.Triangles {
		surface.Indices = append(surface.Indices, corners[:]...)
	}
	return surface
}

func coloredLines(p vtp.PolyData, values []float64, colors string, budget int) wire.GraphicsPrimitive {
	kept := trimLines(p.Lines, budget)
	prim := wire.GraphicsPrimitive{Kind: "lines", Scalars: shortened(values), MapperName: colors}
	for _, point := range p.Points {
		prim.Coordinates = append(prim.Coordinates, shortened(centimetres(point))...)
	}
	for _, line := range kept {
		for i := 1; i < len(line); i++ {
			prim.Indices = append(prim.Indices, line[i-1], line[i])
		}
	}
	return prim
}

// trimLines drops whole lines evenly when line segments exceed budget so kept lines keep both ends.
func trimLines(lines [][]int, budget int) [][]int {
	if lineSegments(lines) <= budget {
		return lines
	}
	var kept [][]int
	used := 0
	for _, line := range lines {
		segs := max(len(line)-1, 0)
		if segs > 0 && used+segs <= budget {
			kept = append(kept, line)
			used += segs
		}
	}
	return kept
}

// graphicsDigits is the precision of the numbers on the graphics card. The window stops while it
// reads the graphics, and all digits of a large surface make this time a third longer.
const graphicsDigits = 7

func shortened(numbers []float64) []float64 {
	short := make([]float64, len(numbers))
	for i, number := range numbers {
		short[i] = withDigits(number, graphicsDigits)
	}
	return short
}
