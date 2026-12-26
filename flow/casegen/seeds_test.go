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
)

func TestSeedsOnALine(t *testing.T) {
	line := [2]domain.Point{{0.05, -0.004, 0}, {0.05, 0.004, 0}}
	req := casegen.SampleRequest{
		Streamlines: []casegen.StreamlineSample{{Name: "rake", Line: &line, Count: 5}},
		Fields:      []string{casegen.FieldPressure, casegen.FieldVelocity},
	}
	_, text := samplingText(t, req, pipeSolved())
	want := strings.Join([]string{
		"            type uniform;",
		"            axis x;",
		"            start (0.05 -0.004 0);",
		"            end (0.05 0.004 0);",
		"            nPoints 5;",
	}, "\n")
	if got := block(t, text, "seedSampleSet"); got != want {
		t.Fatalf("got seedSampleSet:\n%s\nwant:\n%s", got, want)
	}
}

func TestSeedAtAPoint(t *testing.T) {
	pt := domain.Point{0.05, 0, math.Copysign(0, -1)}
	req := casegen.SampleRequest{
		Streamlines: []casegen.StreamlineSample{{Name: "axis", At: &pt, Count: 1}},
		Fields:      []string{casegen.FieldPressure, casegen.FieldVelocity},
	}
	_, text := samplingText(t, req, pipeSolved())
	want := strings.Join([]string{
		"            type cloud;",
		"            axis x;",
		"            points ((0.05 0 0));",
	}, "\n")
	if got := block(t, text, "seedSampleSet"); got != want {
		t.Fatalf("got seedSampleSet:\n%s\nwant:\n%s", got, want)
	}
}

func TestStreamlinesNeedOneStart(t *testing.T) {
	pt := domain.Point{0.05, 0, 0}
	line := [2]domain.Point{{0.05, -0.004, 0}, {0.05, 0.004, 0}}
	same := [2]domain.Point{{0.05, 0, 0}, {0.05, 0, 0}}
	nanPt := domain.Point{math.NaN(), 0, 0}
	infLine := [2]domain.Point{{0.05, math.Inf(1), 0}, {0.05, 0.004, 0}}

	cases := map[string]struct {
		sample casegen.StreamlineSample
		want   string
	}{
		"zero starts":       {casegen.StreamlineSample{Name: "s", Count: 5}, "exactly one"},
		"patch and point":   {casegen.StreamlineSample{Name: "s", FromPatch: "L0001", At: &pt, Count: 1}, "exactly one"},
		"patch and line":    {casegen.StreamlineSample{Name: "s", FromPatch: "L0001", Line: &line, Count: 5}, "exactly one"},
		"line and point":    {casegen.StreamlineSample{Name: "s", Line: &line, At: &pt, Count: 1}, "exactly one"},
		"all three starts":  {casegen.StreamlineSample{Name: "s", FromPatch: "L0001", Line: &line, At: &pt, Count: 1}, "exactly one"},
		"point count 2":     {casegen.StreamlineSample{Name: "s", At: &pt, Count: 2}, "expected 1"},
		"point count 0":     {casegen.StreamlineSample{Name: "s", At: &pt, Count: 0}, "expected 1"},
		"point NaN":         {casegen.StreamlineSample{Name: "s", At: &nanPt, Count: 1}, "finite"},
		"line count 1":      {casegen.StreamlineSample{Name: "s", Line: &line, Count: 1}, "2 to 1000"},
		"line count 1001":   {casegen.StreamlineSample{Name: "s", Line: &line, Count: 1001}, "2 to 1000"},
		"line equal ends":   {casegen.StreamlineSample{Name: "s", Line: &same, Count: 5}, "distinct"},
		"line infinite end": {casegen.StreamlineSample{Name: "s", Line: &infLine, Count: 5}, "finite"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			req := casegen.SampleRequest{Streamlines: []casegen.StreamlineSample{c.sample}, Fields: []string{casegen.FieldPressure}}
			if _, err := casegen.SamplingFile(req, pipeSolved()); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want error containing %q", err, c.want)
			}
		})
	}
}

func TestPatchSeedsAreAsBefore(t *testing.T) {
	file, err := casegen.SamplingFile(pipeRequest(), pipeSolved())
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join("testdata", "sampling", "flowSample"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(file.Content, want) {
		t.Fatalf("patchSeed output changed:\ngot:\n%s\nwant:\n%s", file.Content, want)
	}
}
