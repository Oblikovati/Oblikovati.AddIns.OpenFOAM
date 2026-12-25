// SPDX-License-Identifier: GPL-3.0-or-later

package domain_test

import (
	"math"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/study"
)

func mustCandidates(t *testing.T, snap domain.Snapshot, faceKey string, kind study.DomainKind) []domain.Candidate {
	t.Helper()
	found, err := domain.OpeningsAt(snap, faceKey, kind)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// expectPlaces compares the faces and the loops, for example "end-0:1".
func expectPlaces(t *testing.T, found []domain.Candidate, want ...study.Opening) {
	t.Helper()
	if len(found) != len(want) {
		t.Fatalf("got the candidates %+v, want %+v", found, want)
	}
	for i, c := range found {
		if c.Opening.FaceKey != want[i].FaceKey || c.Opening.Loop != want[i].Loop {
			t.Errorf("candidate %d is loop %d of %q, want %+v", i, c.Opening.Loop, c.Opening.FaceKey, want[i])
		}
	}
}

func TestEndFaceOfAPipeHasItsBore(t *testing.T) {
	found := mustCandidates(t, flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64), "end-1", study.DomainInternal)
	expectPlaces(t, found, study.Opening{FaceKey: "end-1", Loop: 1})
	c := found[0]
	if c.Fault != nil || math.Abs(c.DiameterM-0.010) > 1e-4 || c.Opening.Witness == nil || c.Opening.Witness.Holes != 1 {
		t.Errorf("got the candidate %+v, want a bore of 10 mm with a witness", c)
	}
	center, outward := domain.LidAxis(c.Lid)
	if math.Abs(center[0]-0.100) > 1e-9 || math.Abs(outward[0]-1) > 1e-9 {
		t.Errorf("got the center %v and the direction %v, want x = 0.1 m and +x", center, outward)
	}
}

// The wall of a bore has the two ends as its loops. A lid on the wall itself would look into the
// fluid, and loop 0 of the wall is the wall. The end faces have the same two rims, and their
// lids look out of the fluid.
func TestWallOfABoreHasItsTwoEnds(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
	found := mustCandidates(t, snap, "bore", study.DomainInternal)
	if len(found) == 2 && found[0].Opening.FaceKey == "end-1" { // equal sizes have no order
		found[0], found[1] = found[1], found[0]
	}
	expectPlaces(t, found, study.Opening{FaceKey: "end-0", Loop: 1}, study.Opening{FaceKey: "end-1", Loop: 1})
	for i, want := range []float64{-1, 1} {
		if _, outward := domain.LidAxis(found[i].Lid); math.Abs(outward[0]-want) > 1e-9 {
			t.Errorf("the lid of %q looks to %v, want %v along x", found[i].Opening.FaceKey, outward, want)
		}
	}
}

// The rims of the outer wall are the outlines of the end faces, and no fluid goes through them.
func TestOuterWallHasNoOpening(t *testing.T) {
	expectPlaces(t, mustCandidates(t, flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64), "outer", study.DomainInternal))
	expectPlaces(t, mustCandidates(t, flowtest.FluidCylinder(0.010, 0.050, 16), "end-0", study.DomainInternal))
}

func TestLargestHoleIsTheFirst(t *testing.T) {
	snap := domain.Snapshot{BodyKey: "b", Faces: []domain.Face{flowtest.PlateWithHoles(1, 3, 2)}}
	found := mustCandidates(t, snap, "plate", study.DomainInternal)
	expectPlaces(t, found, study.Opening{FaceKey: "plate", Loop: 1}, study.Opening{FaceKey: "plate", Loop: 2}, study.Opening{FaceKey: "plate", Loop: 3})
	for i, want := range []float64{0.006, 0.004, 0.002} {
		if got := found[i].DiameterM; math.Abs(got-want) > 0.01*want {
			t.Errorf("candidate %d has the diameter %g m, want %g", i, got, want)
		}
	}
}

// Fluid that is a body has no hole to close: a hole in its face is where the fluid is not.
func TestFluidBodyOpensAtTheFaceItself(t *testing.T) {
	for faceKey, snap := range map[string]domain.Snapshot{
		"end-0": flowtest.FluidCylinder(0.010, 0.050, 16), "end-1": flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64),
	} {
		found := mustCandidates(t, snap, faceKey, study.DomainFluidBody)
		expectPlaces(t, found, study.Opening{FaceKey: faceKey})
		if found[0].Fault != nil || found[0].Opening.Witness == nil {
			t.Errorf("%s: got %+v, want a face without a fault", faceKey, found[0])
		}
	}
	side := mustCandidates(t, flowtest.FluidCylinder(0.010, 0.050, 16), "side", study.DomainFluidBody)
	if side[0].Fault == nil || !strings.Contains(side[0].Fault.Error(), "side") {
		t.Errorf("got the fault %v, want one: the side of a cylinder looks to all directions", side[0].Fault)
	}
}

func TestRimThatIsNotFlatHasTheTextOfTheLid(t *testing.T) {
	face := flowtest.Saddle()
	found := mustCandidates(t, domain.Snapshot{BodyKey: "b", Faces: []domain.Face{face}}, "saddle", study.DomainInternal)
	expectPlaces(t, found, study.Opening{FaceKey: "saddle", Loop: 1})
	_, want := domain.LidForLoop(face, 1)
	if got := found[0].Fault; want == nil || got == nil || got.Error() != want.Error() {
		t.Errorf("got the fault %v, want %v", got, want)
	}
}

func TestOpeningsOfAFaceThatIsNotThere(t *testing.T) {
	_, err := domain.OpeningsAt(flowtest.FluidCylinder(0.010, 0.050, 16), "end-9", study.DomainInternal)
	if err == nil || !strings.Contains(err.Error(), "end-9") {
		t.Errorf("got the error %v, want one with the wrong key", err)
	}
	broken := domain.Snapshot{Faces: []domain.Face{{Key: "a", Triangles: [][3]int{{0, 1, 2}}}}}
	if _, err := domain.OpeningsAt(broken, "a", study.DomainInternal); err == nil {
		t.Error("got no error for facets without vertices")
	}
}
