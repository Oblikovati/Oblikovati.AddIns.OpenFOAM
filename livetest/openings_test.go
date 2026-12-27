// SPDX-License-Identifier: GPL-3.0-or-later

//go:build live && linux

package livetest

import (
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/hostlink"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

// viewPause is for the pictures and the panel of a new opening, which the contract cannot read.
const viewPause = 2 * time.Second

func (d *Desktop) look(eye, target types.Point) {
	d.t.Helper()
	_, err := d.Client().View().SetCamera(wire.SetCameraArgs{Eye: eye, Target: target, Up: types.Vector{Y: 1}, FOV: 0.7})
	d.check("move the camera", err)
}

// clickEnd clicks the ring of the end face at this x, in centimetres, from the outside. The
// host does not read the place in the model of a click, so the ring goes to the center of the
// window.
func (d *Desktop) clickEnd(x, outward float64) {
	d.t.Helper()
	d.look(types.Point{X: x + 9*outward, Y: 3, Z: 5}, types.Point{X: x, Y: 0.65})
	time.Sleep(viewPause)
	d.Click(720, 450)
	time.Sleep(viewPause)
}

// The button of the inspector starts the tool. Escape ends it, and the end of the workbench
// removes the marks.
func TestEscapeEndsTheTool(t *testing.T) {
	d := Open(t)
	d.pipeWithWater()
	before := d.book()
	for range 3 {
		d.Mouse(1200, 460, WheelDown)
	}
	d.Mouse(1187, 691, LeftButton) // the button "Add inlet"
	d.clickEnd(0, -1)
	d.Picture("taken")
	d.xdotool("key", "Escape")
	time.Sleep(viewPause)
	d.Picture("escape")
	if !reflect.DeepEqual(d.book(), before) {
		t.Errorf("got the studies %+v after Escape, want %+v", d.book(), before)
	}
	d.execute("Flow.Finish")
	d.WaitFor("the closed workbench", answerLimit, d.isClosed)
	time.Sleep(viewPause)
	d.Picture("finished")
}

func (d *Desktop) waitForConditions(count int) {
	d.t.Helper()
	d.WaitFor("the new opening in the study", answerLimit, func() bool { return len(d.book().Entries[0].Study.Conditions) == count })
}

func (d *Desktop) hasGraphics(clientID string) bool {
	d.t.Helper()
	listed, err := d.Client().Graphics().List()
	d.check("list client graphics", err)
	return slices.ContainsFunc(listed.Groups, func(g wire.ClientGraphicsInfo) bool {
		return g.ClientId == clientID && g.Visible && g.NodeCount > 0
	})
}

func (d *Desktop) leakingTeeStudy(body wire.BodyInfo) studybook.Entry {
	d.t.Helper()
	link := hostlink.New(d.line)
	solids, err := link.SolidBodies()
	d.check("list the solids", err)
	snap, err := link.ReadShape(study.Study{}, solids[0])
	d.check("read the tee", err)
	s := study.New("SLIVE", "Tee with open end")
	s.Fluid = study.Fluid{Name: "Water", DensityKgM3: 998.2, KinematicViscosityM2S: 1.0034e-6}
	d.addEnd(&s, snap, 0)
	d.addBranchEnd(&s, snap, 0.03)
	s.Conditions = []study.Condition{
		{ID: "in", Kind: study.ConditionFlowRateInlet, Patch: "L0001", Value: study.Quantity{Value: 0.00942478, Unit: "l/min"}},
		{ID: "out", Kind: study.ConditionPressureOutlet, Patch: "L0002", Value: study.Quantity{Unit: "Pa"}},
	}
	return studybook.Entry{Study: s, BodyKey: body.Key, Fluid: studybook.FluidChoice{Library: "Water", Celsius: 20}}
}

func (d *Desktop) addBranchEnd(s *study.Study, snap domain.Snapshot, distM float64) {
	d.t.Helper()
	end := slices.IndexFunc(snap.Faces, func(f domain.Face) bool {
		return len(f.Vertices) > 0 && !slices.ContainsFunc(f.Vertices, func(p domain.Point) bool {
			return math.Abs(math.Abs(p[1])-distM) > 1e-4
		})
	})
	if end < 0 {
		d.t.Fatalf("got no branch end face at |y| = %g m in %d faces", distM, len(snap.Faces))
	}
	witness, err := domain.Witness(snap.Faces[end], 1)
	d.check("find the hole of the branch end face", err)
	s.SetWitness(s.AddOpening(snap.Faces[end].Key, 1), witness)
}

func TestLeakShowsTheOpenEnd(t *testing.T) {
	d := Open(t)
	d.store(d.leakingTeeStudy(d.Tee(10, 16, 100, 30)))
	d.openInView()
	d.press(panels.CommandSolve)

	d.WaitFor("the leak failure and path graphic", solveLimit, func() bool {
		run := d.book().Entries[0].Run
		return run != nil && run.Outcome == pipeline.Failed && strings.HasPrefix(run.Reason, "leak") && d.hasGraphics(picture.LeakClient)
	})
	if !d.inspectorHas("leak.addInlet") || !d.inspectorHas("leak.addOutlet") {
		t.Errorf("inspector missing Add inlet / Add outlet buttons below leak callout")
	}
	path, err := pipeline.FindLeakPath(d.path("data", "oblikovati-flow", "cases"), "SLIVE")
	d.check("read leakPath.vtp", err)
	reachesOpenEnd := slices.ContainsFunc(path.Points, func(p [3]float64) bool { return p[0] >= 0.095 })
	t.Logf("leak path has %d points, reaches open end (x>=95mm): %v", len(path.Points), reachesOpenEnd)
	if !reachesOpenEnd {
		t.Errorf("leak path points do not pass through the open end at x=100mm: %v", path.Points)
	}

	d.look(types.Point{X: 11, Y: 7, Z: 22}, types.Point{X: 5.5, Y: -0.4, Z: 0})
	time.Sleep(viewPause)
	d.Picture("leak")

	// Repair the leak by clicking Add outlet below the callout and closing the open end at x = 10 cm.
	d.Mouse(1325, 325, LeftButton) // "Add outlet" button below the leak callout
	d.clickEnd(10, 1)
	d.Mouse(1105, 292, LeftButton) // OK on the outlet task panel
	d.waitForConditions(3)
	d.WaitFor("the leak path to clear", answerLimit, func() bool { return !d.hasGraphics(picture.LeakClient) })
	d.expectNoContainer()
}
