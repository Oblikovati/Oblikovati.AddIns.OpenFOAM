// SPDX-License-Identifier: GPL-3.0-or-later

package domain_test

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/study"
)

// turned is a face through corners, each with its place along the axis and its diameter in mm.
func turned(key string, numbers ...float64) flowtest.TurnedFace {
	f := flowtest.TurnedFace{Key: key}
	for pair := range slices.Chunk(numbers, 2) {
		f.Corners = append(f.Corners, flowtest.ProfileCorner{AlongMM: pair[0], DiameterMM: pair[1]})
	}
	return f
}

const turnedLengthMM = 100

// turnedPipe has the two equal ends that corners gives, from the bore at x = 0 to the outer wall.
// The faces between them are "0:0", "0:1" ... at x = 0, and "1:0" ... at the other end.
func turnedPipe(corners ...float64) domain.Snapshot {
	n := len(corners)
	at := func(i int) (along, diameter float64) { return corners[2*i], corners[2*i+1] }
	firstX, firstD := at(0)
	lastX, lastD := at(n/2 - 1)
	faces := []flowtest.TurnedFace{
		turned("bore", turnedLengthMM-firstX, firstD, firstX, firstD),
		turned("outer", lastX, lastD, turnedLengthMM-lastX, lastD),
	}
	for i := range n/2 - 1 {
		x0, d0 := at(i)
		x1, d1 := at(i + 1)
		faces = append(faces, turned("0:"+strconv.Itoa(i), x0, d0, x1, d1), turned("1:"+strconv.Itoa(i), turnedLengthMM-x1, d1, turnedLengthMM-x0, d0))
	}
	return flowtest.TurnedSnapshot(32, faces...)
}

// endShapes are the shapes of the end of a pipe. rims are the diameters of the circles that are
// the end of a channel, and wallRims are those that stay when only the bore is not divided.
var endShapes = []struct {
	name           string
	corners        []float64
	rims, wallRims []float64
}{
	{"straight", []float64{0, 10, 0, 14}, []float64{10}, []float64{10}},
	{"chamfer inside", []float64{1, 10, 0, 12, 0, 16}, []float64{10, 12}, []float64{10}},
	{"chamfer outside", []float64{0, 10, 0, 14, 1, 16}, []float64{10}, []float64{10}},
	{"chamfers at both sides", []float64{1, 10, 0, 12, 0, 14, 1, 16}, []float64{10, 12}, []float64{10}},
	{"sharp chamfer outside", []float64{0, 10, 2, 14}, []float64{10}, []float64{10}},
	{"countersink to the outer wall", []float64{3, 10, 0, 16}, []float64{10, 16}, []float64{10}},
	{"flat countersink", []float64{1, 10, 0, 20, 0, 24}, []float64{10, 20}, []float64{10}},
	{"counterbore", []float64{5, 10, 5, 20, 0, 20, 0, 24}, []float64{10, 20}, []float64{10}},
	{"nozzle on the end", []float64{0, 10, 0, 12, 5, 12, 5, 20}, []float64{10}, []float64{10}},
}

// lidsOfAllClicks clicks each face. It gives the lids by the diameter of their circle in mm.
func lidsOfAllClicks(t *testing.T, snap domain.Snapshot) map[float64][]domain.Candidate {
	t.Helper()
	lids := map[float64][]domain.Candidate{}
	for _, f := range snap.Faces {
		for _, c := range mustCandidates(t, snap, f.Key, study.DomainInternal) {
			if c.Fault != nil {
				t.Fatalf("a click on %q: %v", f.Key, c.Fault)
			}
			diameter := math.Round(2000 * math.Hypot(c.Lid.Vertices[0][1], c.Lid.Vertices[0][2]))
			lids[diameter] = append(lids[diameter], c)
		}
	}
	return lids
}

// expectLidsLookOut also tells which circles have a lid, and at how many ends each of them is.
func expectLidsLookOut(t *testing.T, snap domain.Snapshot, rims []float64, wantEnds int) {
	t.Helper()
	lids := lidsOfAllClicks(t, snap)
	if len(lids) != len(rims) {
		t.Errorf("got lids on %d circles, want the diameters %v", len(lids), rims)
	}
	for _, rim := range rims {
		ends := map[float64]bool{}
		for _, c := range lids[rim] {
			center, outward := domain.LidAxis(c.Lid)
			want := math.Copysign(1, center[0]-turnedLengthMM/2000.0)
			ends[want] = true
			if math.Abs(outward[0]-want) > 1e-9 {
				t.Errorf("the lid of %q, loop %d, at x = %g m looks to %v, want %g along x", c.Opening.FaceKey, c.Opening.Loop, center[0], outward, want)
			}
		}
		if len(ends) != wantEnds {
			t.Errorf("got lids of %g mm at %d ends, want %d", rim, len(ends), wantEnds)
		}
	}
}

func TestLidsLookOutOfTheFluid(t *testing.T) {
	for _, shape := range endShapes {
		t.Run(shape.name, func(t *testing.T) {
			snap := turnedPipe(shape.corners...)
			expectLidsLookOut(t, snap, shape.rims, 2)
			var around []string
			for _, f := range snap.Faces {
				if f.Key != "bore" {
					around = append(around, f.Key)
				}
			}
			expectLidsLookOut(t, flowtest.Halved(snap, around...), shape.wallRims, 2)
			expectLidsLookOut(t, flowtest.Halved(snap, "bore"), shape.rims, 2)
		})
	}
}

// The cone near its small end has the same shape as a countersink, but the fluid is on the other
// side of the rim. Only the two sides of the rim together show this.
func TestLidsOfAConeLookOut(t *testing.T) {
	cone := func(firstMM, lastMM float64) domain.Snapshot {
		return flowtest.TurnedSnapshot(32, turned("bore", 100, lastMM, 0, firstMM), turned("outer", 0, 100, 100, 100),
			turned("end-0", 0, firstMM, 0, 100), turned("end-1", 100, 100, 100, lastMM))
	}
	for _, snap := range []domain.Snapshot{cone(10, 90), cone(90, 10)} {
		expectLidsLookOut(t, snap, []float64{10, 90}, 1)
		expectLidsLookOut(t, flowtest.Halved(snap, "end-0", "end-1"), []float64{10, 90}, 1)
	}
}

// A round edge has many facets. The first one makes a small angle with the end ring.
func TestLidOfARoundEntry(t *testing.T) {
	var corners []float64
	for i := range 9 {
		sine, cosine := math.Sincos(float64(i) / 8 * math.Pi / 2)
		corners = append(corners, 3-3*sine, 16-6*cosine)
	}
	round := turned("round", corners...)
	snap := flowtest.TurnedSnapshot(32, round, turned("end-0", 0, 16, 0, 20), turned("outer", 0, 20, 100, 20),
		turned("end-1", 100, 20, 100, 10), turned("bore", 100, 10, 3, 10))
	for _, divided := range []domain.Snapshot{snap, flowtest.Halved(snap, "end-0")} {
		found := mustCandidates(t, divided, "round", study.DomainInternal)
		if len(found) == 0 || math.Abs(found[0].DiameterM-0.016) > 2e-4 {
			t.Fatalf("got the candidates %+v, want the circle of 16 mm first", found)
		}
		if _, outward := domain.LidAxis(found[0].Lid); math.Abs(outward[0]+1) > 1e-9 {
			t.Errorf("the lid of %q looks to %v, want -x", found[0].Opening.FaceKey, outward)
		}
	}
}

func TestPartOfADividedRingGivesTheEndOfTheBore(t *testing.T) {
	snap := flowtest.Halved(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64), "end-0", "end-1")
	for _, part := range []string{"end-0-a", "end-0-b", "end-1-a", "end-1-b"} {
		found := mustCandidates(t, snap, part, study.DomainInternal)
		if len(found) != 1 || found[0].Opening.FaceKey != "bore" || found[0].Opening.Witness == nil || found[0].Opening.Witness.Holes != 1 {
			t.Fatalf("%s: got %+v, want one end of the bore", part, found)
		}
		center, _ := domain.LidAxis(found[0].Lid)
		if isLast := center[0] > 0.05; isLast != strings.HasPrefix(part, "end-1") {
			t.Errorf("%s: got the end at x = %g m, want the end that the part touches", part, center[0])
		}
	}
	if both := mustCandidates(t, snap, "bore", study.DomainInternal); len(both) != 2 {
		t.Errorf("got %d openings for a click in the bore, want its 2 ends", len(both))
	}
}

// No fluid goes out where a channel has a bottom, or where one part of it meets the next one.
func TestRimsInAPartAreNoOpenings(t *testing.T) {
	blind := flowtest.TurnedSnapshot(32, turned("end", 0, 10, 0, 20), turned("outer", 0, 20, 60, 20), turned("back", 60, 20, 60, 0),
		turned("tip", 43, 0, 40, 10), turned("deep", 40, 10, 20, 10), turned("bore", 20, 10, 0, 10))
	flat := flowtest.TurnedSnapshot(32, turned("end", 0, 10, 0, 20), turned("outer", 0, 20, 60, 20), turned("back", 60, 20, 60, 0),
		turned("tip", 40, 0, 40, 10), turned("bore", 40, 10, 0, 10))
	for _, snap := range []domain.Snapshot{blind, flat} {
		for face, want := range map[string]int{"tip": 0, "deep": 0, "bore": 1, "end": 1, "outer": 0, "back": 0} {
			if !slices.ContainsFunc(snap.Faces, func(f domain.Face) bool { return f.Key == face }) {
				continue
			}
			if got := len(mustCandidates(t, snap, face, study.DomainInternal)); got != want {
				t.Errorf("%s: got %d openings, want %d", face, got, want)
			}
		}
	}
}

func TestRimWithTwoDividedSidesHasNoPlace(t *testing.T) {
	snap := flowtest.Halved(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64), "end-0", "end-1", "bore")
	expectPlaces(t, mustCandidates(t, snap, "end-0-a", study.DomainInternal))
}

func TestLidForOpeningNamesAWrongFace(t *testing.T) {
	_, err := domain.LidForOpening(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64), study.Opening{FaceKey: "gone"}, study.DomainInternal)
	checkError(t, err, "gone")
}

// Both ends of the bore are loops of one wall, and the wall must stay a wall.
func TestBoreWithDividedRingsIsAssembled(t *testing.T) {
	full := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
	divided := flowtest.Halved(full, "end-0", "end-1")
	want, got := mustAssemble(t, flowtest.PipeStudy(full), full), mustAssemble(t, flowtest.BoreStudy(divided), divided)
	for _, patch := range []study.PatchID{"L0001", "L0002"} {
		if g, w := regionOf(t, got, patch), regionOf(t, want, patch); math.Abs(g.AreaM2-w.AreaM2) > 1e-12 {
			t.Errorf("%s: got the area %g, want %g", patch, g.AreaM2, w.AreaM2)
		}
	}
	if len(got.Regions) != len(want.Regions)+2 {
		t.Errorf("got the patches %v, want each part of a ring, the walls, and the openings", patches(got))
	}
	a, b := mustSeeds(t, flowtest.PipeStudy(full), full), mustSeeds(t, flowtest.BoreStudy(divided), divided)
	checkNear(t, b.Inside, a.Inside)
}

func regionOf(t *testing.T, surface domain.Surface, patch study.PatchID) domain.Region {
	t.Helper()
	i := slices.IndexFunc(surface.Regions, func(r domain.Region) bool { return r.Patch == patch })
	if i < 0 {
		t.Fatalf("got the patches %v, want %s", patches(surface), patch)
	}
	return surface.Regions[i]
}

// The ends of a bore can change their numbers, also when one of them is the outline.
func TestWitnessFindsTheOtherEndOfABore(t *testing.T) {
	before := flowtest.TurnedSnapshot(32, turned("bore", 100, 10, 0, 12))
	s := study.Study{Domain: study.DomainInternal}
	for i, c := range mustCandidates(t, before, "bore", study.DomainInternal) {
		c.Opening.Patch = study.PatchID("L000" + strconv.Itoa(i+1))
		s.Openings = append(s.Openings, c.Opening)
	}
	if len(s.Openings) != 2 || s.Openings[0].Loop != 0 {
		t.Fatalf("got the openings %+v, want the two ends", s.Openings)
	}
	if got := domain.CheckWitnesses(s, before); len(got) != 0 {
		t.Errorf("got %v for the same part, want nothing", got)
	}
	if got := domain.CheckWitnesses(s, flowtest.TurnedSnapshot(32, turned("bore", 100, 14, 0, 12))); len(got) != 2 {
		t.Errorf("got %v, want a finding for each of the two ends", got)
	}
}
