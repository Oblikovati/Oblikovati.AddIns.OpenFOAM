// SPDX-License-Identifier: GPL-3.0-or-later

package domain_test

import (
	"math"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/study"
)

const (
	witnessCellM   = 0.020 // the distance between the centers of two holes of drilledPlate
	cornersPerHole = 32    // as in flowtest.PlateWithHoles
)

// drilledPlate is a row of square cells of 20 mm, each with one round hole in its center.
func drilledPlate(diametersMM ...float64) domain.Face {
	return drilledCells(1000*witnessCellM, diametersMM...)
}

// drilledCells is a drilledPlate with a different size of the square cells.
func drilledCells(sideMM float64, diametersMM ...float64) domain.Face {
	scale := sideMM / 10 // PlateWithHoles has cells of 10 mm
	radii := make([]float64, len(diametersMM))
	for i, diameter := range diametersMM {
		radii[i] = diameter / 2 / scale
	}
	return placed(flowtest.PlateWithHoles(radii...), func(p domain.Point) domain.Point {
		return domain.Point{scale * p[0], scale * p[1], scale * p[2]}
	})
}

// placed moves each vertex of a face that no other test uses.
func placed(face domain.Face, place func(domain.Point) domain.Point) domain.Face {
	for i, p := range face.Vertices {
		face.Vertices[i] = place(p)
	}
	return face
}

// shiftHole moves the hole of one cell of a drilledPlate along y. Each second vertex of a
// cell is on its hole.
func shiftHole(plate domain.Face, cell int, distanceM float64) {
	first := 2 * cornersPerHole * cell
	for i := first + 1; i < first+2*cornersPerHole; i += 2 {
		plate.Vertices[i][1] += distanceM
	}
}

func mustWitness(t *testing.T, f domain.Face, loop int) study.LoopWitness {
	t.Helper()
	witness, err := domain.Witness(f, loop)
	if err != nil {
		t.Fatal(err)
	}
	return witness
}

// studyOfHoles has an opening with a witness for each of the loops.
func studyOfHoles(t *testing.T, plate domain.Face, loops ...int) study.Study {
	t.Helper()
	s := study.New("S1", "Plate")
	for _, loop := range loops {
		s.SetWitness(s.AddOpening(plate.Key, loop), mustWitness(t, plate, loop))
	}
	return s
}

func snapshotOf(faces ...domain.Face) domain.Snapshot {
	return domain.Snapshot{BodyKey: "body", Faces: faces}
}

// expectChanged checks the code of the findings and the patches that they name.
func expectChanged(t *testing.T, s study.Study, now domain.Face, patches ...string) []study.Finding {
	t.Helper()
	findings := domain.CheckWitnesses(s, snapshotOf(now))
	var targets []string
	for _, f := range findings {
		targets = append(targets, f.Target)
		if f.Code != "opening.loopChanged" || !strings.Contains(f.Message, now.Key) || !strings.Contains(f.Message, "elect the opening again") {
			t.Errorf("got the finding %+v, want opening.loopChanged with the face and the remedy", f)
		}
	}
	if !slices.Equal(targets, patches) {
		t.Fatalf("got findings for %q, want %q: %+v", targets, patches, findings)
	}
	return findings
}

func TestWitnessHasTheCenterAndTheAreaOfTheLid(t *testing.T) {
	plate := drilledPlate(10, 6)
	for loop, want := range map[int]study.LoopWitness{
		0: {CenterM: [3]float64{witnessCellM / 2, 0, 0}, AreaM2: domain.Area(plate), Holes: 2},
		1: {AreaM2: regularPolygonArea(0.005, cornersPerHole), Holes: 2},
		2: {CenterM: [3]float64{witnessCellM, 0, 0}, AreaM2: regularPolygonArea(0.003, cornersPerHole), Holes: 2},
	} {
		got := mustWitness(t, plate, loop)
		if loop == 0 { // the holes move the center of the face itself, see the exact value below
			large, small := regularPolygonArea(0.005, cornersPerHole), regularPolygonArea(0.003, cornersPerHole)
			want.CenterM[0] = (0.0008*witnessCellM/2 - small*witnessCellM) / (0.0008 - large - small)
		}
		for axis := range got.CenterM {
			if math.Abs(got.CenterM[axis]-want.CenterM[axis]) > 1e-12 {
				t.Errorf("loop %d: got the center %v, want %v", loop, got.CenterM, want.CenterM)
			}
		}
		if math.Abs(got.AreaM2-want.AreaM2) > 1e-15 || got.Holes != want.Holes {
			t.Errorf("loop %d: got the area %g and %d holes, want %g and %d", loop, got.AreaM2, got.Holes, want.AreaM2, want.Holes)
		}
	}
}

// The mean of the corners of this L is not its area center.
func TestWitnessOfAHoleThatIsNotConvex(t *testing.T) {
	face := gridFace(flat, [2]int{1, 1}, [2]int{2, 1}, [2]int{1, 2})
	got := mustWitness(t, face, 1)
	want := study.LoopWitness{CenterM: [3]float64{11.0 / 6000, 11.0 / 6000, 0}, AreaM2: 3e-6}
	if math.Abs(got.AreaM2-want.AreaM2) > 1e-18 || math.Hypot(got.CenterM[0]-want.CenterM[0], got.CenterM[1]-want.CenterM[1]) > 1e-15 {
		t.Errorf("got %+v, want %+v", got, want)
	}
	s := study.New("S1", "Grid")
	s.SetWitness(s.AddOpening("grid", 1), got)
	expectChanged(t, s, face)
}

func TestWitnessRefusesALoopWithoutALid(t *testing.T) {
	_, err := domain.Witness(drilledPlate(10), 2)
	checkError(t, err, "plate", "loop 2", "expected")
	line := domain.Face{Key: "line", Vertices: []domain.Point{{0, 0, 0}, {1, 0, 0}, {2, 0, 0}}, Triangles: [][3]int{{0, 1, 2}}}
	_, err = domain.Witness(line, 0)
	checkError(t, err, "line", "area of 0", "expected")
	_, err = domain.Witness(domain.Face{Key: "empty"}, 1)
	checkError(t, err, "empty", "no triangles", "expected")
}

// The outline of a face can be unclear, but the number of its loops is not.
func TestWitnessCountsTheLoopsWithoutTheOutline(t *testing.T) {
	cylinder := flowtest.FluidCylinder(0.010, 0.100, 16)
	for name, c := range map[string]struct {
		face  domain.Face
		loop  int
		holes int
	}{
		"side of a cylinder with 2 ends": {cylinder.Faces[0], 1, 1},
		"end of a cylinder":              {cylinder.Faces[1], 0, 0},
		"closed face":                    {ballOfFourFacets(), 0, 0},
		"plate with 3 holes":             {drilledPlate(10, 8, 6), 3, 3},
	} {
		if got := mustWitness(t, c.face, c.loop).Holes; got != c.holes {
			t.Errorf("%s: got %d holes, want %d", name, got, c.holes)
		}
	}
}

func ballOfFourFacets() domain.Face {
	return domain.Face{Key: "ball", Vertices: []domain.Point{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}, {0, 0, 1}},
		Triangles: [][3]int{{0, 2, 1}, {0, 1, 3}, {1, 2, 3}, {0, 3, 2}}}
}

func TestWitnessFollowsAMovedHole(t *testing.T) {
	before, now := drilledPlate(10, 6), drilledPlate(10, 6)
	shiftHole(now, 0, 0.002)
	expectChanged(t, studyOfHoles(t, before, 1, 2), now)
}

func TestWitnessFindsASwappedOrder(t *testing.T) {
	s := studyOfHoles(t, drilledPlate(10, 6), 1, 2)
	expectChanged(t, s, drilledPlate(10, 12), "L0001", "L0002")
}

func TestWitnessWithOneHole(t *testing.T) {
	for _, c := range []struct{ sideMM, moveM float64 }{{200, 0.100}, {20, 0.004}} {
		before, now := drilledCells(c.sideMM, 10), drilledCells(c.sideMM, 10)
		shiftHole(before, 0, -c.moveM/2)
		shiftHole(now, 0, c.moveM/2)
		expectChanged(t, studyOfHoles(t, before, 1), now)
	}
}

func TestWitnessWithOneHoleFollowsAMovedPart(t *testing.T) {
	now := placed(drilledPlate(10), func(p domain.Point) domain.Point { return domain.Point{p[0], p[1] + 0.100, p[2]} })
	expectChanged(t, studyOfHoles(t, drilledPlate(10), 1), now)
}

// The hole moves along y until the gap to the second hole is too small to be sure. The
// own distance is y, and the other one is the distance of the holes minus their sizes.
func TestWitnessNeedsAGapToTheNextLoop(t *testing.T) {
	size := func(diameterM float64) float64 { return math.Sqrt(regularPolygonArea(diameterM/2, cornersPerHole)) }
	limit := 0.8 * (witnessCellM + size(0.010) - size(0.006))
	for factor, want := range map[float64][]string{0.99: nil, 1.01: {"L0001"}} {
		now := drilledPlate(10, 6)
		shiftHole(now, 0, factor*limit)
		expectChanged(t, studyOfHoles(t, drilledPlate(10, 6), 1), now, want...)
	}
}

func TestWitnessFindsAHoleThatIsNotThereAnyMore(t *testing.T) {
	findings := expectChanged(t, studyOfHoles(t, drilledPlate(10, 6), 1, 2), drilledPlate(10), "L0002")
	if !strings.Contains(findings[0].Message, "holes is 1") {
		t.Errorf("got %q, want the number of holes that the face has now", findings[0].Message)
	}
}

// filled closes one hole of a plate, as a removed hole feature does.
func filled(t *testing.T, plate domain.Face, loop int) domain.Face {
	t.Helper()
	lid, first := mustLid(t, plate, loop), len(plate.Vertices)
	plate.Vertices = append(slices.Clone(plate.Vertices), lid.Vertices...)
	plate.Triangles = slices.Clone(plate.Triangles)
	for _, c := range lid.Triangles {
		plate.Triangles = append(plate.Triangles, [3]int{c[0] + first, c[1] + first, c[2] + first})
	}
	return plate
}

// The hole of 6 mm becomes loop 1, and it is the only hole.
func TestWitnessFindsARemovedHole(t *testing.T) {
	plate := drilledPlate(10, 6)
	findings := expectChanged(t, studyOfHoles(t, plate, 1), filled(t, plate, 1), "L0001")
	if !strings.Contains(findings[0].Message, "was 2 and is 1") {
		t.Errorf("got %q, want the two numbers of holes", findings[0].Message)
	}
}

func TestWitnessAcceptsAnotherHoleRemoved(t *testing.T) {
	plate := drilledPlate(10, 6)
	expectChanged(t, studyOfHoles(t, plate, 1), filled(t, plate, 2))
}

// The hole of 8 mm becomes loop 1. It is clearly nearer to the witness than the hole of
// 6 mm, so only the number of holes shows the change.
func TestWitnessFindsARemovedHoleOfThree(t *testing.T) {
	plate := drilledPlate(10, 8, 6)
	expectChanged(t, studyOfHoles(t, plate, 1), filled(t, plate, 1), "L0001")
}

func TestWitnessAcceptsANewHole(t *testing.T) {
	plate := drilledPlate(10, 6)
	expectChanged(t, studyOfHoles(t, filled(t, plate, 2), 1), plate)
}

// With a different number of holes, a hole can move by 10 % of its size and not more.
func TestWitnessPermitsASmallMoveWhenTheNumberOfHolesChanged(t *testing.T) {
	plate, limit := drilledPlate(10, 6), 0.1*math.Sqrt(regularPolygonArea(0.005, cornersPerHole))
	for factor, want := range map[float64][]string{0.99: nil, 1.01: {"L0001"}} {
		now := filled(t, plate, 2)
		shiftHole(now, 0, factor*limit)
		expectChanged(t, studyOfHoles(t, plate, 1), now, want...)
	}
}

// On a curved face, a window can be larger than the outline in the mean plane and take the
// number 0. The first hole of this plate does the same, and the outline becomes loop 1.
func TestWitnessFindsAHoleThatChangedPlacesWithTheOutline(t *testing.T) {
	now := drilledPlate(34, 6)
	shiftHole(now, 1, 0.100)
	expectChanged(t, studyOfHoles(t, drilledPlate(10, 6), 1), now, "L0001")
}

// cylinderSide has its ends at x = 0 and at x = lengthM, before each point is placed.
func cylinderSide(lengthM float64, place func(domain.Point) domain.Point) domain.Face {
	return placed(flowtest.FluidCylinder(0.010, lengthM, 16).Faces[0], place)
}

// widerEnd is a cylinder side whose end at x = lengthM is larger by a part.
func widerEnd(diameterM, lengthM, part float64) domain.Face {
	return placed(flowtest.FluidCylinder(diameterM, lengthM, 16).Faces[0], func(p domain.Point) domain.Point {
		factor := 1 + part*p[0]/lengthM
		return domain.Point{p[0], factor * p[1], factor * p[2]}
	})
}

// turnedAround turns a part by 180 degrees around the z axis through a place on the x axis.
func turnedAround(x float64) func(domain.Point) domain.Point {
	return func(p domain.Point) domain.Point { return domain.Point{2*x - p[0], -p[1], p[2]} }
}

// alongXBy moves a part along the x axis.
func alongXBy(distanceM float64) func(domain.Point) domain.Point {
	return func(p domain.Point) domain.Point { return domain.Point{p[0] + distanceM, p[1], p[2]} }
}

// The two ends of the side are the outline and the hole, in the order of their sizes and,
// for equal sizes, of their places. The selected end is the one at the larger x, as loop 1.
// In each case it becomes loop 0, and the other end becomes loop 1.
func TestWitnessFindsTheOtherEndOfACylinder(t *testing.T) {
	// The part is on the negative side of the origin, from -120 mm to -20 mm.
	left := alongXBy(-0.120)
	side := cylinderSide(0.100, unturned)
	for name, c := range map[string]struct{ before, now domain.Face }{
		"the selected end is 1 % larger":  {side, widerEnd(0.010, 0.100, 0.01)},
		"the selected end is 12 % larger": {side, widerEnd(0.010, 0.100, 0.12)},
		"turned around the selected end":  {side, cylinderSide(0.100, turnedAround(0.100))},
		"turned around the origin": {cylinderSide(0.100, left),
			cylinderSide(0.100, func(p domain.Point) domain.Point { return turnedAround(0)(left(p)) })},
		// The ends are 0.80 and 0.95 mm from the witness, on two sides of it.
		"short, and turned near the selected end": {cylinderSide(0.00175, unturned), cylinderSide(0.00175, turnedAround(0.00135))},
	} {
		t.Run(name, func(t *testing.T) {
			s := studyOfHoles(t, c.before, 1)
			expectChanged(t, s, c.before)
			expectChanged(t, s, c.now, "L0001")
		})
	}
}

// These are the limits that the comment of CheckWitnesses states. A better rule can
// change this test and the comment.
func TestCheckWitnessesHasItsStatedLimits(t *testing.T) {
	fourHoles := drilledPlate(10, 8, 6, 4)
	longPlate := func(shiftM float64) domain.Face {
		face := drilledPlate(10)
		for i := 0; i < len(face.Vertices); i += 2 { // the outline is 300 mm x 20 mm
			face.Vertices[i][1] *= 15
		}
		shiftHole(face, 0, shiftM)
		return face
	}
	for name, c := range map[string]struct {
		before, now domain.Face
		want        []string
	}{
		"wrong and accepted, one hole for a different one":   {drilledPlate(10), smallHoleAtTheSide(), nil},
		"wrong and accepted, one of three holes replaced":    {filled(t, fourHoles, 4), filled(t, fourHoles, 1), nil},
		"wrong and accepted, turned around the origin":       {cylinderSide(0.100, unturned), cylinderSide(0.100, turnedAround(0)), nil},
		"wrong and accepted, the end of a short side grew":   {widerEnd(0.010, 0.002, 0), widerEnd(0.010, 0.002, 0.30), nil},
		"wrong and accepted, the end of a wide side grew":    {widerEnd(0.100, 0.020, 0), widerEnd(0.100, 0.020, 0.20), nil},
		"correct and refused, moved along a long plate":      {longPlate(-0.140), longPlate(0.140), []string{"L0001"}},
		"correct and refused, a cylinder that moved far":     {cylinderSide(0.100, unturned), cylinderSide(0.100, alongXBy(0.060)), []string{"L0001"}},
		"correct and accepted, a cylinder of 220 mm":         {cylinderSide(0.100, unturned), cylinderSide(0.220, unturned), nil},
		"correct and refused, a cylinder of 230 mm":          {cylinderSide(0.100, unturned), cylinderSide(0.230, unturned), []string{"L0001"}},
		"correct and refused, a thin ring that became small": {ringEnd(10, 11), ringEnd(9, 10), []string{"L0001"}},
	} {
		t.Run(name, func(t *testing.T) { expectChanged(t, studyOfHoles(t, c.before, 1), c.now, c.want...) })
	}
}

// smallHoleAtTheSide is a plate of 20 mm with a hole of 6 mm that is 6 mm from the center.
func smallHoleAtTheSide() domain.Face {
	plate := drilledPlate(6)
	shiftHole(plate, 0, 0.006)
	return plate
}

func ringEnd(innerMM, outerMM float64) domain.Face {
	return flowtest.PipeSnapshot(innerMM/1000, outerMM/1000, 0.100, 32).Faces[2]
}

// A complete face has no number that can change.
func TestAnOpeningOfACompleteFaceHasNoWitnessFinding(t *testing.T) {
	small, large := flowtest.FluidCylinder(0.010, 0.100, 16), flowtest.FluidCylinder(0.050, 0.300, 16)
	expectChanged(t, studyOfHoles(t, small.Faces[1], 0), large.Faces[1])
}

// domain.Assemble and LidForLoop tell what is wrong with the geometry in these cases.
func TestCheckWitnessesLeavesOtherFaultsToTheirOwnMessages(t *testing.T) {
	plate, broken := drilledPlate(10, 6), drilledPlate(10, 6)
	broken.Triangles[0][0] = -1
	s := studyOfHoles(t, plate, 1)
	for name, snap := range map[string]domain.Snapshot{
		"no such face": snapshotOf(gridFace(flat)), "wrong facets": snapshotOf(broken), "equal keys": snapshotOf(plate, plate), "no faces": {},
	} {
		if got := domain.CheckWitnesses(s, snap); len(got) != 0 {
			t.Errorf("%s: got %+v, want no finding", name, got)
		}
	}
	unwitnessed := study.New("S2", "Plate")
	unwitnessed.AddOpening("plate", 1)
	expectChanged(t, unwitnessed, drilledPlate(6, 10))
}
