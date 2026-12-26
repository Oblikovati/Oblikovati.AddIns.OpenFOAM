// SPDX-License-Identifier: GPL-3.0-or-later

//go:build solvers

package solvertest

import (
	"path/filepath"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

func patchFaceCount(t *testing.T, caseFolder, patch string) int {
	t.Helper()
	boundary := filepath.Join(caseFolder, "constant", "polyMesh", "boundary")
	patches, err := pipeline.PatchCounts(strings.NewReader(readText(t, boundary)))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range patches {
		if p.Name == patch {
			return p.Faces
		}
	}
	t.Fatalf("patch %q not found in %s (%+v)", patch, boundary, patches)
	return 0
}

func TestLocalMeshRefinesSelectedFace(t *testing.T) {
	base := usualPipe(t, defaultCells)
	refinedCase := pipeCase("pipe-local-bore", defaultCells, usualFacets, 1)
	refinedCase.study.Mesh.LocalSizes = []study.LocalMeshSize{
		{ID: "M1", Name: "Fine bore", Patches: []study.PatchID{"F0001"}, Level: 2},
	}
	refined := refinedCase.run(t)
	refined.mustBe(t, pipeline.Complete)
	if !refined.report.Mesh.OK {
		t.Fatalf("refined mesh failed checkMesh: %+v", refined.report.Mesh)
	}
	baseFaces := patchFaceCount(t, base.folder, "F0001")
	refinedFaces := patchFaceCount(t, refined.folder, "F0001")
	t.Logf("cells: base=%d refined=%d; F0001 faces: base=%d refined=%d",
		base.report.Mesh.Cells, refined.report.Mesh.Cells, baseFaces, refinedFaces)
	if refined.report.Mesh.Cells <= base.report.Mesh.Cells {
		t.Errorf("refined cells %d not strictly greater than base %d", refined.report.Mesh.Cells, base.report.Mesh.Cells)
	}
	if refinedFaces <= baseFaces {
		t.Errorf("refined F0001 faces %d not strictly greater than base %d", refinedFaces, baseFaces)
	}
	got := refined.pipeValues(t, 0.100)
	checkNear(t, "pressure drop in Pa", got.dropPa, wantDropPa, accuracy)
	checkNear(t, "center velocity in m/s", got.centerMS, wantCenterMS, accuracy)
}
