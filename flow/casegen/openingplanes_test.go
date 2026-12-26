// SPDX-License-Identifier: GPL-3.0-or-later

package casegen_test

import (
	"math"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/study"
)

const (
	pipeRadius = 0.005
	pipeCell   = 2 * pipeRadius / 12
)

// pipeRim is the circle of an opening of the usual pipe at x.
func pipeRim(x float64) []domain.Point {
	rim := make([]domain.Point, 64)
	for i := range rim {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / 64)
		rim[i] = domain.Point{x, pipeRadius * cos, pipeRadius * sin}
	}
	return rim
}

// tilted is a plane through the center of the inlet, turned to the axis 1 (y) or 2
// (z). The points of the inlet that are farthest from it have a distance in cells.
func tilted(cells float64, axis int) casegen.PlaneSample {
	sin := cells * pipeCell / pipeRadius
	plane := casegen.PlaneSample{Name: "mid", Normal: domain.Point{math.Sqrt(1 - sin*sin), 0, 0}}
	plane.Normal[axis] = sin
	return plane
}

func across(x float64) casegen.PlaneSample {
	return casegen.PlaneSample{Name: "mid", Origin: domain.Point{x, 0.3, -2}, Normal: domain.Point{-7, 0, 0}}
}

func TestPlaneNearAnOpeningIsRefused(t *testing.T) {
	for name, c := range map[string]struct {
		plane   casegen.PlaneSample
		opening string // "" for a permitted plane
	}{
		"in the inlet":                    {across(0), "L0001"},
		"in the outlet":                   {across(0.1), "L0002"},
		"just inside the limit":           {across(0.99 * pipeCell), "L0001"},
		"just inside the limit, outlet":   {across(0.1 - 0.99*pipeCell), "L0002"},
		"on the outer side":               {across(-0.5 * pipeCell), "L0001"},
		"just outside the limit":          {across(1.01 * pipeCell), ""},
		"just outside the limit, outlet":  {across(0.1 - 1.01*pipeCell), ""},
		"small angle":                     {tilted(0.99, 1), "L0001"},
		"small angle to z":                {tilted(0.99, 2), "L0001"},
		"crosses the opening at an angle": {tilted(1.01, 1), ""},
		"crosses it at an angle to z":     {tilted(1.01, 2), ""},
		"along the pipe":                  {tilted(6, 1), ""},
	} {
		t.Run(name, func(t *testing.T) {
			req := pipeRequest()
			req.Planes[0] = c.plane
			_, err := casegen.SamplingFile(req, pipeSolved())
			if c.opening == "" && err != nil {
				t.Fatalf("got %v, want no error", err)
			}
			if c.opening != "" && (err == nil || !strings.Contains(err.Error(), "opening "+c.opening) || !strings.Contains(err.Error(), `"mid"`)) {
				t.Fatalf("got %v, want an error with the plane and the opening %s", err, c.opening)
			}
		})
	}
}

// The limits are lengths of the mesh, so a small part has the same answers.
func TestLimitNearAnOpeningFollowsTheCell(t *testing.T) {
	mesh := pipeSolved()
	mesh.SurfaceCellM /= 10
	req := pipeRequest()
	req.Planes[0] = across(0.99 * pipeCell)
	if _, err := casegen.SamplingFile(req, mesh); err != nil {
		t.Errorf("got %v for a plane at 9.9 cells, want no error", err)
	}
}

func TestPlanesNeedTheCellAndTheCornersOfTheOpenings(t *testing.T) {
	for want, change := range map[string]func(*casegen.SampledMesh){
		"surface cell of 0 m":   func(m *casegen.SampledMesh) { m.SurfaceCellM = 0 },
		"surface cell of NaN m": func(m *casegen.SampledMesh) { m.SurfaceCellM = math.NaN() },
		"L0002 has 0 corners": func(m *casegen.SampledMesh) {
			m.Openings["L0002"] = casegen.SampledOpening{Faces: 206}
		},
	} {
		mesh := pipeSolved()
		change(&mesh)
		if _, err := casegen.SamplingFile(pipeRequest(), mesh); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want an error with %q", err, want)
		}
	}
	if _, err := casegen.SamplingFile(pipeRequest(), casegen.SampledMesh{Cells: 1, SurfaceCellM: 1, Openings: map[study.PatchID]casegen.SampledOpening{}}); err == nil {
		t.Error("got no error for lines in a mesh without openings")
	}
}

func TestCaseHasTheSurfaceCell(t *testing.T) {
	made, _ := generated(t, flowtest.PipeInput())
	if math.Abs(made.SurfaceCellM-pipeCell) > 0.01*pipeCell { // the rim is a polygon
		t.Errorf("got the cell %g m, want %g m", made.SurfaceCellM, pipeCell)
	}
}
