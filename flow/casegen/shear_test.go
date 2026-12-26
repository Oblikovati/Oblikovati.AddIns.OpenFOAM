// SPDX-License-Identifier: GPL-3.0-or-later

package casegen_test

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
)

func shearRequest(fields ...string) casegen.SampleRequest {
	return casegen.SampleRequest{
		Patches: []casegen.PatchSample{{Name: "walls"}},
		Fields:  fields,
	}
}

func TestShearComesBeforeTheSurfaces(t *testing.T) {
	for _, fields := range [][]string{{casegen.FieldShear}, {casegen.FieldPressure, casegen.FieldShear}} {
		_, text := samplingText(t, shearRequest(fields...), twoWalls())
		shearBlock := block(t, text, casegen.FieldShear)
		wantText(t, shearBlock, "type wallShearStress;", "libs (fieldFunctionObjects);", "writeControl writeTime;", "writeFields false;")
		shearPos := strings.Index(text, "type wallShearStress;")
		surfacesPos := strings.Index(text, "type surfaces;")
		if shearPos < 0 || surfacesPos < 0 || shearPos >= surfacesPos {
			t.Errorf("fields %v: got wallShearStress at %d and surfaces at %d, want wallShearStress before surfaces in:\n%s",
				fields, shearPos, surfacesPos, text)
		}
		wantText(t, text, "fields ("+strings.Join(fields, " ")+");")
	}
}

func TestShearNeedsTheSolverProgram(t *testing.T) {
	file := casegen.File{Path: "system/flowSample_12"}
	wantArgs := []string{"-postProcess", "-dict", "system/flowSample_12", "-fields", "(p U phi)", "-latestTime"}
	for _, fields := range [][]string{{casegen.FieldShear}, {casegen.FieldPressure, casegen.FieldVelocity, casegen.FieldShear}} {
		step := casegen.SampleStep(file, fields)
		if step.Program != "simpleFoam" || step.Parallel || !slices.Equal(step.Args, wantArgs) {
			t.Errorf("fields %v: got %+v, want simpleFoam on one rank with %q", fields, step, wantArgs)
		}
	}
}

func TestShearOnAPlaneIsRefused(t *testing.T) {
	cases := map[string]casegen.SampleRequest{
		"plane": {
			Planes: pipeRequest().Planes,
			Fields: []string{casegen.FieldShear},
		},
		"plane and patches": {
			Planes:  pipeRequest().Planes,
			Patches: []casegen.PatchSample{{Name: "walls"}},
			Fields:  []string{casegen.FieldPressure, casegen.FieldShear},
		},
		"streamlines": {
			Streamlines: pipeRequest().Streamlines,
			Fields:      []string{casegen.FieldShear},
		},
	}
	for name, req := range cases {
		t.Run(name, func(t *testing.T) {
			file, err := casegen.SamplingFile(req, twoWalls())
			if err == nil || file.Path != "" || !strings.Contains(err.Error(), casegen.FieldShear) || !strings.Contains(err.Error(), "patches") {
				t.Fatalf("got the file %q and the error %v, want a refusal naming %s and patches", file.Path, err, casegen.FieldShear)
			}
		})
	}
}

func TestPressureStillUsesPostProcess(t *testing.T) {
	file, err := casegen.SamplingFile(pipeRequest(), pipeSolved())
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join("testdata", "sampling", "flowSample"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(file.Content, want) {
		t.Errorf("the file of an old request changed:\n%s", file.Content)
	}
	for _, fields := range [][]string{{casegen.FieldPressure}, {casegen.FieldVelocity}, {casegen.FieldPressure, casegen.FieldVelocity}} {
		got, wantStep := casegen.SampleStep(file, fields), casegen.PostProcess(file)
		if got.Program != wantStep.Program || got.Parallel != wantStep.Parallel || !slices.Equal(got.Args, wantStep.Args) {
			t.Errorf("fields %v: got %+v, want %+v", fields, got, wantStep)
		}
	}
}

func TestShearStressPa(t *testing.T) {
	got, want := casegen.ShearStressPa(1.6e-6, 998.2), 1.59712e-3
	if math.Abs(got-want) > 1e-12 {
		t.Fatalf("got %g Pa, want %g Pa", got, want)
	}
}
