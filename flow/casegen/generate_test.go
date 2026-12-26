// SPDX-License-Identifier: GPL-3.0-or-later

package casegen_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/study"
)

const (
	controlPath  = "system/controlDict"
	solutionPath = "system/fvSolution"
)

func TestErrorPathLeadsToTheCondition(t *testing.T) {
	got, err := casegen.Generate(flowtest.PipeInput())
	if err != nil {
		t.Fatal(err)
	}
	want := study.Source{Kind: study.SourceCondition, ID: "inlet"}
	if source := got.Sources["0/U/boundaryField/L0001"]; source != want {
		t.Fatalf("source of L0001 is %v, want %v", source, want)
	}
	want = study.Source{Kind: study.SourcePatch, ID: "F0001"}
	if source := got.Sources["0/p/boundaryField/F0001"]; source != want {
		t.Fatalf("source of the default wall is %v, want %v", source, want)
	}
}

func TestGenerateOfThePipe(t *testing.T) {
	got, _ := generated(t, flowtest.PipeInput())
	var paths []string
	for _, f := range got.Files {
		paths = append(paths, f.Path)
		compareGolden(t, filepath.Join("testdata", "pipe", filepath.FromSlash(f.Path)), f.Content)
	}
	want := []string{
		pressurePath, velocityPath,
		"constant/transportProperties", "constant/triSurface/domain.stl", "constant/triSurface/features.obj", "constant/turbulenceProperties",
		blockMeshPath, controlPath, "system/decomposeParDict", "system/fvSchemes", solutionPath, qualityPath, snappyPath,
	}
	slices.Sort(want)
	if !slices.Equal(paths, want) {
		t.Fatalf("got the files %q, want %q", paths, want)
	}
}

// A run replaces this file after it counted the cells, so it must be that of a new case.
func TestRanksFileIsThatOfTheCase(t *testing.T) {
	in := flowtest.PipeInput()
	in.Ranks = 3
	made, err := casegen.Generate(in)
	if err != nil {
		t.Fatal(err)
	}
	file, err := casegen.RanksFile(3)
	i := slices.IndexFunc(made.Files, func(f casegen.File) bool { return f.Path == file.Path })
	if err != nil || i < 0 || !bytes.Equal(made.Files[i].Content, file.Content) {
		t.Errorf("got %s %s and the error %v, want the file of the case", file.Path, file.Content, err)
	}
	if _, err := casegen.RanksFile(0); err == nil || !strings.Contains(err.Error(), "0 ranks") {
		t.Errorf("got %v, want a refusal of 0 ranks", err)
	}
}

// The digest of a study does not have its name, so the name must not be in the case.
func TestNameOfTheStudyIsNotInTheCase(t *testing.T) {
	_, want := generated(t, flowtest.PipeInput())
	renamed := flowtest.PipeInput()
	renamed.Study.Name = "A different name"
	if _, got := generated(t, renamed); !maps.Equal(got, want) {
		t.Error("a new name changed the files of the case")
	}
}

func TestGenerateIsDeterministic(t *testing.T) {
	first, _ := generated(t, flowtest.PipeInput())
	for range 19 {
		next, _ := generated(t, flowtest.PipeInput())
		if !slices.EqualFunc(first.Files, next.Files, func(a, b casegen.File) bool {
			return a.Path == b.Path && string(a.Content) == string(b.Content)
		}) {
			t.Fatal("an equal study gave different files")
		}
	}
	for _, f := range first.Files {
		for what, name := range localNames(t) {
			if regexp.MustCompile(`(^|[^\w.])` + regexp.QuoteMeta(name) + `($|[^\w.])`).Match(f.Content) {
				t.Errorf("%s has the %s %q", f.Path, what, name)
			}
		}
	}
}

// localNames gives the facts about this computer and this day that a case must not have.
func localNames(t *testing.T) map[string]string {
	t.Helper()
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	account, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	folder, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{"host name": host, "user name": account.Username, "folder": folder, "year": fmt.Sprint(time.Now().Year())}
}

func TestControlDictionaryHasTheLiveChannel(t *testing.T) {
	_, files := generated(t, flowtest.PipeInput())
	control := files[controlPath]
	wantText(t, control, "application simpleFoam;", "startFrom latestTime;", "stopAt endTime;", "endTime 2000;",
		"runTimeModifiable true;", "writeFormat ascii;", "writePrecision 10;")
	functions := block(t, control, "functions")
	for name, want := range map[string][]string{
		"residuals":              {"type solverInfo;", "fields (p U);"},
		"openingPressure_L0001":  {"type surfaceFieldValue;", "regionType patch;", "name L0001;", "operation areaAverage;", "fields (p);"},
		"openingFlow_L0001":      {"type surfaceFieldValue;", "regionType patch;", "name L0001;", "operation sum;", "fields (phi);"},
		"openingPressure_L0002":  {"name L0002;"},
		"openingFlow_L0002":      {"name L0002;"},
		"openingGrossFlow_L0002": {"type surfaceFieldValue;", "regionType patch;", "name L0002;", "operation sumMag;", "fields (phi);"},
		"wallForce":              {"type forces;", "rho rhoInf;", "rhoInf 998.2;", `patches ("F.*");`},
		"surfaces":               {"type surfaces;", "surfaceFormat vtk;", "format ascii;", `patches ("F.*");`, "fields (p U);"},
		"stop":                   {"type abort;", "file \"" + casegen.StopFile + "\";", "action writeNow;"},
	} {
		wantText(t, block(t, functions, name), want...)
	}
	// surfaceFieldValue stops the solver when its patch does not exist.
	if strings.Contains(functions, "name F") {
		t.Errorf("a monitor names one face, and that face can be outside the fluid:\n%s", functions)
	}
}

func TestSolverSettingsFollowTheStudy(t *testing.T) {
	in := flowtest.PipeInput()
	in.Study.Stop.ResidualTarget, in.Ranks = 1e-7, 3
	_, files := generated(t, in)
	solution := files[solutionPath]
	wantText(t, block(t, solution, "residualControl"), "p 1e-07;", "U 1e-07;")
	wantText(t, block(t, solution, "SIMPLE"), "consistent true;")
	wantText(t, block(t, solution, "equations"), "U 0.9;")
	wantText(t, block(t, solution, "p"), "solver GAMG;")
	wantText(t, block(t, solution, "U"), "solver smoothSolver;")
	wantText(t, files["system/fvSchemes"], "div(phi,U) bounded Gauss linearUpwind grad(U);", "default steadyState;")
	wantText(t, files["constant/transportProperties"], "transportModel Newtonian;", "nu 1e-06;")
	wantText(t, files["constant/turbulenceProperties"], "simulationType laminar;")
	wantText(t, files["system/decomposeParDict"], "numberOfSubdomains 3;", "method scotch;")
}

// With 0.9 the solver diverges for a total pressure inlet: measured with OpenFOAM
// v2512 for pipes with Reynolds numbers of 190 to 1800.
func TestTotalPressureInletHasMoreRelaxation(t *testing.T) {
	in := flowtest.PipeInput()
	in.Study.Conditions[0].Kind = study.ConditionTotalPressureInlet
	in.Study.Conditions[0].Value = study.Quantity{Value: 1, Unit: "Pa"}
	_, files := generated(t, in)
	wantText(t, block(t, files[solutionPath], "equations"), "U 0.7;")
}

func TestVelocityRelaxationInFvSolution(t *testing.T) {
	in := flowtest.PipeInput()
	in.Study.Stop.VelocityRelaxation = 0.55
	_, files := generated(t, in)
	wantText(t, block(t, files[solutionPath], "equations"), "U 0.55;")

	in.Study.Conditions[0].Kind = study.ConditionTotalPressureInlet
	in.Study.Conditions[0].Value = study.Quantity{Value: 1, Unit: "Pa"}
	in.Study.Stop.VelocityRelaxation = 0.65
	_, files = generated(t, in)
	wantText(t, block(t, files[solutionPath], "equations"), "U 0.65;")
}

// The solver writes only at a multiple of writeInterval, and not at endTime. A run
// that reaches the maximum must not lose its last result.
func TestLastIterationIsWritten(t *testing.T) {
	for maximum, want := range map[int]int{1: 1, 99: 99, 100: 100, 150: 150, 2000: 100, 2003: 2003, 2050: 205, 2_147_483_647: 2_147_483_647} {
		in := flowtest.PipeInput()
		in.Study.Stop.MaxIterations = maximum
		_, files := generated(t, in)
		wantText(t, files[controlPath], fmt.Sprintf("endTime %d;", maximum), fmt.Sprintf("writeInterval %d;", want))
	}
}

func TestGenerateRefusesAStudyWithFindings(t *testing.T) {
	in := flowtest.PipeInput()
	in.Study.Fluid.DensityKgM3 = 0
	in.Study.Conditions[0].Value = study.Quantity{Value: 100, Unit: "l/min"}
	got, err := casegen.Generate(in)
	if err == nil || len(got.Files) != 0 {
		t.Fatalf("got %d files and %v, want an error only", len(got.Files), err)
	}
	for _, want := range []string{"fluid.missing", "regime.turbulent"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error %q does not have the code %s", err, want)
		}
	}
}

func TestGenerateRefusesPartsThatDoNotFit(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*casegen.Input)
		want   string
	}{
		"no ranks":                    {func(in *casegen.Input) { in.Ranks = 0 }, "0 ranks"},
		"surface without the opening": {func(in *casegen.Input) { in.Surface.Regions = in.Surface.Regions[:5] }, "L0002"},
		"snapshot without the face":   {func(in *casegen.Input) { in.Snapshot.Faces = in.Snapshot.Faces[:3] }, "end-1"},
		"opening without a loop":      {func(in *casegen.Input) { in.Study.Openings[1].Loop = 9 }, "L0002"},
		"too many cells":              {func(in *casegen.Input) { in.Study.Mesh.MaxCells = 1000 }, "1000"},
		"wrong inside point":          {func(in *casegen.Input) { in.Seeds.Inside[0] = 1 }, "inside point"},
	} {
		in := flowtest.PipeInput()
		c.change(&in)
		if _, err := casegen.Generate(in); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want an error with %q", name, err, c.want)
		}
	}
}

func TestNewInputRefusesWhatGenerateRefuses(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
	incomplete := flowtest.PipeStudy(snap)
	incomplete.Conditions = nil
	if _, err := casegen.NewInput(incomplete, snap, 1); err == nil || !strings.Contains(err.Error(), "condition.missing") {
		t.Errorf("no conditions: got %v, want the code condition.missing", err)
	}
	unbound := flowtest.PipeStudy(snap)
	unbound.Faces = unbound.Faces[1:]
	if _, err := casegen.NewInput(unbound, snap, 1); err == nil || !strings.Contains(err.Error(), "bore") {
		t.Errorf("face without a patch ID: got %v, want an error with the face key", err)
	}
	large := flowtest.PipeStudy(snap)
	large.Mesh.MaxCells = 1000
	if _, err := casegen.NewInput(large, snap, 1); err == nil || !strings.Contains(err.Error(), "1000") {
		t.Errorf("too many cells: got %v, want an error with the limit", err)
	}
}

// An ID of a condition can be the name of a part of the study. The kind keeps them apart.
func TestSourceOfAConditionNamedMesh(t *testing.T) {
	in := flowtest.PipeInput()
	in.Study.Conditions[0].ID = "mesh"
	got, err := casegen.Generate(in)
	if err != nil {
		t.Fatal(err)
	}
	patch := string(in.Study.Conditions[0].Patch)
	for place, want := range map[string]study.Source{
		"0/U/boundaryField/" + patch: {Kind: study.SourceCondition, ID: "mesh"},
		"system/snappyHexMeshDict":   {Kind: study.SourceField, ID: "mesh"},
	} {
		if got.Sources[place] != want {
			t.Errorf("%s comes from %v, want %v", place, got.Sources[place], want)
		}
	}
}

// Each place in the source map is in a file of the case, and each value is a
// condition, a patch, or a field of the study.
func TestSourcesRelateRealPlacesToTheStudy(t *testing.T) {
	in := flowtest.PipeInput()
	got, files := generated(t, in)
	raw, err := study.Encode(in.Study)
	if err != nil {
		t.Fatal(err)
	}
	for place, source := range got.Sources {
		checkPlace(t, files, place)
		checkSource(t, in.Study, raw, place, source)
	}
	for place, want := range map[string]study.Source{
		"constant/transportProperties":                                                             {Kind: study.SourceField, ID: "fluid"},
		"system/snappyHexMeshDict/geometry":                                                        {Kind: study.SourceField, ID: "domain"},
		"system/snappyHexMeshDict/addLayersControls/layers/F0002":                                  {Kind: study.SourcePatch, ID: "F0002"},
		"system/snappyHexMeshDict/castellatedMeshControls/refinementSurfaces/domain/regions/L0002": {Kind: study.SourcePatch, ID: "L0002"},
		"system/controlDict/endTime":                                                               {Kind: study.SourceField, ID: "stop.maxIterations"},
		"system/controlDict/functions/openingPressure_L0002":                                       {Kind: study.SourceCondition, ID: "outlet"},
		"system/fvSolution/SIMPLE/residualControl":                                                 {Kind: study.SourceField, ID: "stop.residualTarget"},
	} {
		if got.Sources[place] != want {
			t.Errorf("%s comes from %v, want %v", place, got.Sources[place], want)
		}
	}
}

// checkPlace follows a path such as system/controlDict/functions/stop.
func checkPlace(t *testing.T, files map[string]string, place string) {
	t.Helper()
	for path, text := range files {
		if place == path {
			return
		}
		rest, inFile := strings.CutPrefix(place, path+"/")
		if !inFile {
			continue
		}
		keys := strings.Split(rest, "/")
		for _, key := range keys[:len(keys)-1] {
			text = block(t, text, key)
		}
		if !regexp.MustCompile(`(?m)^ *` + regexp.QuoteMeta(keys[len(keys)-1]) + `( |$)`).MatchString(text) {
			t.Errorf("%s is not in the case", place)
		}
		return
	}
	t.Errorf("%s is in no file of the case", place)
}

// checkSource makes sure that the ID of a source is one of its kind in the study.
func checkSource(t *testing.T, s study.Study, raw json.RawMessage, place string, source study.Source) {
	t.Helper()
	known := false
	switch source.Kind {
	case study.SourceCondition:
		known = slices.ContainsFunc(s.Conditions, func(c study.Condition) bool { return c.ID == source.ID })
	case study.SourcePatch:
		known = isPatch(s, source.ID)
	case study.SourceField:
		known = hasJSONField(t, raw, source.ID)
	}
	if !known {
		t.Errorf("%s comes from %v, want a condition, a patch, or a field of the study", place, source)
	}
}

func isPatch(s study.Study, id string) bool {
	return slices.ContainsFunc(s.Openings, func(o study.Opening) bool { return string(o.Patch) == id }) ||
		slices.ContainsFunc(s.Faces, func(b study.PatchBinding) bool { return string(b.Patch) == id })
}

func hasJSONField(t *testing.T, raw json.RawMessage, path string) bool {
	t.Helper()
	for _, name := range strings.Split(path, ".") {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		inner, known := fields[name]
		if !known {
			return false
		}
		raw = inner
	}
	return true
}
