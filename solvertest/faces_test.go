// SPDX-License-Identifier: GPL-3.0-or-later

//go:build solvers

package solvertest

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/pipeline"
)

// dividedCase is the usual pipe with around x along CAD faces in its bore.
func dividedCase(id string, around, along, cells int) flowCase {
	snap := flowtest.DividedPipeSnapshot(0.010, 0.014, 0.100, around, along)
	s := flowtest.PipeStudy(snap)
	s.ID, s.Mesh.CellsAcrossOpening = id, cells
	return flowCase{study: s, snap: snap, ranks: ranksUpTo(4)}
}

// boreFit tells how well the patches agree with the CAD faces of the bore.
type boreFit struct {
	worst      float64 // the largest difference of an area, as a part of it
	worstPatch string
	aboveLimit int // faces with a difference above areaLimit
}

// areaLimit is the permitted difference between a patch and its CAD face.
const areaLimit = 0.05

// fitOfBore compares each CAD face of the bore with its patch. A patch that got cells
// of its neighbour thus shows it, and the sum over all faces would hide it.
func fitOfBore(t *testing.T, run solved, snap domain.Snapshot) boreFit {
	t.Helper()
	areas := patchAreas(t, run.folder)
	faces, fit := 0, boreFit{}
	for i, face := range snap.Faces {
		if !strings.HasPrefix(face.Key, "bore") {
			continue
		}
		faces++
		patch := string(run.study.Faces[i].Patch)
		if !(areas[patch] > 0) {
			t.Errorf("the mesh has no patch %s for the face %q", patch, face.Key)
		}
		fault := math.Abs(off(areas[patch], domain.Area(face)))
		if fault > areaLimit {
			fit.aboveLimit++
		}
		if fault > fit.worst {
			fit.worst, fit.worstPatch = fault, patch
		}
	}
	t.Logf("%s: %d faces in the bore, largest difference of an area %.1f %% (%s), %d faces above %g %%, %d warnings about layers",
		run.study.ID, faces, 100*fit.worst, fit.worstPatch, fit.aboveLimit, 100*areaLimit, len(run.report.Warnings))
	return fit
}

func logCost(t *testing.T, run solved) {
	t.Helper()
	const megabyte = 1e6
	t.Logf("%s: mesh %.1f s, solve %.1f s in %d iterations, mesh files %.1f MB, complete case %.1f MB, largest number of cells %d", run.study.ID,
		run.stages[pipeline.StageMesh].Seconds(), run.stages[pipeline.StageSolve].Seconds(), lastIteration(t, run.folder).iteration,
		float64(folderBytes(t, filepath.Join(run.folder, "constant", "polyMesh")))/megabyte,
		float64(run.bytes)/megabyte, mostCells(t, run.folder))
}

func TestTwoHundredFacesKeepTheirArea(t *testing.T) {
	c := dividedCase("faces-200", 10, 20, defaultCells)
	run := c.run(t)
	run.mustBe(t, pipeline.Complete)
	if fit := fitOfBore(t, run, c.snap); fit.aboveLimit > 0 {
		t.Errorf("%d patches have a wrong area, want each within %g %% of its CAD face; the worst is %s with %.1f %%", fit.aboveLimit, 100*areaLimit, fit.worstPatch, 100*fit.worst)
	}
	logCost(t, run)
	logCost(t, usualPipe(t, defaultCells))
}

// TestAThousandFacesHaveACost gives the numbers for ADR-0006. The same mesh with 1 and
// with 200 faces shows the part of the cost that comes from the faces. A face is 1.6 mm
// x 2 mm and has only 4 x 5 cells, so its area has no limit here: a patch must exist.
func TestAThousandFacesHaveACost(t *testing.T) {
	c := dividedCase("faces-1000", 20, 50, 24)
	run := c.run(t)
	run.mustBe(t, pipeline.Complete)
	fitOfBore(t, run, c.snap)
	fewer := dividedCase("faces-200-fine", 10, 20, 24).run(t)
	for _, r := range []solved{run, fewer, usualPipe(t, 24)} {
		logCost(t, r)
	}
}
