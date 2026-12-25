// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/pipeline"
)

// The mean of a field with such a value is no number, so the sample is no result.
func TestSampleWithAValueThatIsNotFiniteIsAnError(t *testing.T) {
	half := flowtest.PipeInletPressure / 2
	pressures := fmt.Sprint(half, half, half)
	for _, c := range []struct{ pattern, text, old, changed, sample, field string }{
		{"*/87/plane_mid.vtp", flowtest.PlaneFile(), pressures, "nan 0 0", `plane "mid"`, `"p"`},
		{"*/87/plane_mid.vtp", flowtest.PlaneFile(), pressures, "0 0 -inf", `plane "mid"`, `"p"`},
		{"sets/*/87/track0.vtp", flowtest.TracksFile(0.1), "0.002 0 0 ", "0.002 inf 0 ", `streamlines "jet"`, `"U"`},
	} {
		pipe := solvedPipe(t, 1)
		text := strings.Replace(c.text, c.old, c.changed, 1)
		if text == c.text {
			t.Fatalf("the file has no %q: %s", c.old, c.text)
		}
		pipe.replaceSamples(t, c.pattern, text)
		pipe.expectSampleFault(t, context.Background(), pipeline.Failed, c.sample, c.field, "finite")
	}
}

// Only a part of the section is in the mesh there, and OpenFOAM gives no message.
func TestSampleRefusesAPlaneInAnOpening(t *testing.T) {
	pipe := solvedPipe(t, 1)
	for x, opening := range map[float64]string{0: "L0001", 0.0995: "L0002"} {
		req := pipeSamples()
		req.Planes[0].Origin = domain.Point{x, 0, 0}
		pipe.expectSampleRefusal(t, req, "opening "+opening)
	}
}

// A line has one point for each step, so one with the limit can be cut (v2512).
func TestLinesAtTheStepLimitGiveAWarning(t *testing.T) {
	const limit = 6780 // 60 steps for each of the 113 cells of the pipe
	for points, warnings := range map[int]int{limit - 1: 0, limit: 1} {
		pipe := solvedPipe(t, 1)
		pipe.replaceSamples(t, "sets/*/87/track0.vtp", flowtest.LongTrackFile(points))
		samples := pipe.sample(t)
		if len(samples.Warnings) != warnings {
			t.Fatalf("%d points: got the warnings %q, want %d", points, samples.Warnings, warnings)
		}
		if warnings > 0 && (!strings.Contains(samples.Warnings[0], `"jet"`) || !strings.Contains(samples.Warnings[0], "1 of 2 lines") || !strings.Contains(samples.Warnings[0], "6780")) {
			t.Errorf("got the warning %q, want the name, the number of lines, and the limit", samples.Warnings[0])
		}
	}
}

func TestTakeSamplesRefusesADifferentStudy(t *testing.T) {
	pipe := solvedPipe(t, 1)
	changed := pipe.study
	changed.Fluid.DensityKgM3 = 850
	_, err := pipe.engine.TakeSamples(context.Background(), changed, pipeSamples())
	var refusal pipeline.NotReadyError
	if !errors.As(err, &refusal) || !strings.Contains(err.Error(), "has changed after") || pipe.postProcessLine() != "" {
		t.Errorf("got the error %v and the commands %q, want a refusal before postProcess", err, pipe.runner.Commands())
	}
}

func TestTakeSamplesAcceptsANewName(t *testing.T) {
	pipe := solvedPipe(t, 1)
	renamed := pipe.study
	renamed.Name = "A different name"
	if _, err := pipe.engine.TakeSamples(context.Background(), renamed, pipeSamples()); err != nil {
		t.Errorf("got the error %v, want the samples of the last run", err)
	}
}

// A report of an older version has no cell, and a limit of 0 would permit each plane.
func TestSampleNeedsTheCellOfTheReport(t *testing.T) {
	pipe := newScriptedPipe(t, 1)
	report := pipe.run(t, context.Background(), 1)
	if report.SurfaceCellM < 0.0008 || report.SurfaceCellM > 0.00084 {
		t.Errorf("got the surface cell %g m, want 10 mm / 12", report.SurfaceCellM)
	}
	report.SurfaceCellM = 0
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pipe.caseFile("flowReport.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	pipe.expectSampleRefusal(t, pipeSamples(), "run the study again")
}

func TestSampleNeedsTheSurfaceOfTheCase(t *testing.T) {
	pipe := solvedPipe(t, 1)
	path := pipe.caseFile("constant/triSurface/domain.stl")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"solid F0001\n", strings.ReplaceAll(string(raw), "solid L0002", "solid F0009")} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		pipe.expectSampleRefusal(t, pipeSamples(), "domain.stl")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	pipe.expectSampleRefusal(t, casegen.SampleRequest{Fields: []string{"p"}, Planes: pipeSamples().Planes}, "domain.stl")
}
