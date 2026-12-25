// SPDX-License-Identifier: GPL-3.0-or-later

//go:build solvers

package solvertest

import (
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/pipeline"
)

// The elbow has a bore of 10 mm, a bend with a radius of 15 mm at its center line,
// and two legs of 40 mm.
const (
	elbowBendM = 0.015
	elbowLegM  = 0.040
)

func elbowCase(id string) flowCase {
	snap := flowtest.ElbowSnapshot(0.010, 0.014, elbowBendM, elbowLegM, usualFacets)
	s := flowtest.PipeStudy(snap)
	s.ID = id
	return flowCase{study: s, snap: snap, ranks: ranksUpTo(4)}
}

// TestElbow proves the layers and the estimate of the cells on a wall that is curved in
// two directions and not parallel to the background mesh.
func TestElbow(t *testing.T) {
	c := elbowCase("elbow")
	run := c.run(t)
	run.mustBe(t, pipeline.Complete)
	for _, row := range run.report.Mesh.Layers {
		t.Logf("layers of %s: %d faces, %g of %g, %g %% of the thickness", row.Patch, row.Faces, row.Obtained, row.Requested, row.ThicknessPercent)
	}
	if len(run.report.Warnings) > 0 {
		t.Errorf("got the warnings %q, want none", run.report.Warnings)
	}
	checkCellEstimate(t, c, run)
	center := domain.Point{elbowLegM, elbowBendM, 0}
	bend := run.sample(t, casegen.SampleRequest{Planes: []casegen.PlaneSample{{Name: "bend", Origin: center, Normal: domain.Point{1, 1, 0}}}})["bend"]
	checkNear(t, "area of the section in the bend in m2", bend.Area(), wantAreaM2, 0.02)
	checkElbowDrop(t, run)
}

// checkElbowDrop compares with a straight pipe that is as long as the center line. The
// Dean number is 12, where a bend increases the friction by approximately 1 %.
func checkElbowDrop(t *testing.T, run solved) {
	t.Helper()
	straight := pipeCase("elbow-straight", defaultCells, usualFacets, 1)
	straight.snap = flowtest.PipeSnapshot(0.010, 0.014, 2*elbowLegM+math.Pi/2*elbowBendM, usualFacets)
	reference := straight.run(t)
	reference.mustBe(t, pipeline.Complete)
	checkNear(t, "pressure drop of the elbow in Pa, compared with the straight pipe", run.value(t, "pressureDrop"), reference.value(t, "pressureDrop"), accuracy)
}

var cellCount = regexp.MustCompile(`cells:(\d+)`)

// mostCells is the largest number of cells that the mesher had at one time.
func mostCells(t *testing.T, folder string) int {
	t.Helper()
	most := 0
	for _, found := range cellCount.FindAllStringSubmatch(readText(t, filepath.Join(folder, "log.snappyHexMesh")), -1) {
		cells, err := strconv.Atoi(found[1])
		if err != nil {
			t.Fatal(err)
		}
		most = max(most, cells)
	}
	return most
}

// checkCellEstimate compares the largest number of cells with the estimate that
// refuses a mesh, and gives the measured value for the constant BandCells of casegen.
// Without layers the estimate is the box and the band, so the difference between it and
// the box is the band of BandCells.
func checkCellEstimate(t *testing.T, c flowCase, run solved) {
	t.Helper()
	size := c.sizing(t)
	c.study.Mesh.Layers = 0
	withoutLayers := c.sizing(t)
	most, box := mostCells(t, run.folder), size.Counts[0]*size.Counts[1]*size.Counts[2]
	band := casegen.BandCells * float64(most-box) / float64(withoutLayers.EstimatedCells-box)
	t.Logf("cells: most %d, estimate %d, box %d, band %.2f", most, size.EstimatedCells, box, band)
	if most == 0 || most > size.EstimatedCells {
		t.Errorf("the mesher had %d cells, want 1 to the estimate of %d", most, size.EstimatedCells)
	}
}

func (c flowCase) sizing(t *testing.T) casegen.Sizing {
	t.Helper()
	in, err := casegen.NewInput(c.study, c.snap, c.ranks)
	if err != nil {
		t.Fatal(err)
	}
	made, err := casegen.Generate(in)
	if err != nil {
		t.Fatal(err)
	}
	size, err := casegen.Size(c.study, in.Surface, made.SurfaceCellM*float64(c.study.Mesh.CellsAcrossOpening))
	if err != nil {
		t.Fatal(err)
	}
	return size
}
