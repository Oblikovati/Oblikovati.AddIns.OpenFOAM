// SPDX-License-Identifier: GPL-3.0-or-later

//go:build solvers

package solvertest

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

// coarseCells keeps these tests short. They prove the entries of a condition, and the
// tests of the usual pipe prove the accuracy of the mesh.
const coarseCells = 8

// meanSpeedMS is the mean velocity of the usual pipe.
const meanSpeedMS = 0.002

// withWall adds a condition on the bore of a pipe case.
func (c flowCase) withWall(kind study.ConditionKind, speedMMS float64, direction [3]float64) flowCase {
	wall := study.Condition{ID: "bore", Kind: kind, Patch: c.study.Faces[0].Patch, Direction: direction}
	if kind == study.ConditionMovingWall {
		wall.Value = study.Quantity{Value: speedMMS, Unit: "mm/s"}
	}
	c.study.Conditions = append(c.study.Conditions, wall)
	return c
}

// TestVelocityInletGivesItsSpeedTimesTheArea has a uniform velocity normal to the
// opening, so the inflow is exactly the speed times the area of the patch in the mesh.
func TestVelocityInletGivesItsSpeedTimesTheArea(t *testing.T) {
	c := pipeCase("velocity-inlet", coarseCells, usualFacets, 1)
	c.study.Conditions[0].Kind, c.study.Conditions[0].Value = study.ConditionVelocityInlet, study.Quantity{Value: 1000 * meanSpeedMS, Unit: "mm/s"}
	run := c.run(t)
	run.mustBe(t, pipeline.Complete)
	want := meanSpeedMS * patchAreas(t, run.folder)["L0001"]
	checkNear(t, "inflow in m3/s", -run.value(t, "volumeFlow.L0001"), want, 1e-6)
	checkNear(t, "outflow in m3/s", run.value(t, "volumeFlow.L0002"), want, 0.005) // the limit of the mass balance
	checkPipeValues(t, run, wantDropPa, wantCenterMS)
}

func checkPipeValues(t *testing.T, run solved, dropPa, centerMS float64) {
	t.Helper()
	got := run.pipeValues(t, 0.100)
	checkNear(t, "pressure drop in Pa", got.dropPa, dropPa, accuracy)
	checkNear(t, "center velocity in m/s", got.centerMS, centerMS, accuracy)
}

// TestSlipWallHasNoFriction compares with the same pipe without slip. The fluid enters
// with one speed, and nothing changes it before the outlet: there is no pressure drop.
func TestSlipWallHasNoFriction(t *testing.T) {
	run := pipeCase("slip-wall", coarseCells, usualFacets, 1).withWall(study.ConditionSlipWall, 0, [3]float64{}).run(t)
	run.mustBe(t, pipeline.Complete)
	got := run.pipeValues(t, 0.100)
	t.Logf("pressure drop %.3g Pa between the sections, and %.3g Pa from the inlet to the outlet", got.dropPa, run.value(t, "pressureDrop"))
	if !(math.Abs(got.dropPa) <= 0.001*wantDropPa) {
		t.Errorf("the pressure drop is %g Pa, want less than 0.1 %% of the %g Pa with friction", got.dropPa, wantDropPa)
	}
	speed := run.value(t, "volumeFlow.L0002") / patchAreas(t, run.folder)["L0002"]
	checkNear(t, "largest velocity in m/s, compared with the mean velocity", got.maxMS, speed, 0.01)
}

// TestWallThatMovesAlongTheAxis has the flow of a pipe that is seen by a person who moves
// with 1 mm/s: only the difference of 1 mm/s between the mean velocity and the wall has
// friction. The pressure drop is thus one half, and the center has 1 + 2 x 1 mm/s.
//
// It has the default mesh. The bore of a coarse mesh is 2 % too small, so the flow of the
// inlet is 2 % faster there, and that is 4 % of the difference to the wall.
func TestWallThatMovesAlongTheAxis(t *testing.T) {
	run := pipeCase("moving-wall", defaultCells, usualFacets, 1).withWall(study.ConditionMovingWall, 1, [3]float64{1, 0, 0}).run(t)
	run.mustBe(t, pipeline.Complete)
	checkPipeValues(t, run, wantDropPa/2, 0.003)
}

// fluidBodyCase is the fluid of the usual pipe as a solid cylinder. Its end faces are the
// openings.
func fluidBodyCase(id string, cells int) flowCase {
	snap := flowtest.FluidCylinder(0.010, 0.100, usualFacets)
	s := flowtest.PipeStudy(snap)
	s.ID, s.Domain, s.Mesh.CellsAcrossOpening = id, study.DomainFluidBody, cells
	s.Faces, s.Openings[0].Loop, s.Openings[1].Loop = s.Faces[:1], 0, 0
	return flowCase{study: s, snap: snap, ranks: ranksUpTo(4)}
}

func TestFluidBodyIsTheSameFlow(t *testing.T) {
	run := fluidBodyCase("fluid-body", coarseCells).run(t)
	run.mustBe(t, pipeline.Complete)
	checkPipeValues(t, run, wantDropPa, wantCenterMS)
	if len(run.report.DryPatches) > 0 {
		t.Errorf("the faces %v are dry, want each face of the cylinder at the fluid", run.report.DryPatches)
	}
}

// TestDividedEndFacesAreTheSameFlow has the usual pipe with two CAD faces at each end. No face
// then has the hole, so the openings are the two ends of the bore.
func TestDividedEndFacesAreTheSameFlow(t *testing.T) {
	c := pipeCase("divided-ends", coarseCells, usualFacets, 1)
	c.snap = flowtest.Halved(c.snap, "end-0", "end-1")
	divided := flowtest.BoreStudy(c.snap)
	c.study.Faces, c.study.Openings = divided.Faces, divided.Openings
	run := c.run(t)
	run.mustBe(t, pipeline.Complete)
	checkPipeValues(t, run, wantDropPa, wantCenterMS)
	checkNear(t, "pressure drop from the inlet to the outlet in Pa, compared with the usual pipe",
		run.value(t, "pressureDrop"), usualPipe(t, coarseCells).value(t, "pressureDrop"), accuracy)
}

// TestReversedFlowIsFailed has the higher pressure at the outlet. The solver converges,
// and its flow is too low: the fluid that enters through the outlet has no speed there.
func TestReversedFlowIsFailed(t *testing.T) {
	c := pressureCase("reversed", 0.100, 0)
	c.study.Mesh.CellsAcrossOpening = coarseCells
	c.study.Conditions[1].Value = study.Quantity{Value: 1, Unit: "Pa"}
	run := c.run(t)
	run.mustBe(t, pipeline.Failed)
	t.Log(run.lastReason())
	for _, want := range []string{"flow.reversed", `opening L0001 (condition "inlet"`, `opening L0002 (condition "outlet"`} {
		if !strings.Contains(run.lastReason(), want) {
			t.Errorf("the reason %q does not have %q", run.lastReason(), want)
		}
	}
	if flow := run.value(t, "volumeFlow.L0001"); !(flow > 0) {
		t.Errorf("the flow of the inlet is %g m3/s, want one above 0, which leaves", flow)
	}
}

// TestWallThatMovesAcrossTheBoreStartsNothing is the case that was Complete with fluid
// that goes through the wall.
func TestWallThatMovesAcrossTheBoreStartsNothing(t *testing.T) {
	c := pipeCase("wall-across", coarseCells, usualFacets, 1).withWall(study.ConditionMovingWall, 1, [3]float64{0, 1, 0})
	witness := &witnessRunner{Runner: foamrun.NewRunner()}
	engine := pipeline.Engine{Runtime: testBench.runtime, Window: testBench.window, Runner: witness, Store: testBench.store}
	_, err := engine.Run(context.Background(), c.study, c.snap, c.ranks)
	var refusal pipeline.NotReadyError
	if !errors.As(err, &refusal) || !strings.Contains(err.Error(), "condition.notTangent (bore)") {
		t.Fatalf("got the error %v, want a refusal with condition.notTangent", err)
	}
	if len(witness.programs) > 0 {
		t.Errorf("got the programs %+v, want none", witness.programs)
	}
}

// TestLocalReverseFlowIsMeasured has its outlet 5 mm after a narrow bend with the Reynolds
// number 1900. The fluid leaves the inner side of the bend, and a vortex goes through the
// outlet. The flux of each face in the result file shows if the monitor is correct.
func TestLocalReverseFlowIsMeasured(t *testing.T) {
	snap := flowtest.ElbowSnapshot(0.010, 0.014, 0.0075, 0.005, usualFacets)
	s := flowtest.PipeStudy(snap)
	s.ID = "local-reverse"
	s.Conditions[0].Value.Value *= 1900.0 / 20
	run := flowCase{study: s, snap: snap, ranks: ranksUpTo(4)}.run(t)
	run.mustBe(t, pipeline.Complete)
	net, gross, reverse := 0.0, 0.0, 0.0
	for _, flux := range patchFluxes(t, run, "L0002") {
		net += flux
		gross += math.Abs(flux)
		reverse += max(0, -flux)
	}
	want := fmt.Sprintf("local reverse flow: %.3g m3/s goes through a part of the opening L0002", reverse)
	t.Logf("the faces have %.4g m3/s and a reverse part of %.3g m3/s, %.2g %%; warnings: %q", net, reverse, 100*reverse/gross, run.report.Warnings)
	if !slices.ContainsFunc(run.report.Warnings, func(w string) bool { return strings.HasPrefix(w, want) }) {
		t.Errorf("got the warnings %q, want one that starts with %q", run.report.Warnings, want)
	}
}

// patchFluxes reads the flux of each face of a patch from the last result.
func patchFluxes(t *testing.T, run solved, patch string) []float64 {
	t.Helper()
	path := filepath.Join(lastIteration(t, run.folder).folder, "phi")
	entry := regexp.MustCompile(`(?s)\n    ` + patch + `\n    \{.*?nonuniform List<scalar>\s*\d+\s*\((.*?)\)`).FindStringSubmatch(readText(t, path))
	if entry == nil {
		t.Fatalf("%s has no list for %s", path, patch)
	}
	var fluxes []float64
	for _, word := range strings.Fields(entry[1]) {
		flux, err := strconv.ParseFloat(word, 64)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		fluxes = append(fluxes, flux)
	}
	return fluxes
}
