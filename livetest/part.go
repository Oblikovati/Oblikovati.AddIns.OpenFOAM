// SPDX-License-Identifier: GPL-3.0-or-later

//go:build live && linux

package livetest

import (
	"encoding/json"
	"fmt"
	"slices"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// The parameters of the pipe in the document. A test changes the part with parameters.set, and
// the host then keeps the face keys:
//
//	_, err := d.Client().Parameters().Set(wire.ParameterSetArgs{Name: livetest.PipeLength, Expression: "120 mm"})
const (
	PipeBore   = "pipe_bore"
	PipeOuter  = "pipe_outer"
	PipeLength = "pipe_length"

	wideBore  = "wide_bore"
	wideDepth = "wide_depth"
)

// Pipe makes a new part with a pipe along X that starts at the origin. The two diameters and the
// length are in millimetres.
//
//	pipe := d.Pipe(10, 16, 100)
func (d *Desktop) Pipe(boreMM, outerMM, lengthMM float64) wire.BodyInfo {
	d.t.Helper()
	_, err := d.Client().Documents().Create(wire.CreateDocumentArgs{Type: "part", Name: "Pipe"})
	d.check("create a part", err)
	d.addLength(PipeBore, boreMM)
	d.addLength(PipeOuter, outerMM)
	d.addLength(PipeLength, lengthMM)
	sketch := d.circleSketch(PipeBore, PipeOuter)
	d.extrude(sketch, 1, PipeLength, "new")
	d.hideSketch(sketch)
	return d.onlyBody()
}

// widen cuts a larger bore into the pipe, from the origin to a depth.
//
//	d.widen(10, 60)
func (d *Desktop) widen(boreMM, depthMM float64) {
	d.t.Helper()
	d.addLength(wideBore, boreMM)
	d.addLength(wideDepth, depthMM)
	sketch := d.circleSketch(wideBore)
	d.extrude(sketch, 0, wideDepth, "cut")
	d.hideSketch(sketch)
}

// Tee makes a pipe along X with a perpendicular branch at its midpoint. All dimensions are in mm.
//
//	tee := d.Tee(10, 16, 100, 30)
func (d *Desktop) Tee(boreMM, outerMM, lengthMM, branchMM float64) wire.BodyInfo {
	d.t.Helper()
	d.Pipe(boreMM, outerMM, lengthMM)
	d.addLength("branch_length", branchMM)
	d.addLength("branch_cut", branchMM+outerMM)
	midCm := lengthMM / 20
	boss := d.branchSketch(midCm, PipeOuter)
	d.extrude(boss, 0, "branch_length", "join")
	d.hideSketch(boss)
	hole := d.branchSketch(midCm, PipeBore)
	d.extrude(hole, 0, "branch_cut", "cut")
	d.hideSketch(hole)
	return d.onlyBody()
}

func (d *Desktop) branchSketch(xCm float64, diameter string) int {
	d.t.Helper()
	made, err := d.Client().Sketch().Create(wire.CreateSketchArgs{Plane: "XZ"})
	d.check("create branch sketch", err)
	_, err = d.Client().Sketch().AddCircleByCenterRadius(made.SketchIndex, []float64{xCm, 0}, diameter+" / 2", false)
	d.check("draw branch circle "+diameter, err)
	return made.SketchIndex
}

// hideSketch is for the pictures: the dimensions would cover the part.
func (d *Desktop) hideSketch(sketch int) {
	d.t.Helper()
	_, err := d.Client().Sketch().SetVisible(sketch, false)
	d.check("hide the sketch", err)
}

func (d *Desktop) addLength(name string, mm float64) {
	d.t.Helper()
	_, err := d.Client().Parameters().Add(wire.ParameterSetArgs{Name: name, Expression: fmt.Sprintf("%v mm", mm)})
	d.check("add the parameter "+name, err)
}

// circleSketch makes circles around the origin. The host makes a dimension from the text of a
// radius, so the circles follow the parameters with their diameters.
func (d *Desktop) circleSketch(diameters ...string) int {
	d.t.Helper()
	made, err := d.Client().Sketch().Create(wire.CreateSketchArgs{Plane: "YZ"})
	d.check("create a sketch", err)
	origin := d.originPoint(made.SketchIndex)
	for _, diameter := range diameters {
		circle, err := d.Client().Sketch().AddCircleByCenterRadius(made.SketchIndex, []float64{0, 0}, diameter+" / 2", false)
		d.check("draw the circle "+diameter, err)
		_, err = d.Client().Sketch().Constrain(made.SketchIndex).Coincident(circle.PointIDs[0], origin)
		d.check("hold the center of "+diameter, err)
	}
	return made.SketchIndex
}

func (d *Desktop) originPoint(sketch int) uint64 {
	d.t.Helper()
	listed, err := d.Client().Sketch().Entities(sketch)
	d.check("list the new sketch", err)
	if len(listed.Entities) != 1 || listed.Entities[0].Kind != string(types.SketchEntityPoint) {
		d.t.Fatalf("got the entities %+v in a new sketch, expected the point of the origin", listed.Entities)
	}
	return listed.Entities[0].ID
}

// extrude takes the profile with this number of holes.
func (d *Desktop) extrude(sketch, holes int, distance, operation string) {
	d.t.Helper()
	listed, err := d.Client().Sketch().Profiles(sketch)
	d.check("list the profiles", err)
	profile := slices.IndexFunc(listed.Profiles, func(p wire.ProfileInfo) bool { return p.Holes == holes })
	if profile < 0 {
		d.t.Fatalf("got the profiles %+v, expected one with %d holes", listed.Profiles, holes)
	}
	arguments, err := json.Marshal(extrusion{Sketch: sketch, Profile: listed.Profiles[profile].Index, Distance: distance, Operation: operation})
	d.check("write the extrusion", err)
	_, err = d.Client().Features().Add(wire.AddFeatureArgs{Kind: "extrude", Args: arguments})
	d.check("extrude the profile", err)
}

type extrusion struct {
	Sketch    int    `json:"sketchIndex"`
	Profile   int    `json:"profileIndex"`
	Distance  string `json:"distance"`
	Operation string `json:"operation"`
}

func (d *Desktop) onlyBody() wire.BodyInfo {
	d.t.Helper()
	listed, err := d.Client().Body().List()
	d.check("list the bodies", err)
	if len(listed.Bodies) != 1 {
		d.t.Fatalf("got the bodies %+v, expected 1", listed.Bodies)
	}
	return listed.Bodies[0]
}
