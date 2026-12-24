// SPDX-License-Identifier: GPL-3.0-or-later

package domain_test

import (
	"math"
	"slices"
	"testing"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/study"
)

const seedCellM = 0.0008

func mustSeeds(t *testing.T, s study.Study, snap domain.Snapshot) domain.Seeds {
	t.Helper()
	seeds, err := domain.FindSeeds(s, snap, seedCellM)
	if err != nil {
		t.Fatal(err)
	}
	return seeds
}

func TestSeedsOfAPipeAreInTheBoreAndOutsideThePart(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
	seeds, err := domain.FindSeeds(flowtest.PipeStudy(snap), snap, 0.0008)
	if err != nil {
		t.Fatal(err)
	}
	p := seeds.Inside
	if r := math.Hypot(p[1], p[2]); r >= 0.005 || p[0] <= 0 || p[0] >= 0.100 {
		t.Fatalf("inside point %v: expected a point in the bore", p)
	}
	if w := domain.WindingNumber(p, snap.Faces); math.Abs(w) > 1e-6 {
		t.Fatalf("winding number %g in the bore, want 0", w)
	}
	if o := seeds.Outside; o[0] >= 0 || o[1] >= -0.007 || o[2] >= -0.007 {
		t.Fatalf("outside point %v: expected a point below the minimum corner", o)
	}
}

func fluidBodyStudy() study.Study {
	s := study.New("S1", "Fluid")
	s.Domain = study.DomainFluidBody
	s.BindFace("side")
	s.AddOpening("end-0", 0)
	s.AddOpening("end-1", 0)
	return s
}

func TestSeedOfAFluidBody(t *testing.T) {
	snap := flowtest.FluidCylinder(0.010, 0.100, 64)
	seeds := mustSeeds(t, fluidBodyStudy(), snap)
	if w := domain.WindingNumber(seeds.Inside, snap.Faces); math.Abs(w-1) > 1e-6 {
		t.Fatalf("winding number %g at %v in the fluid, want 1", w, seeds.Inside)
	}
	if w := domain.WindingNumber(seeds.Outside, snap.Faces); math.Abs(w) > 1e-6 {
		t.Fatalf("winding number %g at %v outside, want 0", w, seeds.Outside)
	}
}

// The inside point has an offset of a part of a cell from a round distance, and
// the outside point is 1.5 background cells from the box.
func TestSeedsFollowTheCell(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
	s := flowtest.PipeStudy(snap)
	s.Mesh.SurfaceLevel = 2
	seeds := mustSeeds(t, s, snap)
	depth := 0.25 * domain.HydraulicDiameter(mustLid(t, faceByKey(t, snap, "end-0"), 1))
	checkNear(t, seeds.Inside, domain.Point{depth + 0.0137*seedCellM, 0.0211 * seedCellM, 0.0173 * seedCellM})
	checkNear(t, seeds.Outside, domain.Point{-6 * seedCellM, -0.007 - 6*seedCellM, -0.007 - 6*seedCellM})
}

func checkNear(t *testing.T, got, want domain.Point) {
	t.Helper()
	for axis := range got {
		if math.Abs(got[axis]-want[axis]) > 1e-12 {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

// withPlate adds a solid disk of 0.1 mm that fills the bore from x = 0.1 mm to
// 0.2 mm. The bore continues behind it.
func withPlate(snap domain.Snapshot) domain.Snapshot {
	for _, f := range flowtest.FluidCylinder(0.010, 0.0001, 64).Faces {
		f.Key = "plate-" + f.Key
		for i := range f.Vertices {
			f.Vertices[i][0] += 0.0001
		}
		snap.Faces = append(snap.Faces, f)
	}
	return snap
}

func TestSeedsRefuseABlockedOpening(t *testing.T) {
	snap := withPlate(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64))
	s := flowtest.PipeStudy(snap)
	s.RemoveOpening("L0002")
	_, err := domain.FindSeeds(s, snap, seedCellM)
	checkError(t, err, "L0001", "end-0", "loop 1", "F0006", "between")
}

func TestSeedsUseTheNextOpeningWhenOneIsBlocked(t *testing.T) {
	snap := withPlate(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64))
	if p := mustSeeds(t, flowtest.PipeStudy(snap), snap).Inside; p[0] < 0.095 || p[0] >= 0.100 {
		t.Fatalf("inside point %v: expected a point near the second opening", p)
	}
}

func TestSeedsTryTheOpeningsInTheOrderOfThePatchID(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
	s := flowtest.PipeStudy(snap)
	want := mustSeeds(t, s, snap)
	slices.Reverse(s.Openings)
	if got := mustSeeds(t, s, snap); got != want {
		t.Fatalf("got %v after a change of the order, want %v", got, want)
	}
}

// All three distances go through the other lid of a pipe of 2 mm. The winding
// number is also 0 there, but the point is not in the fluid.
func TestSeedsDoNotPassTheOtherLid(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.002, 64)
	_, err := domain.FindSeeds(flowtest.PipeStudy(snap), snap, 0.0002)
	checkError(t, err, "L0001 (", "L0002 (", "L0002 is between", "L0001 is between")
}

// The other end of the short pipe has no lid, so only the box shows that the
// point is not in the fluid.
func TestSeedsStayInTheBoxOfThePart(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.002, 64)
	s := flowtest.PipeStudy(snap)
	s.RemoveOpening("L0002")
	_, err := domain.FindSeeds(s, snap, 0.0002)
	checkError(t, err, "L0001", "box")
}

// The center of the annular end face is in the bore. A point behind it is not
// behind the opening, although it has a free path to the center.
func TestSeedsRefuseALidThatIsNotAtItsCenter(t *testing.T) {
	for _, kind := range []study.DomainKind{study.DomainInternal, study.DomainFluidBody} {
		snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
		s := flowtest.PipeStudy(snap)
		s.Domain, s.Openings = kind, nil
		s.AddOpening("end-0", 0)
		_, err := domain.FindSeeds(s, snap, 0.0002)
		checkError(t, err, "end-0", "loop 0", "center")
	}
}

func TestSeedsRefuseWrongInput(t *testing.T) {
	cases := []struct {
		name   string
		cellM  float64
		change func(*study.Study)
		parts  []string
	}{
		{"zero cell", 0, func(*study.Study) {}, []string{"cell", "0 m", "above 0"}},
		{"NaN cell", math.NaN(), func(*study.Study) {}, []string{"cell", "NaN"}},
		{"infinite cell", math.Inf(1), func(*study.Study) {}, []string{"cell", "+Inf"}},
		{"cell larger than the bore", 0.006, func(*study.Study) {}, []string{"L0001", "L0002", "0.006 m"}},
		{"cell too small for the coordinates", 1e-20, func(*study.Study) {}, []string{"outside point", "box"}},
		{"unknown domain", seedCellM, func(s *study.Study) { s.Domain = "external" }, []string{"external", "internal", "fluidBody"}},
		{"solid as fluid", seedCellM, func(s *study.Study) { s.Domain = study.DomainFluidBody }, []string{"L0001", "winding number", "expected 1"}},
		{"no opening", seedCellM, func(s *study.Study) { s.Openings = nil }, []string{"no opening"}},
		{"face without patch", seedCellM, func(s *study.Study) { s.Faces = nil }, []string{"bore", "patch ID"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
			s := flowtest.PipeStudy(snap)
			c.change(&s)
			_, err := domain.FindSeeds(s, snap, c.cellM)
			checkError(t, err, c.parts...)
		})
	}
}

func TestWindingNumber(t *testing.T) {
	pipe := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64).Faces
	corner := domain.Face{Vertices: []domain.Point{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}, Triangles: [][3]int{{0, 1, 2}}}
	turned := domain.Face{Vertices: corner.Vertices, Triangles: [][3]int{{0, 2, 1}}}
	cases := []struct {
		name  string
		p     domain.Point
		faces []domain.Face
		want  float64
	}{
		{"in the wall of the pipe", domain.Point{0.05, 0.006, 0}, pipe, 1},
		{"in the bore", domain.Point{0.05, 0, 0}, pipe, 0},
		{"far from the pipe", domain.Point{1, 2, 3}, pipe, 0},
		{"one octant", domain.Point{}, []domain.Face{corner}, 0.125},
		{"one octant from the other side", domain.Point{}, []domain.Face{turned}, -0.125},
		{"no faces", domain.Point{}, nil, 0},
	}
	for _, c := range cases {
		if got := domain.WindingNumber(c.p, c.faces); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s: got %g, want %g", c.name, got, c.want)
		}
	}
}

// A number here could prove a wrong point.
func TestWindingNumberOfFacetsThatAreNotValidIsNaN(t *testing.T) {
	face := domain.Face{Vertices: []domain.Point{{1, 0, 0}}, Triangles: [][3]int{{0, 1, 2}}}
	if got := domain.WindingNumber(domain.Point{}, []domain.Face{face}); !math.IsNaN(got) {
		t.Fatalf("got %g, want NaN", got)
	}
}
