// SPDX-License-Identifier: GPL-3.0-or-later

package casegen_test

import (
	"math"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/study"
)

// between is a study from the hole of one face to the hole of another one.
func between(snap domain.Snapshot, inlet, outlet string) study.Study {
	s := flowtest.PipeStudy(snap)
	s.Openings[0].FaceKey, s.Openings[1].FaceKey = inlet, outlet
	return s
}

// A run between two openings is correct for the space between them, also when the part goes on in
// front of one of them. The case thus tells it and is not refused.
func TestCaseTellsThatThePartGoesOn(t *testing.T) {
	stepped, angle, pipe := flowtest.SteppedSnapshot(32), flowtest.AngleSnapshot(), flowtest.PipeSnapshot(0.010, 0.014, 0.100, 32)
	tiltedPipe, tiltedStep := flowtest.Tilted(pipe, domain.Point{0, 0, 1}, 30), flowtest.Tilted(stepped, domain.Point{1, 2, 3}, 30)
	for name, c := range map[string]struct {
		s    study.Study
		snap domain.Snapshot
		want string // the patch
	}{
		"only the port":  {between(stepped, "end-0", "step"), stepped, "L0002"},
		"port backwards": {between(stepped, "step", "end-0"), stepped, "L0001"},
		"complete":       {between(stepped, "end-0", "end-1"), stepped, ""},
		"inner side":     {between(angle, "outside", "inside"), angle, "L0002"},
		"pipe":           {flowtest.PipeStudy(pipe), pipe, ""},
		"tilted pipe":    {flowtest.PipeStudy(tiltedPipe), tiltedPipe, ""},
		"tilted port":    {between(tiltedStep, "end-0", "step"), tiltedStep, "L0002"},
		"tilted chamber": {between(tiltedStep, "end-0", "end-1"), tiltedStep, ""},
	} {
		in, err := casegen.NewInput(c.s, c.snap, 4)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		made, err := casegen.Generate(in)
		if err != nil || (len(made.Notices) == 1) != (c.want != "") {
			t.Errorf("%s: got the notices %+v and the error %v, want one for %q", name, made.Notices, err, c.want)
			continue
		}
		for _, f := range made.Notices {
			if f.Code != domain.CodeFrontInPart || f.Target != c.want {
				t.Errorf("%s: got %+v, want %s for %s", name, f, domain.CodeFrontInPart, c.want)
			}
		}
	}
}

func TestSurfaceCell(t *testing.T) {
	mesh := study.MeshRequest{CellsAcrossOpening: 12}
	if got := casegen.SurfaceCellM(mesh, 0.012); math.Abs(got-0.001) > 1e-15 {
		t.Errorf("got a cell of %g m for 12 cells across 12 mm, want 1 mm", got)
	}
}
