// SPDX-License-Identifier: GPL-3.0-or-later

// Package picture makes the graphics that Flow shows in the view of the desktop. Its functions
// are pure. They take metres, as the engine does, and give centimetres, as the host needs.
package picture

import (
	"math"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
)

// MarksClient is the group with the lids and the arrows of a study.
const MarksClient = "flow.marks"

const (
	centimetresPerMetre = 100
	// arrowDiameters is the length of an arrow in hydraulic diameters of its opening.
	arrowDiameters = 1.5
	arrowSides     = 24
	labelPoints    = 14 // the size of a label in pixels
	lidOpacity     = 0.55
)

// The shape of an arrow as parts of its length. The head is as wide as 0.45 of the opening, so
// the opening stays visible behind it.
const (
	shaftRadius = 0.06
	headRadius  = 0.15
	headLength  = 0.35
	labelGap    = 0.10
)

// Arrow shows where the fluid goes through an opening, and how much.
type Arrow struct {
	At        domain.Point // the center of the opening
	Direction domain.Point // of the fluid, with the length 1
	LengthM   float64
	Inlet     bool
	Label     string // "" shows no text
}

// ArrowAt gives the arrow of an opening. The lid looks out of the fluid, and an inlet goes
// against it.
//
//	arrow := picture.ArrowAt(lid, true, "0.5 l/min")
func ArrowAt(lid domain.Face, inlet bool, label string) Arrow {
	center, direction := domain.LidAxis(lid)
	if inlet {
		direction = along(domain.Point{}, direction, -1)
	}
	return Arrow{At: center, Direction: direction, LengthM: arrowDiameters * domain.HydraulicDiameter(lid), Inlet: inlet, Label: label}
}

// Marks gives the arrows and the lids of the openings. They are in the lane over the part,
// because a lid is in the plane of its face, and the part can hide an arrow.
//
//	_, err := link.Client().Graphics().Set(picture.Marks(arrows, lids))
func Marks(arrows []Arrow, lids []domain.Face) wire.SetClientGraphicsArgs {
	marks := wire.SetClientGraphicsArgs{ClientId: MarksClient, Lane: string(types.GraphicsLaneOverlay)}
	for _, lid := range lids {
		marks.Nodes = append(marks.Nodes, wire.GraphicsNode{Primitives: []wire.GraphicsPrimitive{lidShape(lid)}})
	}
	for _, a := range arrows {
		marks.Nodes = append(marks.Nodes, wire.GraphicsNode{Primitives: a.shapes()})
	}
	return marks
}

func lidShape(lid domain.Face) wire.GraphicsPrimitive {
	// The blue is different from the part, from both arrows, and is that of the outline of a face.
	shape := wire.GraphicsPrimitive{Kind: "triangles", ColorRole: types.OverlayRoleToolpathLead, Opacity: lidOpacity}
	for _, v := range lid.Vertices {
		shape.Coordinates = append(shape.Coordinates, centimetres(v)...)
	}
	for _, t := range lid.Triangles {
		shape.Indices = append(shape.Indices, t[:]...)
	}
	return shape
}

func centimetres(p domain.Point) []float64 {
	return []float64{p[0] * centimetresPerMetre, p[1] * centimetresPerMetre, p[2] * centimetresPerMetre}
}

func (a Arrow) role() types.OverlayColorRole {
	if a.Inlet {
		return types.OverlayRoleSupport // teal
	}
	return types.OverlayRoleDomain // amber
}

// tail puts the complete arrow outside the part: an inlet ends at its opening, and an outlet
// starts there.
func (a Arrow) tail() domain.Point {
	if a.Inlet {
		return along(a.At, a.Direction, -a.LengthM)
	}
	return a.At
}

func (a Arrow) shapes() []wire.GraphicsPrimitive {
	shapes := []wire.GraphicsPrimitive{a.body()}
	if a.Label == "" {
		return shapes
	}
	return append(shapes, wire.GraphicsPrimitive{
		Kind: "text", Text: a.Label, Anchor: centimetres(a.labelPlace()), FontSize: labelPoints, ColorRole: a.role(), LabelCapsule: true,
	})
}

// labelPlace is above the middle of the arrow, along y as in the home view. The host starts a text at its anchor and goes to
// the right of the window, so a text beside an end of the arrow can cover the arrow. The height
// is that of the arrow in its direction, so the text is also free above a vertical one.
func (a Arrow) labelPlace() domain.Point {
	up, middle := a.Direction[1], along(a.tail(), a.Direction, a.LengthM/2)
	height := math.Abs(up)/2 + headRadius*math.Sqrt(max(1-up*up, 0)) + labelGap
	return along(middle, domain.Point{0, 1, 0}, height*a.LengthM)
}

// ringOfArrow is a circle around the axis of the arrow. Its place and radius are parts of the
// length.
type ringOfArrow struct{ place, radius float64 }

// body turns the outline of the arrow around its axis. The first and the last ring are points,
// so the surface is closed.
func (a Arrow) body() wire.GraphicsPrimitive {
	neck := 1 - headLength
	rings := []ringOfArrow{{0, 0}, {0, shaftRadius}, {neck, shaftRadius}, {neck, headRadius}, {1, 0}}
	shape := wire.GraphicsPrimitive{Kind: "triangles", ColorRole: a.role()}
	for _, ring := range rings {
		shape.Coordinates = append(shape.Coordinates, a.circle(ring)...)
	}
	for first := 0; first < arrowSides*(len(rings)-1); first += arrowSides {
		for i := range arrowSides {
			here, next := first+i, first+(i+1)%arrowSides
			shape.Indices = append(shape.Indices, here, next, next+arrowSides, here, next+arrowSides, here+arrowSides)
		}
	}
	return shape
}

func (a Arrow) circle(ring ringOfArrow) []float64 {
	u, v := across(a.Direction)
	center := along(a.tail(), a.Direction, ring.place*a.LengthM)
	var coordinates []float64
	for i := range arrowSides {
		sine, cosine := math.Sincos(2 * math.Pi * float64(i) / arrowSides)
		radius := ring.radius * a.LengthM
		coordinates = append(coordinates, centimetres(along(along(center, u, radius*cosine), v, radius*sine))...)
	}
	return coordinates
}

// across gives two directions that make a right-handed frame with an axis: u x v = axis. The
// start is the coordinate axis that is farthest from it.
func across(axis domain.Point) (u, v domain.Point) {
	least := 0
	for i := range axis {
		if math.Abs(axis[i]) < math.Abs(axis[least]) {
			least = i
		}
	}
	var start domain.Point
	start[least] = 1
	u = cross(start, axis)
	size := math.Sqrt(u[0]*u[0] + u[1]*u[1] + u[2]*u[2])
	u = along(domain.Point{}, u, 1/size)
	return u, cross(axis, u)
}

func along(from, direction domain.Point, length float64) domain.Point {
	return domain.Point{from[0] + direction[0]*length, from[1] + direction[1]*length, from[2] + direction[2]*length}
}

func cross(a, b domain.Point) domain.Point {
	return domain.Point{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
