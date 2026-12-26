// SPDX-License-Identifier: GPL-3.0-or-later

//go:build solvers

package solvertest

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/vtp"
)

// The analytic values at the wall of the usual pipe. The outlet is at 0 Pa and 50 mm from the
// middle: 998.2 kg/m3 * 6.4e-4 m/s2 * 0.050 m. The wall shear stress is density * 6.4e-4 m/s2 * D / 4.
const (
	wantMiddlePa = 0.0319424
	wantShearPa  = 1.5971e-3
	wantBoreM2   = 3.14159e-3
)

func TestSectionAndStreamlinesOfThePipe(t *testing.T) {
	run := usualPipe(t, defaultCells)
	shapes := run.sample(t, casegen.SampleRequest{
		Planes:      []casegen.PlaneSample{{Name: "mid", Origin: domain.Point{0.050, 0, 0}, Normal: domain.Point{1, 0, 0}}},
		Streamlines: []casegen.StreamlineSample{{Name: "lines", FromPatch: run.study.Openings[0].Patch, Count: 40}},
	})
	checkNear(t, "area of the section in m2", shapes["mid"].Area(), wantAreaM2, 0.02)
	checkNear(t, "largest velocity in m/s", largestSpeed(t, shapes["mid"]), wantCenterMS, 0.05)
	// Each of the 40 points gives a second line upstream, which is very short.
	long := 0
	for _, length := range shapes["lines"].LineLengths() {
		if length > 0.090 {
			long++
		}
	}
	t.Logf("%d of %d lines are longer than 90 mm", long, len(shapes["lines"].Lines))
	if long < 1 {
		t.Errorf("no line is longer than 90 mm, want one or more of 40")
	}
}

// The request names no patch, so it asks for all walls. The area shows that the outer face of
// the part, which is not in the fluid, is not in the result.
func TestWallPressureOfThePipe(t *testing.T) {
	run := usualPipe(t, defaultCells)
	walls := run.sample(t, casegen.SampleRequest{Patches: []casegen.PatchSample{{Name: "walls"}}})["walls"]
	checkNear(t, "area of the bore in m2", walls.Area(), wantBoreM2, 0.02)
	reference, err := casegen.ReferencePressurePa(run.study)
	if err != nil {
		t.Fatal(err)
	}
	middle := areaMean(t, between(walls, 0.045, 0.055), "p")
	checkNear(t, "pressure on the wall at 50 mm in Pa", casegen.StudyPressurePa(middle, run.study.Fluid.DensityKgM3, reference), wantMiddlePa, accuracy)
}

func TestWallShearStressOfThePipe(t *testing.T) {
	run := usualPipe(t, defaultCells)
	walls := run.sample(t, casegen.SampleRequest{
		Patches: []casegen.PatchSample{{Name: "walls"}},
		Fields:  []string{casegen.FieldShear},
	})["walls"]
	band := between(walls, 0.045, 0.055)
	mag, err := band.Magnitude(casegen.FieldShear)
	if err != nil {
		t.Fatal(err)
	}
	band.Fields = append(band.Fields, mag)
	mean := areaMean(t, band, mag.Name)
	checkNear(t, "wall shear stress at 50 mm in Pa", casegen.ShearStressPa(mean, run.study.Fluid.DensityKgM3), wantShearPa, accuracy)
	if written, err := filepath.Glob(filepath.Join(run.folder, "[0-9]*", casegen.FieldShear)); err != nil || len(written) != 0 {
		t.Errorf("got %q and error %v, want no wallShearStress field in any time folder", written, err)
	}
}

// between has only the triangles whose center has an x between two values in metres.
func between(shape vtp.PolyData, from, to float64) vtp.PolyData {
	all := shape.Triangles
	shape.Triangles = nil
	for _, t := range all {
		x := (shape.Points[t[0]][0] + shape.Points[t[1]][0] + shape.Points[t[2]][0]) / 3
		if from <= x && x <= to {
			shape.Triangles = append(shape.Triangles, t)
		}
	}
	return shape
}

func TestSectionBesideAnOpeningOfADifferentBranch(t *testing.T) {
	snap := flowtest.TeeSnapshot(0.010, 0.014, 0.100, 0.030, usualFacets)
	s := flowtest.PipeStudy(snap)
	s.ID = "tee-branch"
	branch := s.AddOpening("end-2", 1)
	s.Conditions = append(s.Conditions, study.Condition{
		ID: "branch", Kind: study.ConditionPressureOutlet, Patch: branch,
		Value: study.Quantity{Value: 0, Unit: "Pa"},
	})
	run := flowCase{study: s, snap: snap, ranks: ranksUpTo(4)}.run(t)
	run.mustBe(t, pipeline.Complete)

	ctx, cancel := testContext(t)
	defer cancel()
	req := casegen.SampleRequest{
		Planes: []casegen.PlaneSample{{Name: "main", Origin: domain.Point{0.070, 0, 0}, Normal: domain.Point{1, 0, 0}}},
		Fields: []string{casegen.FieldPressure, casegen.FieldVelocity},
	}
	var notReady pipeline.NotReadyError
	if _, err := run.engine.TakeSamples(ctx, run.study, req); !errors.As(err, &notReady) || !strings.Contains(err.Error(), "opening "+string(branch)) {
		t.Fatalf("got %v without a limit, want NotReadyError naming opening %s", err, branch)
	}
	req.Planes[0].SizeM = 0.020
	samples, err := run.engine.TakeSamples(ctx, run.study, req)
	if err != nil {
		t.Fatalf("limited plane failed: %v", err)
	}
	checkNear(t, "area of the limited section in the main pipe in m2", samples.Shapes["main"].Area(), wantAreaM2, 0.02)
}
