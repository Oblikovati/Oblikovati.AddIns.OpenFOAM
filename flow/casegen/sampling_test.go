// SPDX-License-Identifier: GPL-3.0-or-later

package casegen_test

import (
	"math"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/study"
)

// pipeRequest is a section in the middle of the usual pipe and 40 lines from its inlet.
func pipeRequest() casegen.SampleRequest {
	return casegen.SampleRequest{
		Planes:      []casegen.PlaneSample{{Name: "mid", Origin: domain.Point{0.05, 0, 0}, Normal: domain.Point{1, 0, 0}}},
		Streamlines: []casegen.StreamlineSample{{Name: "jet", FromPatch: "L0001", Count: 40}},
		Fields:      []string{"p", "U"},
	}
}

// pipeSolved is the mesh of the usual pipe in OpenFOAM v2512.
func pipeSolved() casegen.SampledMesh {
	return casegen.SampledMesh{Cells: 23124, SurfaceCellM: pipeCell, Openings: map[study.PatchID]casegen.SampledOpening{
		"L0001": {Faces: 222, Corners: pipeRim(0)}, "L0002": {Faces: 206, Corners: pipeRim(0.1)},
	}}
}

func samplingText(t *testing.T, req casegen.SampleRequest, mesh casegen.SampledMesh) (casegen.File, string) {
	t.Helper()
	file, err := casegen.SamplingFile(req, mesh)
	if err != nil {
		t.Fatal(err)
	}
	return file, string(file.Content)
}

func TestSamplingFileOfThePipe(t *testing.T) {
	file, _ := samplingText(t, pipeRequest(), pipeSolved())
	compareGolden(t, filepath.Join("testdata", "sampling", "flowSample"), file.Content)
}

// Without the axis, OpenFOAM v2512 writes a fatal block and ends with the code 0.
func TestStreamlineSeedHasAnAxis(t *testing.T) {
	_, text := samplingText(t, pipeRequest(), pipeSolved())
	wantText(t, block(t, text, "seedSampleSet"), "type patchSeed;", "patches (L0001);", "axis x;", "maxPoints 40;")
}

// A seed on an outlet has its line upstream, and one on an inlet downstream.
func TestStreamlinesGoInBothDirections(t *testing.T) {
	_, text := samplingText(t, pipeRequest(), pipeSolved())
	wantText(t, text, "direction bidirectional;")
}

func TestSectionHasTheOriginAndADirection(t *testing.T) {
	req := pipeRequest()
	req.Planes[0].Normal = domain.Point{0, -3e-200, 6e-200}
	_, text := samplingText(t, req, pipeSolved())
	wantText(t, block(t, text, "plane_mid"), "type cuttingPlane;", "planeType pointAndNormal;", "point (0.05 0 0);", "normal (0 -0.5 1);",
		"interpolate true;", "regularise false;")
}

func TestSamplingFileNameIsADigestOfTheContent(t *testing.T) {
	first, text := samplingText(t, pipeRequest(), pipeSolved())
	if !regexp.MustCompile(`^system/flowSample_[0-9a-f]{16}$`).MatchString(first.Path) {
		t.Fatalf("got the path %q, want system/flowSample_<digest>", first.Path)
	}
	if again, same := samplingText(t, pipeRequest(), pipeSolved()); again.Path != first.Path || same != text {
		t.Errorf("got %s and %s for equal requests", first.Path, again.Path)
	}
	negative := pipeRequest()
	negative.Planes[0].Origin[1], negative.Planes[0].Normal[2] = math.Copysign(0, -1), math.Copysign(0, -1)
	if again, _ := samplingText(t, negative, pipeSolved()); again.Path != first.Path {
		t.Errorf("got %s and %s for requests that differ only in the sign of 0", first.Path, again.Path)
	}
	other := pipeRequest()
	other.Planes[0].Origin[0] = 0.051
	if changed, _ := samplingText(t, other, pipeSolved()); changed.Path == first.Path {
		t.Errorf("got the path %s for two different planes", first.Path)
	}
}

// The number of steps follows the length of the flow path in cells, so a part of
// 1 m and one of 1 mm with equal meshes have equal limits.
func TestStreamlineLimitFollowsTheMesh(t *testing.T) {
	limit := regexp.MustCompile(`lifeTime (\d+);`)
	steps := func(mesh casegen.SampledMesh) string {
		_, text := samplingText(t, pipeRequest(), mesh)
		found := limit.FindStringSubmatch(text)
		if found == nil || strings.Contains(text, "trackLength") {
			t.Fatalf("got no step limit, or a length in metres, in:\n%s", text)
		}
		return found[1]
	}
	if got := steps(pipeSolved()); got != "6780" { // 23124 cells / 206 faces = 113 cells, with 60 steps for each
		t.Errorf("got %s steps, want 6780", got)
	}
	longer := pipeSolved()
	longer.Cells *= 10
	if got := steps(longer); got != "67380" {
		t.Errorf("got %s steps for a pipe of 10 times the length, want 67380", got)
	}
	longer.Cells = 2_000_000_000
	if got := steps(longer); got != "1000000" {
		t.Errorf("got %s steps, want the largest limit 1000000", got)
	}
}

func TestSampleResultPaths(t *testing.T) {
	file := casegen.File{Path: "system/flowSample_12"}
	for got, want := range map[string]string{
		casegen.SectionFile(file, "110", "mid"):                       "postProcessing/flowSample_12/110/plane_mid.vtp",
		casegen.StreamlineFile(file, "110", "jet"):                    "postProcessing/sets/flowSample_12_jet/110/track0.vtp",
		strings.Join(casegen.SampleFolders(file, pipeRequest()), " "): "postProcessing/flowSample_12 postProcessing/sets/flowSample_12_jet",
		strings.Join(casegen.PostProcess(file).Args, "|"):             "-dict|system/flowSample_12|-fields|(p U)|-latestTime",
	} {
		if got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}

func TestSampleRefusesAZeroNormal(t *testing.T) {
	req := pipeRequest()
	req.Planes[0].Normal = domain.Point{}
	_, err := casegen.SamplingFile(req, pipeSolved())
	if err == nil || !strings.Contains(err.Error(), "mid") || !strings.Contains(err.Error(), "normal") {
		t.Fatalf("got %v, want an error that names the plane and its normal", err)
	}
}

func TestSamplingFileRefuses(t *testing.T) {
	cases := map[string]struct {
		change func(*casegen.SampleRequest)
		want   string
	}{
		"nothing":            {func(r *casegen.SampleRequest) { r.Planes, r.Streamlines = nil, nil }, "0 planes"},
		"empty name":         {func(r *casegen.SampleRequest) { r.Planes[0].Name = "" }, `name ""`},
		"path in a name":     {func(r *casegen.SampleRequest) { r.Planes[0].Name = "../x" }, `"../x"`},
		"letter not ASCII":   {func(r *casegen.SampleRequest) { r.Streamlines[0].Name = "é" }, `"é"`},
		"long name":          {func(r *casegen.SampleRequest) { r.Planes[0].Name = strings.Repeat("a", 65) }, "64"},
		"one name for two":   {func(r *casegen.SampleRequest) { r.Streamlines[0].Name = "mid" }, "two times"},
		"one name for files": {func(r *casegen.SampleRequest) { r.Streamlines[0].Name = "MID" }, "two times"},
		"no points":          {func(r *casegen.SampleRequest) { r.Streamlines[0].Count = 0 }, "0 points"},
		"many points":        {func(r *casegen.SampleRequest) { r.Streamlines[0].Count = 1001 }, "1 to 1000"},
		"a wall":             {func(r *casegen.SampleRequest) { r.Streamlines[0].FromPatch = "F0001" }, "L0001, L0002"},
		"no fields":          {func(r *casegen.SampleRequest) { r.Fields = nil }, "0 fields"},
		"unknown field":      {func(r *casegen.SampleRequest) { r.Fields = []string{"p", "T"} }, `"T"`},
		"field two times":    {func(r *casegen.SampleRequest) { r.Fields = []string{"p", "p"} }, "two times"},
		"origin":             {func(r *casegen.SampleRequest) { r.Planes[0].Origin[1] = math.NaN() }, "NaN"},
		"normal":             {func(r *casegen.SampleRequest) { r.Planes[0].Normal[1] = math.Inf(1) }, "Inf"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			req := pipeRequest()
			c.change(&req)
			file, err := casegen.SamplingFile(req, pipeSolved())
			if err == nil || !strings.Contains(err.Error(), c.want) || file.Path != "" {
				t.Fatalf("got the file %q and the error %v, want an error with %q", file.Path, err, c.want)
			}
		})
	}
}

func TestStreamlinesNeedAMeshWithCells(t *testing.T) {
	mesh := pipeSolved()
	mesh.Cells = 0
	if _, err := casegen.SamplingFile(pipeRequest(), mesh); err == nil || !strings.Contains(err.Error(), "0 cells") {
		t.Fatalf("got %v, want an error with the number of cells", err)
	}
}

func TestStudyPressureHasTheReference(t *testing.T) {
	if got := casegen.StudyPressurePa(2, 1000, 5e4); got != 52000 {
		t.Fatalf("got %g Pa, want 2 m2/s2 * 1000 kg/m3 + 5e4 Pa = 52000", got)
	}
}
