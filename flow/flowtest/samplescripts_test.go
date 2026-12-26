// SPDX-License-Identifier: GPL-3.0-or-later

package flowtest_test

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/vtp"
)

func readSample(t *testing.T, text string) vtp.PolyData {
	t.Helper()
	poly, err := vtp.Read(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	return poly
}

func TestSampleFilesHaveTheirConstants(t *testing.T) {
	plane := readSample(t, flowtest.PlaneFile())
	pressure, err := plane.AreaMean("p")
	if err != nil || math.Abs(pressure-flowtest.PipeInletPressure/2) > 1e-15 || math.Abs(plane.Area()-flowtest.PipePlaneArea) > 1e-15 {
		t.Errorf("got the pressure %g, the area %g, and the error %v", pressure, plane.Area(), err)
	}
	speed, err := plane.Magnitude("U")
	if err != nil || slices.Max(speed.Values) != flowtest.PipePlaneSpeed {
		t.Errorf("got the speeds %v and the error %v, want the largest %g", speed.Values, err, flowtest.PipePlaneSpeed)
	}
	walls := readSample(t, flowtest.WallFile())
	pressure, err = walls.AreaMean("p")
	if err != nil || math.Abs(pressure-flowtest.PipeInletPressure/2) > 1e-10 || len(walls.Triangles) == 0 {
		t.Errorf("got the pressure %g on %d triangles of the walls and the error %v, want the middle of the drop", pressure, len(walls.Triangles), err)
	}
	tracks := readSample(t, flowtest.TracksFile(flowtest.PipeLineLength))
	if got := tracks.LineLengths(); !slices.Equal(got, []float64{flowtest.PipeLineLength, 0}) {
		t.Errorf("got the lengths %v, want %g and 0", got, flowtest.PipeLineLength)
	}
}

func TestWallFileHasVelocityAndShear(t *testing.T) {
	walls := readSample(t, flowtest.WallFile())
	shear, err := walls.Magnitude("wallShearStress")
	if err != nil || len(shear.Values) == 0 || shear.Values[0] != flowtest.PipeWallShear {
		t.Errorf("got wall shear %v and the error %v, want %g", shear.Values, err, flowtest.PipeWallShear)
	}
	if _, err := walls.Field("U"); err != nil {
		t.Errorf("got no U on walls: %v", err)
	}
}

func TestSampleScriptWritesEachRequest(t *testing.T) {
	folder := t.TempDir()
	if err := os.Mkdir(filepath.Join(folder, "system"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"flowSample_1", "flowSample_2", "controlDict"} {
		if err := os.WriteFile(filepath.Join(folder, "system", name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(folder, "system", "flowForce_1"), []byte("functions\n{\n    flowForce_1_bore\n    {\n    }\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	flowtest.SampleScript([]string{"a"}, []string{"b"}, []string{"c"}).BeforeEnd(folder)
	for _, name := range []string{
		"flowSample_1/87/plane_a.vtp", "flowSample_2/87/plane_a.vtp", "flowSample_1/87/patch_c.vtp",
		"sets/flowSample_1_b/87/track0.vtp", "flowForce_1_bore/87/force.dat", "flowForce_1_bore/87/moment.dat",
	} {
		if _, err := os.Stat(filepath.Join(folder, "postProcessing", filepath.FromSlash(name))); err != nil {
			t.Error(err)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("got no panic for a folder without a request")
		}
	}()
	flowtest.SampleScript(nil, nil, nil).BeforeEnd(t.TempDir())
}
