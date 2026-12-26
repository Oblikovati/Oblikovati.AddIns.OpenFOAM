// SPDX-License-Identifier: GPL-3.0-or-later

package casegen_test

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/study"
)

func branchRim(x, y float64) []domain.Point {
	rim := make([]domain.Point, 64)
	for i := range rim {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / 64)
		rim[i] = domain.Point{x, y + pipeRadius*cos, pipeRadius * sin}
	}
	return rim
}

func teeSolved() casegen.SampledMesh {
	mesh := pipeSolved()
	mesh.Openings["L0003"] = casegen.SampledOpening{Faces: 206, Corners: branchRim(0.07, 0.03)}
	return mesh
}

func TestLimitedPlaneHasBounds(t *testing.T) {
	req := casegen.SampleRequest{
		Planes: []casegen.PlaneSample{{
			Name:   "mid",
			Origin: domain.Point{0.04, 0, 0},
			Normal: domain.Point{1, 0, 0},
			SizeM:  0.04,
		}},
		Fields: []string{casegen.FieldPressure, casegen.FieldVelocity},
	}
	first, text := samplingText(t, req, pipeSolved())
	wantText(t, block(t, text, "plane_mid"),
		"type cuttingPlane;",
		"planeType pointAndNormal;",
		"point (0.04 0 0);",
		"normal (1 0 0);",
		"interpolate true;",
		"regularise false;",
		"bounds (0.02 -0.02 -0.02) (0.06 0.02 0.02);",
	)
	req.Planes[0].SizeM = 0.03
	if other, _ := samplingText(t, req, pipeSolved()); other.Path == first.Path {
		t.Errorf("got the same path %s for different plane limits", other.Path)
	}
}

func TestPlaneWithoutALimitIsAsBefore(t *testing.T) {
	file, err := casegen.SamplingFile(pipeRequest(), pipeSolved())
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join("testdata", "sampling", "flowSample"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(file.Content, want) {
		t.Fatalf("content changed when SizeM is 0:\ngot:\n%s\nwant:\n%s", file.Content, want)
	}
	if strings.Contains(string(file.Content), "bounds") {
		t.Errorf("got bounds in an unlimited plane:\n%s", file.Content)
	}
}

func TestLimitedPlaneIgnoresAFarOpening(t *testing.T) {
	mesh := teeSolved()
	// L0003 is in x = 0.07 with y in [0.025, 0.035].
	req := casegen.SampleRequest{
		Planes: []casegen.PlaneSample{{
			Name:   "main",
			Origin: domain.Point{0.07, 0, 0},
			Normal: domain.Point{1, 0, 0},
		}},
		Fields: []string{casegen.FieldPressure},
	}
	if _, err := casegen.SamplingFile(req, mesh); err == nil || !strings.Contains(err.Error(), "opening L0003") {
		t.Fatalf("got %v without a limit, want a refusal naming opening L0003", err)
	}
	req.Planes[0].SizeM = 0.02
	if _, err := casegen.SamplingFile(req, mesh); err != nil {
		t.Fatalf("got %v with a 20 mm limit far from L0003, want no error", err)
	}
	// Just outside the one-cell expansion margin: half + pipeCell < 0.025.
	req.Planes[0].SizeM = 2 * (0.025 - 1.01*pipeCell)
	if _, err := casegen.SamplingFile(req, mesh); err != nil {
		t.Fatalf("got %v just outside the one-cell margin, want no error", err)
	}
}

func TestLimitedPlaneStillRefusesItsOwnOpening(t *testing.T) {
	mesh := teeSolved()
	for name, plane := range map[string]struct {
		plane   casegen.PlaneSample
		opening study.PatchID
	}{
		"on inlet": {
			plane:   casegen.PlaneSample{Name: "in", Origin: domain.Point{0, 0, 0}, Normal: domain.Point{1, 0, 0}, SizeM: 0.02},
			opening: "L0001",
		},
		"on branch": {
			plane:   casegen.PlaneSample{Name: "br", Origin: domain.Point{0.07, 0.03, 0}, Normal: domain.Point{1, 0, 0}, SizeM: 0.004},
			opening: "L0003",
		},
		"cube reaches branch within one cell": {
			plane: casegen.PlaneSample{
				Name:   "reach",
				Origin: domain.Point{0.07, 0, 0},
				Normal: domain.Point{1, 0, 0},
				SizeM:  2 * (0.025 - 0.99*pipeCell),
			},
			opening: "L0003",
		},
	} {
		t.Run(name, func(t *testing.T) {
			req := casegen.SampleRequest{Planes: []casegen.PlaneSample{plane.plane}, Fields: []string{casegen.FieldPressure}}
			_, err := casegen.SamplingFile(req, mesh)
			if err == nil || !strings.Contains(err.Error(), "opening "+string(plane.opening)) {
				t.Fatalf("got %v, want a refusal naming opening %s", err, plane.opening)
			}
		})
	}
}

func TestSmallLimitIsRefused(t *testing.T) {
	for name, c := range map[string]struct {
		size float64
		want string
	}{
		"negative":       {-0.01, "-0.01"},
		"below one cell": {0.99 * pipeCell, "0.000825"},
		"tiny":           {1e-9, "1e-09"},
		"NaN":            {math.NaN(), "NaN"},
		"positive Inf":   {math.Inf(1), "+Inf"},
		"negative Inf":   {math.Inf(-1), "-Inf"},
	} {
		t.Run(name, func(t *testing.T) {
			req := pipeRequest()
			req.Planes[0].SizeM = c.size
			_, err := casegen.SamplingFile(req, pipeSolved())
			if err == nil || !strings.Contains(err.Error(), `"mid"`) || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "0.000833") {
				t.Fatalf("got %v, want an error naming the plane, %q, and the surface cell", err, c.want)
			}
		})
	}
	req := pipeRequest()
	req.Planes[0].SizeM = pipeCell
	if _, err := casegen.SamplingFile(req, pipeSolved()); err != nil {
		t.Errorf("got %v for a limit of exactly one surface cell, want no error", err)
	}
}
