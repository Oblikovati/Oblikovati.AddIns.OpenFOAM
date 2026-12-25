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
	"oblikovati.org/flow/flow/study"
)

// lidOf gives the lid at an end of a pipe along x, from 0 to 0.1 m.
func lidOf(t *testing.T, diameterM float64, end string) domain.Face {
	t.Helper()
	found, err := domain.OpeningsAt(flowtest.PipeSnapshot(diameterM, 2*diameterM, 0.100, 64), end, study.DomainInternal)
	if err != nil || len(found) != 1 {
		t.Fatalf("got the openings %+v and the error %v, want 1", found, err)
	}
	return found[0].Lid
}

func primitives(args wire.SetClientGraphicsArgs, kind string) []wire.GraphicsPrimitive {
	var found []wire.GraphicsPrimitive
	for _, n := range args.Nodes {
		for _, p := range n.Primitives {
			if p.Kind == kind {
				found = append(found, p)
			}
		}
	}
	return found
}

// span gives the lowest and the highest coordinate of an axis.
func span(coordinates []float64, axis int) (low, high float64) {
	low, high = math.Inf(1), math.Inf(-1)
	for i := axis; i < len(coordinates); i += 3 {
		low, high = min(low, coordinates[i]), max(high, coordinates[i])
	}
	return low, high
}

// widest gives the largest distance from the x axis at a place along it.
func widest(coordinates []float64, x float64) float64 {
	widest := 0.0
	for i := 0; i < len(coordinates); i += 3 {
		if math.Abs(coordinates[i]-x) < 1e-9 {
			widest = max(widest, math.Hypot(coordinates[i+1], coordinates[i+2]))
		}
	}
	return widest
}

// Fluid flows from -x to +x. The arrow of the inlet ends at its opening with the tip, and the
// arrow of the outlet starts at its opening. Both are thus outside the part.
func TestArrowPointsIntoTheFluid(t *testing.T) {
	for _, c := range []struct {
		end       string
		inlet     bool
		low, high float64
		role      types.OverlayColorRole
	}{
		{"end-0", true, -1.5, 0, types.OverlayRoleSupport}, {"end-1", false, 10, 11.5, types.OverlayRoleDomain},
	} {
		arrow := picture.ArrowAt(lidOf(t, 0.010, c.end), c.inlet, "0.5 l/min")
		if math.Abs(arrow.Direction[0]-1) > 1e-9 {
			t.Errorf("%s: got the direction %v, want +x", c.end, arrow.Direction)
		}
		shapes := primitives(picture.Marks([]picture.Arrow{arrow}, nil), "triangles")
		if len(shapes) != 1 {
			t.Fatalf("%s: got %d shapes, want one arrow", c.end, len(shapes))
		}
		low, high := span(shapes[0].Coordinates, 0)
		if math.Abs(low-c.low) > 0.01 || math.Abs(high-c.high) > 0.01 || shapes[0].ColorRole != c.role {
			t.Errorf("%s: got the arrow from %g to %g cm in %q, want %g to %g in %q", c.end, low, high, shapes[0].ColorRole, c.low, c.high, c.role)
		}
		if tail, tip := widest(shapes[0].Coordinates, low), widest(shapes[0].Coordinates, high); !(tail > 0) || tip > 1e-9 {
			t.Errorf("%s: got the radius %g at the tail and %g at the tip, want a point only at the tip", c.end, tail, tip)
		}
	}
}

func TestArrowLengthsInCentimetres(t *testing.T) {
	for _, diameterM := range []float64{0.001, 0.010, 1} {
		arrow := picture.ArrowAt(lidOf(t, diameterM, "end-0"), true, "1 l/min")
		shape := primitives(picture.Marks([]picture.Arrow{arrow}, nil), "triangles")[0]
		size := 100 * diameterM
		low, high := span(shape.Coordinates, 0)
		if got := high - low; math.Abs(got-1.5*size) > 0.01*size {
			t.Errorf("bore of %g m: got the length %g cm, want %g", diameterM, got, 1.5*size)
		}
		if low, high := span(shape.Coordinates, 1); high-low < 0.1*size || high-low > 0.8*size {
			t.Errorf("bore of %g m: got the width %g cm, want one that shows and is narrower than the bore", diameterM, high-low)
		}
	}
}

// An arrow is a closed surface whose normals look out. The view then lights it as a solid.
func TestArrowIsAClosedSurface(t *testing.T) {
	arrow := picture.Arrow{At: domain.Point{0.01, 0.02, 0.03}, Direction: domain.Point{0.6, 0, 0.8}, LengthM: 0.015}
	shape := primitives(picture.Marks([]picture.Arrow{arrow}, nil), "triangles")[0]
	face := domain.Face{Key: "arrow"}
	for i := 0; i < len(shape.Coordinates); i += 3 {
		face.Vertices = append(face.Vertices, domain.Point(shape.Coordinates[i:i+3]))
	}
	for i := 0; i < len(shape.Indices); i += 3 {
		face.Triangles = append(face.Triangles, [3]int(shape.Indices[i:i+3]))
	}
	if loops, err := domain.BoundaryLoops(face); err != nil || len(loops) != 0 {
		t.Fatalf("got %d loops and the error %v, want a closed surface", len(loops), err)
	}
	inside := domain.Point{1, 2, 3}
	for axis := range inside {
		inside[axis] += arrow.Direction[axis] * 0.3
	}
	if got := domain.WindingNumber(inside, []domain.Face{face}); math.Abs(got-1) > 1e-6 {
		t.Errorf("got the winding number %g in the arrow, want 1", got)
	}
}

func TestMarksHaveLidsAndLabels(t *testing.T) {
	lid := lidOf(t, 0.010, "end-1")
	args := picture.Marks([]picture.Arrow{picture.ArrowAt(lid, false, "0 Pa"), {Direction: domain.Point{1, 0, 0}, LengthM: 0.01}}, []domain.Face{lid})
	if args.ClientId != "flow.marks" || args.Lane != "overlay" {
		t.Errorf("got the group %q in the lane %q, want flow.marks in overlay", args.ClientId, args.Lane)
	}
	shapes := primitives(args, "triangles")
	drawn := slices.IndexFunc(shapes, func(p wire.GraphicsPrimitive) bool { return len(p.Indices) == 3*len(lid.Triangles) })
	if len(shapes) != 3 || drawn < 0 {
		t.Fatalf("got %d shapes, want 2 arrows and a lid", len(shapes))
	}
	if low, high := span(shapes[drawn].Coordinates, 1); math.Abs(high-low-1) > 0.01 {
		t.Errorf("got a lid of %g cm, want 1", high-low)
	}
	labels := primitives(args, "text")
	if len(labels) != 1 || labels[0].Text != "0 Pa" {
		t.Errorf("got the labels %+v, want one with 0 Pa", labels)
	}
	desk := hosttest.NewDesk()
	desk.AddPart("Pipe", flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
	if _, err := client.New(desk).Graphics().Set(args); err != nil {
		t.Errorf("the host refuses the marks: %v", err)
	}
	if empty := picture.Marks(nil, nil); len(empty.Nodes) != 0 {
		t.Errorf("got %d nodes without an opening, want none", len(empty.Nodes))
	}
}

// The host writes a text to the right of its anchor. Above the arrow, it covers no arrow with
// any direction.
func TestLabelIsAboveTheArrow(t *testing.T) {
	for _, inlet := range []bool{true, false} {
		for _, direction := range []domain.Point{{1, 0, 0}, {0, 0, -1}, {0, 1, 0}, {0, -1, 0}, {0.6, 0.8, 0}} {
			args := picture.Marks([]picture.Arrow{{Direction: direction, LengthM: 0.01, Inlet: inlet, Label: "0 Pa"}}, nil)
			_, top := span(primitives(args, "triangles")[0].Coordinates, 1)
			if gap := primitives(args, "text")[0].Anchor[1] - top; gap < 0.05 || gap > 0.2 {
				t.Errorf("inlet %v, direction %v: got the label %g cm above an arrow of 1 cm, want a small gap", inlet, direction, gap)
			}
		}
	}
}
