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
		"type inletOutlet; inletValue uniform (0 0 0); value uniform (0 0 0);", "type fixedValue; value uniform 2;",
	},
	{
		study.Condition{Kind: study.ConditionSlipWall, Patch: "F0001"},
		"type slip;", "type slip;",
	},
	{
		study.Condition{Kind: study.ConditionMovingWall, Patch: "F0001", Value: study.Quantity{Value: 5, Unit: "m/s"}, Direction: [3]float64{3, 0, 4}},
		"type fixedValue; value uniform (3 0 4);", "type zeroGradient;",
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
			Patch: "F0001", Value: study.Quantity{Value: 5, Unit: "m/s"}, Direction: [3]float64{0, -length, 0}})
		_, files := generated(t, in)
		if got, want := patchEntries(t, files[velocityPath], "F0001"), "type fixedValue; value uniform (0 -5 0);"; got != want {
			t.Errorf("length %g: U has %q, want %q", length, got, want)
		}
	}
}

// From 0, an outlet at 2 bar makes a very large false pressure in the first
// iterations.
func TestPressureStartsAtTheOutlet(t *testing.T) {
	in := flowtest.PipeInput()
	in.Study.Conditions[1].Value = study.Quantity{Value: 1996.4, Unit: "Pa"}
	_, files := generated(t, in)
	wantText(t, files[pressurePath], "internalField uniform 2;")
	wantText(t, files[velocityPath], "internalField uniform (0 0 0);")
}
