// SPDX-License-Identifier: GPL-3.0-or-later

//go:build solvers

package solvertest

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/foamlog"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/pipeline"
)

var pointPattern = regexp.MustCompile(`\(([-0-9.e+]+) ([-0-9.e+]+) ([-0-9.e+]+)\)`)

// distortMeshPoint moves the mesh point nearest to targetM by shiftM in constant/polyMesh/points.
func distortMeshPoint(t *testing.T, caseFolder string, targetM, shiftM domain.Point) domain.Point {
	t.Helper()
	pointsPath := filepath.Join(caseFolder, "constant", "polyMesh", "points")
	raw, err := os.ReadFile(pointsPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	sep := strings.Index(text, "// * *")
	if sep < 0 {
		t.Fatalf("unexpected points file header in %s", pointsPath)
	}
	head, body := text[:sep], text[sep:]
	matches := pointPattern.FindAllStringSubmatch(body, -1)
	if len(matches) == 0 {
		t.Fatalf("no points found in %s", pointsPath)
	}
	bestIdx, bestDist2, bestPt := -1, math.Inf(1), domain.Point{}
	for i, m := range matches {
		p := parsePoint(t, m[1], m[2], m[3])
		d2 := dist2(p, targetM)
		if d2 < bestDist2 {
			bestIdx, bestDist2, bestPt = i, d2, p
		}
	}
	oldToken := matches[bestIdx][0]
	moved := domain.Point{bestPt[0] + shiftM[0], bestPt[1] + shiftM[1], bestPt[2] + shiftM[2]}
	newToken := fmt.Sprintf("(%.6g %.6g %.6g)", moved[0], moved[1], moved[2])
	if strings.Count(body, oldToken) != 1 {
		t.Fatalf("expected unique match for %s, got %d", oldToken, strings.Count(body, oldToken))
	}
	if err := os.WriteFile(pointsPath, []byte(head+strings.Replace(body, oldToken, newToken, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Logf("moved point %d from %v to %v m", bestIdx, bestPt, moved)
	return bestPt
}

func parsePoint(t *testing.T, xs, ys, zs string) domain.Point {
	t.Helper()
	x, errX := strconv.ParseFloat(xs, 64)
	y, errY := strconv.ParseFloat(ys, 64)
	z, errZ := strconv.ParseFloat(zs, 64)
	if errX != nil || errY != nil || errZ != nil {
		t.Fatalf("parse point (%s %s %s): %v %v %v", xs, ys, zs, errX, errY, errZ)
	}
	return domain.Point{x, y, z}
}

func dist2(a, b domain.Point) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return dx*dx + dy*dy + dz*dz
}

func removeSolvedTimeFolders(t *testing.T, caseFolder string) {
	t.Helper()
	entries, err := os.ReadDir(caseFolder)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "0" {
			continue
		}
		if v, err := strconv.ParseFloat(e.Name(), 64); err == nil && v > 0 {
			if err := os.RemoveAll(filepath.Join(caseFolder, e.Name())); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func runCheckMeshWriteSets(t *testing.T, caseFolder string) foamlog.MeshReport {
	t.Helper()
	spec, err := testBench.runtime.Process(foamrun.Request{
		RunName: "flow-bad-mesh-check", CaseDir: caseFolder,
		Program: casegen.CheckMesh.Program, Args: casegen.CheckMesh.Args, Ranks: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := testContext(t)
	defer cancel()
	logPath := filepath.Join(t.TempDir(), "log.checkMesh")
	witness := &witnessRunner{Runner: foamrun.NewRunner()}
	exit, err := witness.Run(ctx, spec, logPath, foamrun.StopLadder{KillAfter: cleanupReserve / 4})
	checkNothingStays(t, witness.programs)
	if err != nil || exit.Code != 0 {
		t.Fatalf("checkMesh ended with code %d (%v), want 0", exit.Code, err)
	}
	report, err := foamlog.ReadCheckMesh(strings.NewReader(readText(t, logPath)))
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func TestBadFacesAreAtTheirPlace(t *testing.T) {
	c := pipeCase("bad-mesh-view", defaultCells, usualFacets, 1)
	c.study.Stop.MaxIterations = 1
	run := c.run(t)
	if run.report.Mesh.Cells == 0 {
		t.Fatalf("expected a built mesh, got %+v", run.report.Mesh)
	}

	// Remove any solution folder (> 0) so MeshView must work without a solution.
	removeSolvedTimeFolders(t, run.folder)

	target := domain.Point{0.050, 0, 0}
	original := distortMeshPoint(t, run.folder, target, domain.Point{0.002, 0.0012, 0})
	meshReport := runCheckMeshWriteSets(t, run.folder)
	t.Logf("distorted checkMesh: OK=%v maxNonOrtho=%.3f avg=%.3f maxSkew=%.3f failed=%q",
		meshReport.OK, meshReport.MaxNonOrthogonalityDeg, meshReport.MeanNonOrthogonalityDeg,
		meshReport.MaxSkewness, meshReport.FailedChecks)
	if meshReport.OK || !(meshReport.MaxNonOrthogonalityDeg > 70) || !(meshReport.MaxSkewness > 0) {
		t.Fatalf("expected failed checkMesh with non-orthogonality > 70 and skewness > 0, got %+v", meshReport)
	}

	verifyBadFacesNear(t, filepath.Dir(run.folder), run.study.ID, original)
	verifyMeshViewWithoutSolution(t, run, target)
}

func verifyBadFacesNear(t *testing.T, storeRoot, studyID string, original domain.Point) {
	t.Helper()
	badSets, err := pipeline.FindBadFaces(storeRoot, studyID)
	if err != nil {
		t.Fatalf("FindBadFaces: %v", err)
	}
	idx := slices.IndexFunc(badSets, func(b pipeline.BadFaces) bool { return b.Set == "nonOrthoFaces" })
	if idx < 0 {
		t.Fatalf("got bad sets %+v, want nonOrthoFaces", badSets)
	}
	nonOrtho := badSets[idx].Shape
	if len(nonOrtho.Points) == 0 || len(nonOrtho.Triangles) == 0 {
		t.Fatalf("nonOrthoFaces has %d points and %d triangles, want faces", len(nonOrtho.Points), len(nonOrtho.Triangles))
	}
	minDist := math.Inf(1)
	for _, pt := range nonOrtho.Points {
		minDist = min(minDist, math.Sqrt(dist2(domain.Point(pt), original)))
	}
	t.Logf("nearest nonOrthoFaces point to %v m is %.3f mm away", original, minDist*1000)
	if minDist >= 0.003 {
		t.Errorf("nearest nonOrthoFaces point is %.3f mm away, want < 3 mm", minDist*1000)
	}
}

func verifyMeshViewWithoutSolution(t *testing.T, run solved, target domain.Point) {
	t.Helper()
	ctx, cancel := testContext(t)
	defer cancel()
	walls, err := run.engine.MeshView(ctx, run.study.ID, nil)
	if err != nil {
		t.Fatalf("MeshView walls without solution: %v", err)
	}
	if len(walls[casegen.MeshWalls].Edges) == 0 {
		t.Errorf("MeshView walls returned 0 edges")
	}
	sec := &casegen.PlaneSample{Name: "mid", Origin: target, Normal: domain.Point{0, 0, 1}}
	cut, err := run.engine.MeshView(ctx, run.study.ID, sec)
	if err != nil {
		t.Fatalf("MeshView section without solution: %v", err)
	}
	if len(cut["mid"].Edges) == 0 {
		t.Errorf("MeshView section returned 0 edges")
	}
	t.Logf("MeshView without solution: walls=%d edges, section=%d edges", len(walls[casegen.MeshWalls].Edges), len(cut["mid"].Edges))
}
