// SPDX-License-Identifier: GPL-3.0-or-later

//go:build solvers

package solvertest

import (
	"fmt"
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
	faces      int
	worst      float64 // the largest difference of an area, as a part of it
	worstPatch string
	aboveLimit int // faces with a difference above areaLimit
}

// areaLimit is the permitted difference between a patch and its CAD face. The report
// has a warning above the same value. The areas of this test come from a reader of its
// own, so that a defect in the reader of the engine shows.
const areaLimit = 0.05

// fitOfBore compares each CAD face of the bore with its patch. A patch that got cells
// of its neighbour thus shows it, and the sum over all faces would hide it.
func fitOfBore(t *testing.T, run solved, snap domain.Snapshot) boreFit {
	t.Helper()
	areas := patchAreas(t, run.folder)
	fit := boreFit{}
	for i, face := range snap.Faces {
		if !strings.HasPrefix(face.Key, "bore") {
			continue
		}
		patch := string(run.study.Faces[i].Patch)
		if !(areas[patch] > 0) {
			t.Errorf("the mesh has no patch %s for the face %q", patch, face.Key)
		}
		fit.add(patch, math.Abs(off(areas[patch], domain.Area(face))))
	}
	t.Logf("%s: %d faces in the bore, largest difference of an area %.1f %% (%s), %d faces above %g %%",
		run.study.ID, fit.faces, 100*fit.worst, fit.worstPatch, fit.aboveLimit, 100*areaLimit)
	return fit
}

func (f *boreFit) add(patch string, fault float64) {
	f.faces++
	if fault > areaLimit {
		f.aboveLimit++
	}
	if fault > f.worst {
		f.worst, f.worstPatch = fault, patch
	}
}

// areaWarnings are the warnings of the report about the areas of patches.
func areaWarnings(t *testing.T, run solved) []string {
	t.Helper()
	var found []string
	for _, warning := range run.report.Warnings {
		t.Logf("%s: warning: %s", run.study.ID, warning)
		if strings.HasPrefix(warning, "patch area: ") {
			found = append(found, warning)
		}
	}
	return found
}

// rodCase has a rod of 3 mm in the pipe, which comes out of the outlet. The outlet cuts
// its side at the half length: 50 mm of 100 mm are at the fluid.
func rodCase() flowCase {
	c := pipeCase("rod", 24, usualFacets, 1)
	rod := flowtest.FluidCylinder(0.003, 0.100, 32)
	for _, face := range rod.Faces {
		for i, p := range face.Vertices {
			face.Vertices[i] = domain.Point{p[0] + 0.050, p[1], p[2] + 0.002}
		}
		face.Key = "rod-" + face.Key
		c.snap.Faces = append(c.snap.Faces, face)
		c.study.BindFace(face.Key)
	}
	return c
}

// TestRodThroughTheOutletIsNotCompared has two regions that are correct in the mesh and
// that have a different area in the CAD model: the side of the rod and the outlet. The
// report names them in one line, and it has no fault of an area.
func TestRodThroughTheOutletIsNotCompared(t *testing.T) {
	c := rodCase()
	run := c.run(t)
	run.mustBe(t, pipeline.Complete)
	areas := patchAreas(t, run.folder)
	for i, face := range c.snap.Faces {
		if strings.HasPrefix(face.Key, "rod-") {
			patch := string(run.study.Faces[i].Patch)
			t.Logf("%s %s: %.4g m2 in the mesh, %.4g m2 in the CAD model", patch, face.Key, areas[patch], domain.Area(face))
		}
	}
	t.Logf("outlet: %.4g m2 in the mesh, %.4g m2 without the rod", areas["L0002"], wantAreaM2)
	if side := areas["F0005"]; !(math.Abs(off(side, 0.5*domain.Area(c.snap.Faces[4]))) < areaLimit) {
		t.Errorf("the side of the rod has %g m2 in the mesh, want one half of its CAD face", side)
	}
	warnings := areaWarnings(t, run)
	if len(warnings) != 1 || !strings.Contains(warnings[0], "F0005") || !strings.Contains(warnings[0], "L0002") || !strings.Contains(warnings[0], "not compared") {
		t.Errorf("got the warnings %q, want one line that says that F0005 and L0002 were not compared", warnings)
	}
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
	if len(run.report.Warnings) > 0 {
		t.Errorf("got the warnings %q, want none", run.report.Warnings)
	}
	logCost(t, run)
	logCost(t, usualPipe(t, defaultCells))
}

// TestAThousandFacesHaveACost gives the numbers for ADR-0006. The same mesh with 1 and
// with 200 faces shows the part of the cost that comes from the faces. A face is 1.6 mm
// x 2 mm and has only 4 x 5 cells, so its area has no limit here. The report must tell
// the user which patches are wrong.
func TestAThousandFacesHaveACost(t *testing.T) {
	c := dividedCase("faces-1000", 20, 50, 24)
	run := c.run(t)
	run.mustBe(t, pipeline.Complete)
	checkAreaWarnings(t, areaWarnings(t, run), fitOfBore(t, run, c.snap))
	fewer := dividedCase("faces-200-fine", 10, 20, 24).run(t)
	for _, r := range []solved{run, fewer, usualPipe(t, 24)} {
		logCost(t, r)
	}
}

// checkAreaWarnings wants a line for the worst patch, and the number of all of them when
// there are more than the 10 that the report lists.
func checkAreaWarnings(t *testing.T, warnings []string, fit boreFit) {
	t.Helper()
	if fit.aboveLimit <= 10 {
		t.Fatalf("%d patches are above the limit, want more than 10 for this test", fit.aboveLimit)
	}
	if len(warnings) != 11 || !strings.Contains(warnings[0], fit.worstPatch) || !strings.Contains(warnings[10], fmt.Sprintf("%d patches", fit.aboveLimit)) {
		t.Errorf("got the warnings %q, want 10 patches with %s as the first, and the number %d", warnings, fit.worstPatch, fit.aboveLimit)
	}
}
