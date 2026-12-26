// SPDX-License-Identifier: GPL-3.0-or-later

//go:build solvers

package solvertest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/pipeline"
)

func TestContinueAfterStopAndRelaxationChange(t *testing.T) {
	for _, ranks := range []int{1, 2} {
		if ranks > 1 && ranksUpTo(ranks) < ranks {
			t.Skipf("fewer than %d cores available for parallel continue test", ranks)
		}
		t.Run(fmt.Sprintf("ranks-%d", ranks), func(t *testing.T) {
			verifyContinueOnRanks(t, ranks)
		})
	}
}

func verifyContinueOnRanks(t *testing.T, ranks int) {
	t.Helper()
	c := pipeCase(fmt.Sprintf("pipe-continue-%d", ranks), defaultCells, usualFacets, 1)
	c.ranks = ranks
	c.study.Stop.MaxIterations = 30
	first := c.run(t)
	first.mustBe(t, pipeline.NotConverged)
	if _, err := os.Stat(filepath.Join(first.folder, "30", "U")); err != nil {
		t.Fatalf("expected fields at 30/U after initial run: %v", err)
	}
	meshFile := filepath.Join(first.folder, "constant", "polyMesh", "points")
	beforeMesh, err := os.Stat(meshFile)
	if err != nil {
		t.Fatalf("stat %s: %v", meshFile, err)
	}
	checkContinueRefusesMeshChange(t, first, c, ranks)

	c.study.Stop.MaxIterations = 200
	c.study.Stop.VelocityRelaxation = 0.7
	cont := c.runWith(t, nil, func(ctx context.Context, e pipeline.Engine) (pipeline.Report, error) {
		return e.Continue(ctx, c.study, c.snap, ranks)
	})
	cont.mustBe(t, pipeline.Complete)
	checkContinuedRun(t, cont, meshFile, beforeMesh, ranks)
}

func checkContinueRefusesMeshChange(t *testing.T, first solved, c flowCase, ranks int) {
	t.Helper()
	refused := c
	refused.study.Stop.MaxIterations = 200
	refused.study.Mesh.CellsAcrossOpening = defaultCells + 4
	ctx, cancel := testContext(t)
	defer cancel()
	_, err := first.engine.Continue(ctx, refused.study, refused.snap, ranks)
	if err == nil {
		t.Fatal("Continue accepted a changed CellsAcrossOpening, want NotReadyError")
	}
	if _, ok := errors.AsType[pipeline.NotReadyError](err); !ok {
		t.Fatalf("Continue with changed mesh returned %T (%v), want NotReadyError", err, err)
	}
}

func checkContinuedRun(t *testing.T, cont solved, meshFile string, beforeMesh os.FileInfo, ranks int) {
	t.Helper()
	afterMesh, err := os.Stat(meshFile)
	if err != nil || !afterMesh.ModTime().Equal(beforeMesh.ModTime()) {
		t.Errorf("polyMesh/points mtime changed during Continue (err=%v)", err)
	}
	checkContinuePrograms(t, cont.programs, ranks)
	logText := readText(t, filepath.Join(cont.folder, pipeline.LogFile(casegen.SimpleFoam)))
	if !strings.Contains(logText, "Time = 31") {
		t.Errorf("simpleFoam log did not resume at Time = 31")
	}
	rows, err := pipeline.MonitorRows(cont.folder, casegen.PressureMonitor("L0001"), casegen.SurfaceValueFile)
	if err != nil || len(rows) <= 30 || rows[0].Time != 1 {
		t.Errorf("MonitorRows returned %d rows (err=%v), want joined history from iteration 1 past 30", len(rows), err)
	}
	got := cont.pipeValues(t, 0.100)
	checkNear(t, fmt.Sprintf("ranks-%d pressure drop in Pa", ranks), got.dropPa, wantDropPa, accuracy)
	checkNear(t, fmt.Sprintf("ranks-%d center velocity in m/s", ranks), got.centerMS, wantCenterMS, accuracy)
}

func checkContinuePrograms(t *testing.T, programs []programRun, ranks int) {
	t.Helper()
	var names []string
	for _, p := range programs {
		names = append(names, p.name)
	}
	for _, meshProg := range []string{"blockMesh", "snappyHexMesh", "checkMesh"} {
		if slices.Contains(names, meshProg) {
			t.Errorf("Continue unexpectedly ran %s (programs: %q)", meshProg, names)
		}
	}
	if ranks > 1 && !slices.Contains(names, "decomposePar") {
		t.Errorf("parallel Continue did not run decomposePar (programs: %q)", names)
	}
}
