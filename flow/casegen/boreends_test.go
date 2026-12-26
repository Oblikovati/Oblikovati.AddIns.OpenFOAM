// SPDX-License-Identifier: GPL-3.0-or-later

package casegen_test

import (
	"math"
	"slices"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/study"
)

// A pipe with divided end faces has its openings at the two ends of the bore, and one of them
// is loop 0. The case must be that of the usual pipe: only the patches of the end faces differ.
func TestEndsOfTheBoreGiveTheCaseOfThePipe(t *testing.T) {
	snap := flowtest.Halved(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64), "end-0", "end-1")
	divided, err := casegen.NewInput(flowtest.BoreStudy(snap), snap, 4)
	if err != nil {
		t.Fatal(err)
	}
	usual := flowtest.PipeInput()
	if !isNear(divided.Seeds.Outside, usual.Seeds.Outside) || !isNear(divided.Seeds.Inside, usual.Seeds.Inside) {
		t.Errorf("got the seeds %v, want %v", divided.Seeds, usual.Seeds)
	}
	got, gotFiles := generated(t, divided)
	want, wantFiles := generated(t, usual)
	for _, path := range []string{controlPath, solutionPath, "constant/transportProperties"} {
		if gotFiles[path] != wantFiles[path] {
			t.Errorf("%s is different from that of the usual pipe", path)
		}
	}
	for _, id := range []study.PatchID{"L0001", "L0002"} {
		if g, w := got.Openings.DiameterM[id], want.Openings.DiameterM[id]; math.Abs(g-w) > 1e-9 {
			t.Errorf("%s: got the diameter %g m, want %g", id, g, w)
		}
		if g, w := cornersOf(divided, id), cornersOf(usual, id); !slices.Equal(g, w) {
			t.Errorf("%s: got %d corners that are different from the %d of the usual pipe", id, len(g), len(w))
		}
	}
	for _, place := range []string{"0/U/boundaryField/L0001", "0/p/boundaryField/L0002", "0/U/boundaryField/F0001"} {
		if got.Sources[place] != want.Sources[place] {
			t.Errorf("%s: got the source %v, want %v", place, got.Sources[place], want.Sources[place])
		}
	}
}

func isNear(a, b domain.Point) bool {
	return math.Hypot(math.Hypot(a[0]-b[0], a[1]-b[1]), a[2]-b[2]) < 1e-9
}

// cornersOf gives each corner of the lid one time, in a fixed order.
func cornersOf(in casegen.Input, id study.PatchID) []domain.Point {
	i := slices.IndexFunc(in.Surface.Regions, func(r domain.Region) bool { return r.Patch == id })
	var corners []domain.Point
	for _, triangle := range in.Surface.Regions[i].Triangles {
		corners = append(corners, triangle[:]...)
	}
	slices.SortFunc(corners, func(a, b domain.Point) int { return slices.Compare(a[:], b[:]) })
	return slices.Compact(corners)
}
