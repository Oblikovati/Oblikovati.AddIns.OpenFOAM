// SPDX-License-Identifier: GPL-3.0-or-later

package casegen_test

import (
	"math"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/study"
)

// The folder of a monitor file has the name of the function object.
func TestMonitorFilesHaveTheNamesOfTheFunctions(t *testing.T) {
	_, texts := generated(t, flowtest.PipeInput())
	functions := block(t, texts[controlPath], "functions")
	for _, file := range []string{casegen.ResidualFile, casegen.PressureFile("L0001"), casegen.FlowFile("L0002"), casegen.GrossFlowFile("L0002")} {
		parts := strings.Split(file, "/")
		if parts[0] != "postProcessing" || parts[2] != "0" {
			t.Fatalf("got the file %s, want postProcessing/<function>/0/<name>.dat", file)
		}
		if block(t, functions, parts[1]) == "" {
			t.Errorf("the file %s belongs to no function", file)
		}
	}
}

func TestCaseHasTheSizesOfItsOpenings(t *testing.T) {
	got, _ := generated(t, flowtest.PipeInput())
	for _, patch := range []study.PatchID{"L0001", "L0002"} {
		diameter, area := got.Openings.DiameterM[patch], got.Openings.AreaM2[patch]
		if math.Abs(diameter-0.010) > 1e-4 || math.Abs(area-7.854e-5) > 1e-6 {
			t.Errorf("%s: got the diameter %g m and the area %g m2, want 0.010 and 7.854e-5", patch, diameter, area)
		}
	}
}

func TestWallSurfacesUsesVTP(t *testing.T) {
	_, texts := generated(t, flowtest.PipeInput())
	surfaces := block(t, block(t, texts[controlPath], "functions"), "surfaces")
	if !strings.Contains(surfaces, "surfaceFormat vtp;") {
		t.Errorf("surfaces block missing surfaceFormat vtp:\n%s", surfaces)
	}
	for _, forbidden := range []string{"surfaceFormat vtk;", "formatOptions"} {
		if strings.Contains(surfaces, forbidden) {
			t.Errorf("surfaces block contains %q, want pure vtp:\n%s", forbidden, surfaces)
		}
	}
	if casegen.LiveSurfaceFolder != "postProcessing/surfaces" {
		t.Errorf("LiveSurfaceFolder = %q, want postProcessing/surfaces", casegen.LiveSurfaceFolder)
	}
	if got, want := casegen.LiveSurfaceFile("100"), "postProcessing/surfaces/100/walls.vtp"; got != want {
		t.Errorf("LiveSurfaceFile(100) = %q, want %q", got, want)
	}
}
