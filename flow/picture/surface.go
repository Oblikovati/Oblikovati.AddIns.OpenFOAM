// SPDX-License-Identifier: GPL-3.0-or-later

package picture

import (
	"fmt"
	"math"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/studybook"
	"oblikovati.org/flow/flow/vtp"
)

// ResultClient is the group with the colors of a result.
const ResultClient = "flow.result"

// Budget is the largest number of triangles for all results together (ADR-0016).
const Budget = 50_000

// Shown is a result that has a color at each point of a shape. Values and Reference are in
// Unit. Reference is the value in the middle of the colors when there are values on both of
// its sides.
type Shown struct {
	Title, Unit string // of the quantity
	Outcome     pipeline.Outcome
	Freshness   studybook.Freshness // of the run
	Study       string              // its name
	Values      []float64           // one for each point of the shape
	Reference   float64
}

// ResultSurface gives the colors of a result and their legend. The two belong together: the host
// takes the range of the colors from the legend. The numbers of the legend are those of the
// complete result, also when the surface is reduced.
//
//	graphics, legend, err := picture.ResultSurface(walls, shown, picture.Budget)
func ResultSurface(p vtp.PolyData, s Shown, budget int) (wire.SetClientGraphicsArgs, wire.ViewportLegendSpec, error) {
	if err := checkValues(p, s.Values); err != nil {
		return wire.SetClientGraphicsArgs{}, wire.ViewportLegendSpec{}, err
	}
	legend := Legend(s, len(p.Triangles) > budget)
	shape, values := Reduce(p, s.Values, budget)
	graphics := wire.SetClientGraphicsArgs{ClientId: ResultClient, Lane: string(types.GraphicsLaneOverlay)}
	graphics.Nodes = []wire.GraphicsNode{{Primitives: []wire.GraphicsPrimitive{colored(shape, values, legend.MapperName)}}}
	return graphics, legend, nil
}

// checkValues finds a value that is no number before the host gets it: JSON cannot have it.
func checkValues(p vtp.PolyData, values []float64) error {
	if len(p.Triangles) == 0 {
		return fmt.Errorf("the surface has %d points and 0 triangles, expected one or more triangles", len(p.Points))
	}
	if len(values) != len(p.Points) {
		return fmt.Errorf("the surface has %d values for %d points, expected one for each point", len(values), len(p.Points))
	}
	for i, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("the value at point %d is %v, expected a finite number", i, v)
		}
	}
	return nil
}

func colored(p vtp.PolyData, values []float64, colors string) wire.GraphicsPrimitive {
	surface := wire.GraphicsPrimitive{Kind: "triangles", Scalars: shortened(values), MapperName: colors}
	for _, point := range p.Points {
		surface.Coordinates = append(surface.Coordinates, shortened(centimetres(point))...)
	}
	for _, corners := range p.Triangles {
		surface.Indices = append(surface.Indices, corners[:]...)
	}
	return surface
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
