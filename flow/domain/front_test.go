// SPDX-License-Identifier: GPL-3.0-or-later

package domain_test

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"testing"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/study"
)

// surfaceCellM is a usual size for an opening of 10 mm.
const surfaceCellM = 0.0008

// withAllOpenings is a study with each opening that a click on one of the faces can give, one
// time. at has the place of each opening along x and its diameter, in mm.
func withAllOpenings(t *testing.T, snap domain.Snapshot) (s study.Study, at map[study.PatchID]string) {
	t.Helper()
	s, at = study.New("S1", "All"), map[study.PatchID]string{}
	known := map[string]bool{}
	for _, f := range snap.Faces {
		s.BindFace(f.Key)
		for _, c := range mustCandidates(t, snap, f.Key, study.DomainInternal) {
			center, _ := domain.LidAxis(c.Lid)
			place := fmt.Sprintf("%.0f mm at %.0f", 1000*c.DiameterM, math.Abs(1000*center[0]))
			if !known[place] {
				at[s.AddOpening(c.Opening.FaceKey, c.Opening.Loop)] = place
			}
			known[place] = true
		}
	}
	return s, at
}

// counterbored has a port of 10 mm in a counterbore of 20 mm at x = 0.
func counterbored(depthMM float64) domain.Snapshot {
	return flowtest.TurnedSnapshot(32, turned("floor", depthMM, 10, depthMM, 20), turned("wall", depthMM, 20, 0, 20), turned("end-0", 0, 20, 0, 24),
		turned("outer", 0, 24, 100, 24), turned("end-1", 100, 24, 100, 10), turned("bore", 100, 10, depthMM, 10))
}

func countersunk() domain.Snapshot {
	return flowtest.TurnedSnapshot(32, turned("sink", 1, 10, 0, 20), turned("end-0", 0, 20, 0, 24), turned("outer", 0, 24, 100, 24),
		turned("end-1", 100, 24, 100, 10), turned("bore", 100, 10, 1, 10))
}

// frontPart is a part with its openings, and those that look into the part.
type frontPart struct {
	snap            domain.Snapshot
	openings, found []string
}

// frontParts is the corpus of the final review of plan 2a, and a part with an inner side.
func frontParts() map[string]frontPart {
	return map[string]frontPart{
		"pipe":        {flowtest.PipeSnapshot(0.010, 0.014, 0.100, 32), []string{"10 mm at 0", "10 mm at 100"}, nil},
		"elbow":       {flowtest.ElbowSnapshot(0.010, 0.014, 0.020, 0.030, 32), nil, nil},
		"stepped":     {flowtest.SteppedSnapshot(32), []string{"10 mm at 0", "10 mm at 60", "20 mm at 100"}, []string{"10 mm at 60"}},
		"counterbore": {counterbored(5), []string{"10 mm at 100", "10 mm at 5", "20 mm at 0"}, []string{"10 mm at 5"}},
		"countersink": {countersunk(), []string{"10 mm at 1", "10 mm at 100", "20 mm at 0"}, nil},
		"angle":       {flowtest.AngleSnapshot(), []string{"10 mm at 0", "10 mm at 10"}, []string{"10 mm at 10"}},
	}
}

func TestOpeningWithThePartInFront(t *testing.T) {
	for name, c := range frontParts() {
		t.Run(name, func(t *testing.T) {
			s, at := withAllOpenings(t, c.snap)
			if got := slices.Sorted(maps.Values(at)); c.openings != nil && !slices.Equal(got, c.openings) {
				t.Fatalf("got the openings %q, want %q", got, c.openings)
			}
			var found []string
			for _, f := range domain.CheckFronts(domain.RoomsInFront(s, c.snap), surfaceCellM) {
				if f.Code != domain.CodeFrontInPart || f.Message == "" {
					t.Errorf("got the finding %+v, want the code %s with a message", f, domain.CodeFrontInPart)
				}
				found = append(found, at[study.PatchID(f.Target)])
			}
			if !slices.Equal(found, c.found) {
				t.Errorf("got the part in front of %q, want %q", found, c.found)
			}
		})
	}
}

// The direction of a part in space changes nothing in it. The box of the part along the axes has
// space in front of each real end when the part is not parallel to them.
func TestTiltedPartHasTheSameFronts(t *testing.T) {
	axes := []domain.Point{{0, 0, 1}, {0, 1, 0}, {1, 1, 1}, {-1, 2, 3}}
	for name, c := range frontParts() {
		t.Run(name, func(t *testing.T) {
			s, _ := withAllOpenings(t, c.snap)
			want := domain.RoomsInFront(s, c.snap)
			for _, axis := range axes {
				for _, degrees := range []float64{5, 12, 30, 45, 60, 90} {
					if got := domain.RoomsInFront(s, flowtest.Tilted(c.snap, axis, degrees)); !maps.EqualFunc(got, want, isSameLength) {
						t.Errorf("%g degrees around %v: got the rooms %v, want %v", degrees, axis, got, want)
					}
				}
			}
		})
	}
}

func isSameLength(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// The mesh has no cell in a gap that is smaller than one, so there is no flow to miss.
func TestSpaceInFrontNeedsRoomForACell(t *testing.T) {
	s, _ := withAllOpenings(t, counterbored(5))
	rooms := domain.RoomsInFront(s, counterbored(5))
	for cellM, want := range map[float64]int{0.0008: 1, 0.0049: 1, 0.0051: 0, math.Inf(1): 0, 0: 0, math.NaN(): 0} {
		if got := domain.CheckFronts(rooms, cellM); len(got) != want {
			t.Errorf("cells of %g m: got %v, want %d findings", cellM, got, want)
		}
	}
}

func TestFrontOfAnOpeningThatIsNotKnown(t *testing.T) {
	snap := flowtest.SteppedSnapshot(32)
	s, _ := withAllOpenings(t, snap)
	s.Openings = append(s.Openings, study.Opening{Patch: "L0009", FaceKey: "gone", Loop: 1})
	if got := domain.RoomsInFront(s, snap); len(got) != 1 {
		t.Errorf("got the rooms %v, want only that of the step", got)
	}
	s.Domain = study.DomainFluidBody
	if got := domain.RoomsInFront(s, snap); len(got) != 0 {
		t.Errorf("got the rooms %v for a body that is the fluid, want none", got)
	}
	s.Domain = study.DomainInternal
	snap.Faces[1].Triangles = [][3]int{{0, 1, 999}}
	if got := domain.RoomsInFront(s, snap); len(got) != 0 {
		t.Errorf("got the rooms %v with a damaged face, want no proof", got)
	}
}

func TestFindingsOfTheFrontsHaveAnOrder(t *testing.T) {
	rooms := map[study.PatchID]float64{"L0003": 1, "L0001": 1, "L0002": 1}
	for range 20 {
		var targets []string
		for _, f := range domain.CheckFronts(rooms, 0.1) {
			targets = append(targets, f.Target)
		}
		if !slices.Equal(targets, []string{"L0001", "L0002", "L0003"}) {
			t.Fatalf("got the order %q, want that of the patch IDs", targets)
		}
	}
}

// The candidate has the room before it is an opening of the study.
func TestCandidateHasTheRoomInFront(t *testing.T) {
	snap := flowtest.SteppedSnapshot(32)
	found := mustCandidates(t, snap, "port", study.DomainInternal)
	expectPlaces(t, found, study.Opening{FaceKey: "end-0", Loop: 1}, study.Opening{FaceKey: "step", Loop: 1})
	if found[0].FrontRoomM != 0 || found[1].FrontRoomM < 0.0049 {
		t.Errorf("got the rooms %g m and %g m, want 0 and approximately 5 mm or more", found[0].FrontRoomM, found[1].FrontRoomM)
	}
}

// Two ends of equal size have the order of their places. The order of the faces and a rounding
// error in a size do not change it.
func TestEndsOfEqualSizeHaveTheOrderOfTheirPlaces(t *testing.T) {
	for segments := 8; segments <= 96; segments += 4 {
		snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, segments)
		for range 2 {
			slices.Reverse(snap.Faces)
			expectPlaces(t, mustCandidates(t, snap, "bore", study.DomainInternal), study.Opening{FaceKey: "end-0", Loop: 1}, study.Opening{FaceKey: "end-1", Loop: 1})
		}
	}
}
