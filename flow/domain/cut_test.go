// SPDX-License-Identifier: GPL-3.0-or-later

package domain_test

import (
	"testing"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/study"
)

// squareLid is an opening of 4 x 4 in the plane x = 0.
func squareLid() domain.Region {
	a, b, c, d := domain.Point{0, -2, -2}, domain.Point{0, 2, -2}, domain.Point{0, 2, 2}, domain.Point{0, -2, 2}
	return domain.Region{Patch: "L0001", Triangles: [][3]domain.Point{{a, b, c}, {a, c, d}}}
}

// sheet is a face with one rectangle in the plane z = 0.5, with y from 0 to 1.
func sheet(patch study.PatchID, fromX, toX float64) domain.Region {
	a, b, c, d := domain.Point{fromX, 0, 0.5}, domain.Point{toX, 0, 0.5}, domain.Point{toX, 1, 0.5}, domain.Point{fromX, 1, 0.5}
	return domain.Region{Patch: patch, Triangles: [][3]domain.Point{{a, b, c}, {a, c, d}}}
}

func TestFaceThatGoesThroughAnOpeningIsCut(t *testing.T) {
	lid := squareLid()
	wall := domain.Region{Patch: "F0002", Triangles: [][3]domain.Point{{{0, -2, -2}, {0, 2, -2}, {9, -2, -2}}}}
	for _, c := range []struct {
		name string
		face domain.Region
		want bool
	}{
		{"through the opening", sheet("F0001", -3, 5), true},
		{"behind the opening", sheet("F0001", 1, 5), false},
		{"before the opening", sheet("F0001", -5, -1), false},
		{"wall that ends at the opening", wall, false},
	} {
		regions := []domain.Region{c.face, lid}
		if got := c.face.IsCut(regions); got != c.want {
			t.Errorf("%s: the face is cut: %t, want %t", c.name, got, c.want)
		}
		if got := lid.IsCut(regions); got != c.want {
			t.Errorf("%s: the opening is cut: %t, want %t", c.name, got, c.want)
		}
	}
}

func TestNoRegionOfAPipeIsCut(t *testing.T) {
	for _, snap := range []domain.Snapshot{
		flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64),
		flowtest.ElbowSnapshot(0.010, 0.014, 0.015, 0.040, 64),
		flowtest.DividedPipeSnapshot(0.010, 0.014, 0.100, 4, 5),
	} {
		surface := mustAssemble(t, flowtest.PipeStudy(snap), snap)
		for _, region := range surface.Regions {
			if region.IsCut(surface.Regions) {
				t.Errorf("%s: the region %s is cut, want it complete on one side", snap.BodyKey, region.Patch)
			}
		}
	}
}
