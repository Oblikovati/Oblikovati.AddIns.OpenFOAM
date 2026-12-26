// SPDX-License-Identifier: GPL-3.0-or-later

package casegen_test

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/study"
)

const (
	velocityPath = "0/U"
	pressurePath = "0/p"
)

// generated gives the case and its files by path.
func generated(t *testing.T, in casegen.Input) (casegen.Case, map[string]string) {
	t.Helper()
	got, err := casegen.Generate(in)
	if err != nil {
		t.Fatal(err)
	}
	texts := make(map[string]string, len(got.Files))
	for _, f := range got.Files {
		texts[f.Path] = string(f.Content)
	}
	return got, texts
}

// patchEntries gives the entries of one patch in a field file, one line each.
func patchEntries(t *testing.T, field, patch string) string {
	t.Helper()
	lines := strings.Split(block(t, block(t, field, "boundaryField"), patch), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return strings.Join(lines, " ")
}

func TestPressureGoesToTheCaseAsKinematicValue(t *testing.T) {
	if got := casegen.KinematicPressure(998.2, 998.2); got != 1 {
		t.Fatalf("got %g, want 1", got)
	}
	if got := casegen.PressurePa(casegen.KinematicPressure(2e5, 998.2), 998.2); math.Abs(got-2e5) > 1e-9 {
		t.Fatalf("round trip gave %g, want 2e5", got)
	}
}

// Water has 998.2 kg/m3, so 1996.4 Pa is 2 m2/s2.
var conditionKindCases = []struct {
	condition          study.Condition
	velocity, pressure string
}{
	{
		study.Condition{Kind: study.ConditionFlowRateInlet, Patch: "L0001", Value: study.Quantity{Value: 1e-7, Unit: "m3/s"}},
		"type flowRateInletVelocity; volumetricFlowRate 1e-07; value uniform (0 0 0);", "type zeroGradient;",
	},
	{
		study.Condition{Kind: study.ConditionVelocityInlet, Patch: "L0001", Value: study.Quantity{Value: 2, Unit: "mm/s"}},
		"type surfaceNormalFixedValue; refValue uniform -0.002;", "type zeroGradient;",
	},
	{
		study.Condition{Kind: study.ConditionTotalPressureInlet, Patch: "L0001", Value: study.Quantity{Value: 1996.4, Unit: "Pa"}},
		"type pressureInletOutletVelocity; value uniform (0 0 0);", "type totalPressure; p0 uniform 2;",
	},
	{
		study.Condition{Kind: study.ConditionPressureOutlet, Patch: "L0001", Value: study.Quantity{Value: 1996.4, Unit: "Pa"}},
		"type inletOutlet; inletValue uniform (0 0 0); value uniform (0 0 0);", "type fixedValue; value uniform 0;", // the first outlet is the reference
	},
	{
		study.Condition{Kind: study.ConditionSlipWall, Patch: "F0001"},
		"type slip;", "type slip;",
	},
	{
		study.Condition{Kind: study.ConditionMovingWall, Patch: "F0003", Value: study.Quantity{Value: 5, Unit: "m/s"}, Direction: [3]float64{0, 3, 4}}, // the end at x = 0
		"type fixedValue; value uniform (0 3 4);", "type zeroGradient;",
	},
}

func TestEachConditionKind(t *testing.T) {
	for _, c := range conditionKindCases {
		in := flowtest.PipeInput()
		if c.condition.ID = "inlet"; c.condition.Patch == "L0001" {
			in.Study.Conditions[0] = c.condition
		} else {
			c.condition.ID = "wall"
			in.Study.Conditions = append(in.Study.Conditions, c.condition)
		}
		_, files := generated(t, in)
		if got := patchEntries(t, files[velocityPath], string(c.condition.Patch)); got != c.velocity {
			t.Errorf("%s: U has %q, want %q", c.condition.Kind, got, c.velocity)
		}
		if got := patchEntries(t, files[pressurePath], string(c.condition.Patch)); got != c.pressure {
			t.Errorf("%s: p has %q, want %q", c.condition.Kind, got, c.pressure)
		}
	}
}

// The mesh has no patch for a face outside the fluid, and the solver ignores the
// entry then.
func TestEachFaceWithoutAConditionIsAWall(t *testing.T) {
	_, files := generated(t, flowtest.PipeInput())
	for _, patch := range []string{"F0001", "F0002", "F0003", "F0004"} {
		if got := patchEntries(t, files[velocityPath], patch); got != "type noSlip;" {
			t.Errorf("%s: U has %q", patch, got)
		}
		if got := patchEntries(t, files[pressurePath], patch); got != "type zeroGradient;" {
			t.Errorf("%s: p has %q", patch, got)
		}
	}
	wantText(t, files[velocityPath], "class volVectorField;", "dimensions [0 1 -1 0 0 0 0];")
	wantText(t, files[pressurePath], "class volScalarField;", "dimensions [0 2 -2 0 0 0 0];")
}

func TestMovingWallUsesOnlyTheDirection(t *testing.T) {
	for _, length := range []float64{1e-300, 1, 1e300} {
		in := flowtest.PipeInput()
		in.Study.Conditions = append(in.Study.Conditions, study.Condition{ID: "belt", Kind: study.ConditionMovingWall,
			Patch: "F0001", Value: study.Quantity{Value: 5, Unit: "m/s"}, Direction: [3]float64{-length, 0, 0}})
		_, files := generated(t, in)
		if got, want := patchEntries(t, files[velocityPath], "F0001"), "type fixedValue; value uniform (-5 0 0);"; got != want {
			t.Errorf("length %g: U has %q, want %q", length, got, want)
		}
	}
}

// A negative speed is a motion against the direction, and a wall that stands is a wall
// without slip.
func TestMovingWallSpeedsOfZeroAndBelow(t *testing.T) {
	for speed, want := range map[float64]string{0: "(0 0 0)", -5: "(-5 0 0)"} {
		in := flowtest.PipeInput()
		in.Study.Conditions = append(in.Study.Conditions, study.Condition{ID: "belt", Kind: study.ConditionMovingWall,
			Patch: "F0001", Value: study.Quantity{Value: speed, Unit: "m/s"}, Direction: [3]float64{1, 0, 0}})
		_, files := generated(t, in)
		if got := patchEntries(t, files[velocityPath], "F0001"); got != "type fixedValue; value uniform "+want+";" {
			t.Errorf("speed %g: U has %q, want the value %s", speed, got, want)
		}
	}
}

func setPressure(in *casegen.Input, index int, kind study.ConditionKind, value float64, unit string) {
	in.Study.Conditions[index].Kind, in.Study.Conditions[index].Value = kind, study.Quantity{Value: value, Unit: unit}
}

// The solver cannot see a drop of 0.1 Pa beside an outlet at 2 bar: with absolute
// pressures the residuals of such a pipe stopped at 4e-6 (OpenFOAM v2512).
func TestPressuresAreRelativeToTheReference(t *testing.T) {
	const outlet, inlet = study.ConditionPressureOutlet, study.ConditionTotalPressureInlet
	kinematic := func(pa float64) string { return strconv.FormatFloat(pa/998.2, 'g', -1, 64) }
	for name, c := range map[string]struct {
		change                   func(*casegen.Input)
		reference, first, second string
	}{
		"outlet at 2 bar": {func(in *casegen.Input) { setPressure(in, 1, outlet, 2, "bar") },
			"200000", "type zeroGradient;", "type fixedValue; value uniform 0;"},
		"two outlets": {func(in *casegen.Input) {
			setPressure(in, 0, outlet, 2, "bar")
			setPressure(in, 1, outlet, 199998, "Pa")
		},
			"200000", "type fixedValue; value uniform 0;", "type fixedValue; value uniform " + kinematic(-2) + ";"},
		"small drop at a high pressure": {func(in *casegen.Input) {
			setPressure(in, 0, inlet, 200000.1, "Pa")
			setPressure(in, 1, outlet, 200000, "Pa")
		},
			"200000", "type totalPressure; p0 uniform " + kinematic(0.1) + ";", "type fixedValue; value uniform 0;"},
		"only total pressures": {func(in *casegen.Input) { setPressure(in, 0, inlet, 200001, "Pa"); setPressure(in, 1, inlet, 2, "bar") },
			"200001", "type totalPressure; p0 uniform 0;", "type totalPressure; p0 uniform " + kinematic(-1) + ";"},
	} {
		t.Run(name, func(t *testing.T) {
			in := flowtest.PipeInput()
			c.change(&in)
			_, files := generated(t, in)
			field := files[pressurePath]
			wantText(t, field, "// Reference pressure: "+c.reference+" Pa\n", "internalField uniform 0;")
			if first, second := patchEntries(t, field, "L0001"), patchEntries(t, field, "L0002"); first != c.first || second != c.second {
				t.Errorf("got %q and %q, want %q and %q", first, second, c.first, c.second)
			}
		})
	}
}

// withoutReference removes the only line that can be different.
func withoutReference(field string) string {
	lines := strings.Split(field, "\n")
	return strings.Join(slices.DeleteFunc(lines, func(line string) bool { return strings.HasPrefix(line, "// Reference pressure:") }), "\n")
}

func TestMovedPressuresGiveTheSameCase(t *testing.T) {
	filesAt := func(moved float64) map[string]string {
		in := flowtest.PipeInput()
		setPressure(&in, 0, study.ConditionTotalPressureInlet, moved+0.1, "Pa")
		setPressure(&in, 1, study.ConditionPressureOutlet, moved, "Pa")
		_, files := generated(t, in)
		return files
	}
	want := filesAt(0)
	for _, moved := range []float64{0.7, 101325, 2e5, -5e4} {
		got := filesAt(moved)
		if got[pressurePath] == want[pressurePath] {
			t.Errorf("moved by %g Pa: %s does not tell the reference pressure", moved, pressurePath)
		}
		for path := range want {
			if withoutReference(got[path]) != withoutReference(want[path]) {
				t.Errorf("moved by %g Pa: %s is different:\n%s", moved, path, got[path])
			}
		}
	}
}

func TestMassFlowInletDictionary(t *testing.T) {
	in := flowtest.PipeInput()
	in.Study.Conditions[0] = study.Condition{
		ID: "inlet", Kind: study.ConditionMassFlowInlet, Patch: "L0001",
		Value: study.Quantity{Value: 1, Unit: "g/s"},
	}
	_, files := generated(t, in)
	wantU := "type flowRateInletVelocity; massFlowRate 0.001; rhoInlet 998.2; value uniform (0 0 0);"
	if got := patchEntries(t, files[velocityPath], "L0001"); got != wantU {
		t.Errorf("U has %q, want %q", got, wantU)
	}
	if got := patchEntries(t, files[pressurePath], "L0001"); got != "type zeroGradient;" {
		t.Errorf("p has %q, want zeroGradient", got)
	}
}

func TestFlowRateOutletDictionary(t *testing.T) {
	in := flowtest.PipeInput()
	in.Study.Conditions[0] = study.Condition{
		ID: "inlet", Kind: study.ConditionTotalPressureInlet, Patch: "L0001",
		Value: study.Quantity{Value: 100, Unit: "Pa"},
	}
	in.Study.Conditions[1] = study.Condition{
		ID: "outlet", Kind: study.ConditionFlowRateOutlet, Patch: "L0002",
		Value: study.Quantity{Value: 1e-7, Unit: "m3/s"},
	}
	made, files := generated(t, in)
	if made.ReferencePressurePa != 100 {
		t.Errorf("reference pressure is %g, want 100 Pa from totalPressureInlet", made.ReferencePressurePa)
	}
	wantU := "type flowRateOutletVelocity; volumetricFlowRate 1e-07; value uniform (0 0 0);"
	if got := patchEntries(t, files[velocityPath], "L0002"); got != wantU {
		t.Errorf("U has %q, want %q", got, wantU)
	}
	if got := patchEntries(t, files[pressurePath], "L0002"); got != "type zeroGradient;" {
		t.Errorf("p has %q, want zeroGradient", got)
	}
	if got := patchEntries(t, files[pressurePath], "L0001"); got != "type totalPressure; p0 uniform 0;" {
		t.Errorf("inlet p has %q, want relative totalPressure 0", got)
	}
}

func TestMassFlowOutletUsesRhoOutlet(t *testing.T) {
	in := flowtest.PipeInput()
	in.Study.Conditions[0] = study.Condition{
		ID: "inlet", Kind: study.ConditionTotalPressureInlet, Patch: "L0001",
		Value: study.Quantity{Value: 0, Unit: "Pa"},
	}
	in.Study.Conditions[1] = study.Condition{
		ID: "outlet", Kind: study.ConditionMassFlowOutlet, Patch: "L0002",
		Value: study.Quantity{Value: 0.5, Unit: "g/s"},
	}
	_, files := generated(t, in)
	gotU := patchEntries(t, files[velocityPath], "L0002")
	wantU := "type flowRateOutletVelocity; massFlowRate 0.0005; rhoOutlet 998.2; value uniform (0 0 0);"
	if gotU != wantU {
		t.Errorf("U has %q, want %q", gotU, wantU)
	}
	if strings.Contains(gotU, "rhoInlet") {
		t.Errorf("U must use rhoOutlet, not rhoInlet: %q", gotU)
	}
	if got := patchEntries(t, files[pressurePath], "L0002"); got != "type zeroGradient;" {
		t.Errorf("p has %q, want zeroGradient", got)
	}
}

func TestRotatingWallDictionary(t *testing.T) {
	in := flowtest.PipeInput()
	negZero := math.Copysign(0, -1)
	in.Study.Conditions = append(in.Study.Conditions, study.Condition{
		ID: "spin", Kind: study.ConditionRotatingWall, Patch: "F0001",
		Value:     study.Quantity{Value: 60 / (2 * math.Pi), Unit: "rpm"},
		Origin:    [3]float64{negZero, 0.01, 0},
		Direction: [3]float64{2, 0, 0},
	})
	_, files := generated(t, in)
	wantU := "type rotatingWallVelocity; origin (0 0.01 0); axis (1 0 0); omega 1;"
	if got := patchEntries(t, files[velocityPath], "F0001"); got != wantU {
		t.Errorf("U has %q, want %q", got, wantU)
	}
	if got := patchEntries(t, files[pressurePath], "F0001"); got != "type zeroGradient;" {
		t.Errorf("p has %q, want zeroGradient", got)
	}
}
