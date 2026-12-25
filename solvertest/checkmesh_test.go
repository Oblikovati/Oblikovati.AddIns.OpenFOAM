// SPDX-License-Identifier: GPL-3.0-or-later

//go:build solvers

package solvertest

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/foamlog"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/pipeline"
)

// allChecks runs checkMesh with its optional checks, which the pipeline does not use.
// It writes sets of cells into the case, so use a run that no other test reads.
func allChecks(t *testing.T, run solved) foamlog.MeshReport {
	t.Helper()
	spec, err := testBench.runtime.Process(foamrun.Request{RunName: "flow-all-checks", CaseDir: run.folder,
		Program: "checkMesh", Args: []string{"-allGeometry", "-allTopology"}, Ranks: 1})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := testContext(t)
	defer cancel()
	log := filepath.Join(t.TempDir(), "log.checkMesh")
	witness := &witnessRunner{Runner: foamrun.NewRunner()}
	exit, err := witness.Run(ctx, spec, log, foamrun.StopLadder{KillAfter: cleanupReserve / 4})
	checkNothingStays(t, witness.programs)
	if err != nil || exit.Code != 0 { // checkMesh also ends with 0 when a check fails
		t.Fatalf("checkMesh ended with the code %d (%v), want 0", exit.Code, err)
	}
	report, err := foamlog.ReadCheckMesh(strings.NewReader(readText(t, log)))
	if err != nil {
		t.Fatal(err)
	}
	return report
}

// TestOnlyConcaveCellsFailTheOptionalChecks shows where the one failure comes from. A
// cell beside a finer level has small faces on one side, and after the snap these are
// not in one plane. Without a change of level there is no such cell. The solver does
// not need convex cells: it uses the pyramids, weights, and angles of the faces, and
// these checks pass.
func TestOnlyConcaveCellsFailTheOptionalChecks(t *testing.T) {
	concave := func(check string) bool { return strings.HasPrefix(check, "***Concave cells (using face planes)") }
	for level, id := range []string{"checks-one-level", "checks-two-levels"} {
		c := pipeCase(id, defaultCells, usualFacets, 1)
		c.study.Mesh.SurfaceLevel = level
		run := c.run(t)
		run.mustBe(t, pipeline.Complete)
		failed := allChecks(t, run).FailedChecks
		t.Logf("surface level %d, %d cells: failed checks %q", level, run.report.Mesh.Cells, failed)
		if others := slices.DeleteFunc(slices.Clone(failed), concave); len(others) > 0 {
			t.Errorf("surface level %d: the checks %q fail, want at most the one for concave cells", level, others)
		}
		if level == 0 && len(failed) > 0 {
			t.Errorf("one cell size: the checks %q fail, want none", failed)
		}
	}
}
