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

func TestSeedOfAFluidBody(t *testing.T) {
	snap := flowtest.FluidCylinder(0.010, 0.100, 64)
	seeds := mustSeeds(t, openFluidBody("side"), snap)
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

// withPlate adds a solid disk of 0.1 mm that fills the bore at depthM behind the
// first lid. The bore continues behind it.
func withPlate(snap domain.Snapshot, depthM float64) domain.Snapshot {
	for _, f := range flowtest.FluidCylinder(0.010, 0.0001, 64).Faces {
		f.Key = "plate-" + f.Key
		for i := range f.Vertices {
			f.Vertices[i][0] += depthM
		}
		snap.Faces = append(snap.Faces, f)
	}
	return snap
}

// The second opening is free, but the mesher cannot fill the gap at the first.
func TestSeedsRefuseABlockedOpening(t *testing.T) {
	snap := withPlate(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64), 0.0001)
	seeds, err := domain.FindSeeds(flowtest.PipeStudy(snap), snap, seedCellM)
	checkError(t, err, "L0001", "end-0", "loop 1", "blocked", "plate-end-0", "0.0001 m", "0.0008 m")
	if seeds != (domain.Seeds{}) {
		t.Fatalf("got %v together with an error", seeds)
	}
}

func TestSeedsRefuseAnOpeningBlockedAtItsLid(t *testing.T) {
	snap := withPlate(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64), 0)
	_, err := domain.FindSeeds(flowtest.PipeStudy(snap), snap, seedCellM)
	checkError(t, err, "L0001", "blocked", "plate-end-0")
}

func TestSeedsNameABlockedSecondOpening(t *testing.T) {
	snap := withPlate(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64), 0.0995)
	_, err := domain.FindSeeds(flowtest.PipeStudy(snap), snap, seedCellM)
	checkError(t, err, "L0002", "end-1", "blocked", "plate-end-1", "0.0004 m")
}

// The gap of 1.5 mm is larger than a cell, so the mesher can fill it. But no
// point in it is one cell away from the lid and from the plate.
func TestSeedsUseTheNextOpeningWhenOneIsShallow(t *testing.T) {
	snap := withPlate(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64), 0.0015)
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

// All distances go through the other lid of a pipe of 1 mm. The winding
// number is also 0 there, but the point is not in the fluid.
func TestSeedsDoNotPassTheOtherLid(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.001, 64)
	_, err := domain.FindSeeds(flowtest.PipeStudy(snap), snap, 0.0002)
	checkError(t, err, "L0001 (", "L0002 (", "L0002 is between", "L0001 is between")
}

// The other end of the short pipe has no lid, so only the box shows that the
// point is not in the fluid.
func TestSeedsStayInTheBoxOfThePart(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.001, 64)
	s := flowtest.PipeStudy(snap)
	s.RemoveOpening("L0002")
	_, err := domain.FindSeeds(s, snap, 0.0002)
	checkError(t, err, "L0001", "box")
}

// The outline of the end ring is not a rim of the bore: a lid there would lie on the ring.
func TestSeedsRefuseTheWallAsAnOpening(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
	for face, reason := range map[string]string{"end-0": "lies on this face", "outer": "blocked"} {
		s := flowtest.PipeStudy(snap)
		s.Openings = nil
		s.AddOpening(face, 0)
		_, err := domain.FindSeeds(s, snap, 0.0002)
		checkError(t, err, face, "loop 0", reason)
	}
}

// The shoulder of a shaft has a hole where the thin part begins, and there is metal behind it.
func TestSeedsRefuseTheMetalBehindALid(t *testing.T) {
	snap := flowtest.TurnedSnapshot(32,
		turned("tip", 0, 0, 0, 10), turned("thin", 0, 10, 10, 10), turned("shoulder", 10, 10, 10, 20),
		turned("thick", 10, 20, 40, 20), turned("back", 40, 20, 40, 0))
	s := flowtest.PipeStudy(snap)
	s.Openings = nil
	s.AddOpening("shoulder", 1)
	_, err := domain.FindSeeds(s, snap, 0.0002)
	checkError(t, err, "shoulder", "loop 1", "winding number", "expected 0")
}

// openFluidBody makes the two end faces of a fluid body its openings.
func openFluidBody(walls ...string) study.Study {
	s := study.New("S1", "Fluid")
	s.Domain = study.DomainFluidBody
	for _, key := range walls {
		s.BindFace(key)
	}
	s.AddOpening("end-0", 0)
	s.AddOpening("end-1", 0)
	return s
}

func TestSeedOfAFluidBodyBetweenTwoTubes(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
	seeds, err := domain.FindSeeds(openFluidBody("bore", "outer"), snap, 0.0003)
	if err != nil {
		t.Fatal(err)
	}
	p := seeds.Inside
	if r := math.Hypot(p[1], p[2]); r <= 0.005 || r >= 0.007 || p[0] <= 0 || p[0] >= 0.100 {
		t.Fatalf("inside point %v: expected a point between the tubes", p)
	}
	if w := domain.WindingNumber(p, snap.Faces); math.Abs(w-1) > 1e-6 {
		t.Fatalf("winding number %g between the tubes, want 1", w)
	}
}

// The openings are 40 mm wide and the channel is 8 mm deep. The depth of 1/4
// hydraulic diameter is 10 mm, behind the channel.
func TestSeedsOfAWideShallowChannel(t *testing.T) {
	pipe, body := flowtest.PipeSnapshot(0.040, 0.050, 0.008, 64), flowtest.FluidCylinder(0.040, 0.008, 64)
	cases := []struct {
		s       study.Study
		snap    domain.Snapshot
		winding float64
	}{
		{flowtest.PipeStudy(pipe), pipe, 0},
		{openFluidBody("side"), body, 1},
	}
	for _, c := range cases {
		p := mustSeeds(t, c.s, c.snap).Inside
		if r := math.Hypot(p[1], p[2]); r >= 0.020 || p[0] <= 0 || p[0] >= 0.008 {
			t.Errorf("%s: inside point %v: expected a point in the channel", c.s.Domain, p)
		}
		if w := domain.WindingNumber(p, c.snap.Faces); math.Abs(w-c.winding) > 1e-6 {
			t.Errorf("%s: winding number %g, want %g", c.s.Domain, w, c.winding)
		}
	}
}

// closedFace is a tetrahedron of one face far from the pipe.
func closedFace() domain.Face {
	return domain.Face{Key: "ball", Vertices: []domain.Point{{1, 1, 1}, {2, 1, 1}, {1, 2, 1}, {1, 1, 2}},
		Triangles: [][3]int{{0, 2, 1}, {0, 1, 3}, {0, 3, 2}, {1, 2, 3}}}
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
		{"opening without a rim", seedCellM, func(s *study.Study) { s.Openings[0] = study.Opening{Patch: "L0001", FaceKey: "ball"} },
			[]string{"L0001", "ball", "the face is closed"}},
		{"closed face of a fluid body", seedCellM, func(s *study.Study) {
			s.Domain, s.Openings[0] = study.DomainFluidBody, study.Opening{Patch: "L0001", FaceKey: "ball"}
		}, []string{"L0001", "ball", "hydraulic diameter 0 m"}},
		{"face without patch", seedCellM, func(s *study.Study) { s.Faces = nil }, []string{"bore", "patch ID"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
			s := flowtest.PipeStudy(snap)
			snap.Faces = append(snap.Faces, closedFace())
			s.BindFace("ball")
			c.change(&s)
			seeds, err := domain.FindSeeds(s, snap, c.cellM)
			checkError(t, err, c.parts...)
			if seeds != (domain.Seeds{}) {
				t.Fatalf("got %v together with an error", seeds)
			}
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
