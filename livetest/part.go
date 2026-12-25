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
	sketch := d.ringSketch()
	d.extrudeRing(sketch)
	_, err = d.Client().Sketch().SetVisible(sketch, false) // its dimensions would cover the pipe
	d.check("hide the sketch", err)
	return d.onlyBody()
}

func (d *Desktop) addLength(name string, mm float64) {
	d.t.Helper()
	_, err := d.Client().Parameters().Add(wire.ParameterSetArgs{Name: name, Expression: fmt.Sprintf("%v mm", mm)})
	d.check("add the parameter "+name, err)
}

// ringSketch makes two circles around the origin. The host makes a dimension from the text of a
// radius, so the circles follow the parameters.
func (d *Desktop) ringSketch() int {
	d.t.Helper()
	made, err := d.Client().Sketch().Create(wire.CreateSketchArgs{Plane: "YZ"})
	d.check("create a sketch", err)
	origin := d.originPoint(made.SketchIndex)
	for _, diameter := range []string{PipeBore, PipeOuter} {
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

func (d *Desktop) extrudeRing(sketch int) {
	d.t.Helper()
	listed, err := d.Client().Sketch().Profiles(sketch)
	d.check("list the profiles", err)
	ring := slices.IndexFunc(listed.Profiles, func(p wire.ProfileInfo) bool { return p.Holes == 1 })
	if ring < 0 {
		d.t.Fatalf("got the profiles %+v, expected one with a hole", listed.Profiles)
	}
	arguments, err := json.Marshal(extrusion{Sketch: sketch, Profile: listed.Profiles[ring].Index, Distance: PipeLength, Operation: "new"})
	d.check("write the extrusion", err)
	_, err = d.Client().Features().Add(wire.AddFeatureArgs{Kind: "extrude", Args: arguments})
	d.check("extrude the ring", err)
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
