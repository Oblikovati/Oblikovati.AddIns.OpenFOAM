// SPDX-License-Identifier: GPL-3.0-or-later

package casegen_test

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/study"
)

func TestForceFileNamesTheGroups(t *testing.T) {
	mesh := twoWalls()
	samples := []casegen.ForceSample{
		{Name: "bore", Walls: []study.PatchID{"F0001"}},
		{Name: "all"},
	}
	file, err := casegen.ForceFile(samples, 998.2, mesh)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^system/flowForce_[0-9a-f]{16}$`).MatchString(file.Path) {
		t.Fatalf("got the path %q, want system/flowForce_<digest>", file.Path)
	}
	base := strings.TrimPrefix(file.Path, "system/")
	boreFn := casegen.ForceFunction(file, "bore")
	allFn := casegen.ForceFunction(file, "all")
	if boreFn != base+"_bore" || allFn != base+"_all" {
		t.Fatalf("got function names %q and %q, want %s_bore and %s_all", boreFn, allFn, base, base)
	}
	want := "FoamFile\n" +
		"{\n" +
		"    version 2.0;\n" +
		"    format ascii;\n" +
		"    class dictionary;\n" +
		"    object " + base + ";\n" +
		"}\n" +
		"functions\n" +
		"{\n" +
		"    " + boreFn + "\n" +
		"    {\n" +
		"        type forces;\n" +
		"        libs (forces);\n" +
		"        writeControl writeTime;\n" +
		"        patches (F0001);\n" +
		"        rho rhoInf;\n" +
		"        rhoInf 998.2;\n" +
		"        CofR (0 0 0);\n" +
		"    }\n" +
		"    " + allFn + "\n" +
		"    {\n" +
		"        type forces;\n" +
		"        libs (forces);\n" +
		"        writeControl writeTime;\n" +
		"        patches (F0001 F0003);\n" +
		"        rho rhoInf;\n" +
		"        rhoInf 998.2;\n" +
		"        CofR (0 0 0);\n" +
		"    }\n" +
		"}\n"
	if got := string(file.Content); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if strings.Contains(string(file.Content), "wallForce") {
		t.Error("force file collided with controlDict wallForce name")
	}
	// Duplicate or reordered wall IDs produce the same file.
	reordered := []casegen.ForceSample{
		{Name: "bore", Walls: []study.PatchID{"F0001", "F0001"}},
		{Name: "all", Walls: []study.PatchID{"F0003", "F0001"}},
	}
	again, err := casegen.ForceFile(reordered, 998.2, mesh)
	if err != nil || again.Path != file.Path || string(again.Content) != string(file.Content) {
		t.Errorf("reordered walls gave %q (%v), want identical %q", again.Path, err, file.Path)
	}
}

func TestDryFaceInAForceGroupIsRefused(t *testing.T) {
	mesh := twoWalls()
	cases := map[string]struct {
		samples []casegen.ForceSample
		density float64
		mesh    casegen.SampledMesh
		want    string
	}{
		"dry face":       {[]casegen.ForceSample{{Name: "outer", Walls: []study.PatchID{"F0002"}}}, 998.2, mesh, "F0002"},
		"opening patch":  {[]casegen.ForceSample{{Name: "inlet", Walls: []study.PatchID{"L0001"}}}, 998.2, mesh, "L0001"},
		"mesh no walls":  {[]casegen.ForceSample{{Name: "all"}}, 998.2, pipeSolved(), "0 walls"},
		"no groups":      {nil, 998.2, mesh, "0 force"},
		"empty name":     {[]casegen.ForceSample{{Name: ""}}, 998.2, mesh, `name ""`},
		"bad name":       {[]casegen.ForceSample{{Name: "../x"}}, 998.2, mesh, `"../x"`},
		"duplicate name": {[]casegen.ForceSample{{Name: "bore"}, {Name: "BORE"}}, 998.2, mesh, "two times"},
		"zero density":   {[]casegen.ForceSample{{Name: "bore"}}, 0, mesh, "density"},
		"nan density":    {[]casegen.ForceSample{{Name: "bore"}}, math.NaN(), mesh, "density"},
		"inf density":    {[]casegen.ForceSample{{Name: "bore"}}, math.Inf(1), mesh, "density"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			file, err := casegen.ForceFile(c.samples, c.density, c.mesh)
			if err == nil || file.Path != "" || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got file %q and err %v, want error containing %q", file.Path, err, c.want)
			}
		})
	}
}

func TestForceStepAndPaths(t *testing.T) {
	file := casegen.File{Path: "system/flowForce_0123456789abcdef"}
	step := casegen.ForceStep(file)
	wantArgs := []string{"-postProcess", "-dict", file.Path, "-fields", "(p U phi)", "-latestTime"}
	if step.Program != "simpleFoam" || step.Parallel || !slices.Equal(step.Args, wantArgs) {
		t.Fatalf("got step %+v, want simpleFoam on 1 rank with %q", step, wantArgs)
	}
	if got := casegen.ForceDataFile(file, "110", "bore"); got != "postProcessing/flowForce_0123456789abcdef_bore/110/force.dat" {
		t.Errorf("got ForceDataFile %q", got)
	}
	if got := casegen.MomentDataFile(file, "110", "bore"); got != "postProcessing/flowForce_0123456789abcdef_bore/110/moment.dat" {
		t.Errorf("got MomentDataFile %q", got)
	}
	folders := casegen.ForceFolders(file, []casegen.ForceSample{{Name: "bore"}, {Name: "all"}})
	wantFolders := []string{
		"postProcessing/flowForce_0123456789abcdef",
		"postProcessing/flowForce_0123456789abcdef_bore",
		"postProcessing/flowForce_0123456789abcdef_all",
	}
	if !slices.Equal(folders, wantFolders) {
		t.Errorf("got folders %q, want %q", folders, wantFolders)
	}
}
