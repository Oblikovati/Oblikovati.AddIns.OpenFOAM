// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import (
	"fmt"
	"math"

	"oblikovati.org/flow/flow/study"
)

// CodeLoopChanged is the finding for an opening whose loop number is possibly on a
// different hole now.
//
//	changed := finding.Code == domain.CodeLoopChanged
const CodeLoopChanged = "opening.loopChanged"

const (
	// nearestLoopGap makes one loop clearly nearer to a witness than a different one: its
	// distance is a smaller part than this of the other distance.
	nearestLoopGap = 0.8
	// sameHoleLimit is the largest distance of a witness to a loop that has almost the same
	// place and size, as a part of the side of a square with the area of the witness.
	sameHoleLimit = 0.1
)

// Witness measures the lid of a loop, its area center and its area, and counts the holes
// of the face. Loop 0 is the face itself, as in a body that is the fluid, and gives the area
// center and the area of all its facets. OpeningsAt gives the witness for each kind of domain.
//
//	witness, err := domain.Witness(endFace, 1)
func Witness(f Face, loop int) (study.LoopWitness, error) {
	lid, err := LidForLoop(f, loop)
	if err != nil {
		return study.LoopWitness{}, err
	}
	return witnessOfLid(f, loop, lid)
}

func witnessOfLid(f Face, loop int, lid Face) (study.LoopWitness, error) {
	loops, err := BoundaryLoops(f)
	if err != nil {
		return study.LoopWitness{}, err
	}
	witness := areaCenter(lid.corners(), Point.length)
	if witness.AreaM2 == 0 {
		return study.LoopWitness{}, fmt.Errorf("face %q: loop %d has an area of 0, expected an area above 0", f.Key, loop)
	}
	witness.Holes = holeCount(loops)
	return witness, nil
}

// holeCount is the number of all boundary loops without one, the outline. For a plane face
// these are its holes. A curved face can have no clear outline: the side of a cylinder has
// two equal ends, and one of them counts as the outline and the other one as a hole. Only
// a change of the number is important, so it has no effect which loop is the outline. A
// closed face, for example a sphere, has 0.
func holeCount(loops [][]int) int { return max(len(loops)-1, 0) }

// CheckWitnesses finds the openings whose hole is possibly a different one than at the
// time of the selection. The hole with the stored number must be the loop of the face
// that is nearest to the witness, and clearly nearer than the next one.
//
// The only hole of a face can move and grow, and the outline is the one different loop.
// There is a finding when the outline is clearly nearer to the witness than the hole, or
// when the outline has almost the place and size of the witness and the hole has not.
// This finds most cases in which the two ends of a cylinder side changed their numbers.
//
// When the face has more or fewer holes than at that time, a different hole can have the
// number, also when it is the nearest loop. The hole must then also have almost the same
// place and size. A witness without a number of holes has 0 and is compared in this way.
//
// These openings give no finding:
//
//   - An opening without a witness, because there is nothing to compare.
//   - An opening with loop 0 of a body that is the fluid. It is the complete face, and the face
//     key identifies it. No size and no place of it can make it a different one.
//   - An opening whose face is not in the snapshot, or has facets that are not valid.
//     Assemble and LidForOpening give the reason.
//
// The outline is also a loop that can be the nearest one. On a curved face it can change
// places with a hole (see BoundaryLoops). For the fluid inside a part, an opening can be the
// outline, for example one end of a bore. The rules are then the same, with the outline and
// the hole in exchanged roles.
//
// This check has limits, see TestCheckWitnessesHasItsStatedLimits. A wrong hole can pass
// in these cases:
//
//   - A hole is removed and a different one is added, so the number of holes stays equal.
//     The hole that then has the stored number passes by the rules above.
//   - A cylinder side turns, or the selected end of a short or wide one becomes larger.
//     The ends then change their numbers, and the selected end is not clearly nearer to
//     the witness than the other end.
//
// The correct hole can also give a finding, and a new selection repairs it. For one hole
// this can occur when the hole moves far along a narrow face, when a cylinder side moves
// far along its axis or becomes more than two times as long at the selected end, or when
// the outline gets the size that the hole had, as in a thin ring.
//
//	findings := domain.CheckWitnesses(s, snap)
func CheckWitnesses(s study.Study, snap Snapshot) []study.Finding {
	faces, err := facesByKey(snap)
	if err != nil {
		return nil
	}
	var findings []study.Finding
	for _, o := range s.Openings {
		if s.IsWholeFace(o) {
			continue
		}
		change := changeOfLoop(o, faces[o.FaceKey])
		if change == "" {
			continue
		}
		message := fmt.Sprintf("opening %s is loop %d of the CAD face %q, and the loops of this face changed: %s. Select the opening again",
			o.Patch, o.Loop, o.FaceKey, change)
		findings = append(findings, study.Finding{Code: CodeLoopChanged, Target: string(o.Patch), Message: message})
	}
	return findings
}

// changeOfLoop tells what is different from the witness, or "" when the loop is the same.
func changeOfLoop(o study.Opening, f Face) string {
	if o.Witness == nil || o.Loop < 0 {
		return ""
	}
	loops, err := BoundaryLoops(f)
	if err != nil {
		return ""
	}
	holes := holeCount(loops)
	if o.Loop > holes {
		return fmt.Sprintf("the number of holes is %d, expected %d or more", holes, o.Loop)
	}
	own, next := loopDistances(f, loops, o)
	return changeOfDistance(*o.Witness, holes, own, next)
}

// changeOfDistance compares the distances of loopDistances with the limits for a face
// that has this number of holes now.
func changeOfDistance(w study.LoopWitness, holes int, own, next float64) string {
	limit := sameHoleLimit * math.Sqrt(w.AreaM2)
	if holes != w.Holes && !(own <= limit) {
		return fmt.Sprintf("the number of holes was %d and is %d, and this hole is %.3g m from the selected place and size, expected %.3g m or less", w.Holes, holes, own, limit)
	}
	if isOtherLoop(holes, own, next, limit) {
		return fmt.Sprintf("this hole is %.3g m from the selected place and size, and a different loop is %.3g m from them, expected this hole to be clearly the nearest", own, next)
	}
	return ""
}

// isOtherLoop has a different question for the only hole of a face, because the distance of
// the outline tells little about it. The rule for the limit is for two ends that are near
// each other: they can both be near the witness, and none of them clearly nearer.
func isOtherLoop(holes int, own, next, limit float64) bool {
	if holes > 1 {
		return !(own < nearestLoopGap*next)
	}
	return next < nearestLoopGap*own || (next <= limit && own > limit)
}

// loopDistances gives the distance from the witness of an opening to its own loop, and
// the smallest distance to a different loop of the face.
func loopDistances(f Face, loops [][]int, o study.Opening) (own, next float64) {
	next = math.Inf(1)
	for i, loop := range loops {
		distance := witnessDistance(*o.Witness, loopWitness(loopPoints(f, loop)))
		if i == o.Loop {
			own = distance
			continue
		}
		next = min(next, distance)
	}
	return own, next
}

// witnessDistance is a length in metres: how far the centers are apart, plus the
// difference between the sides of two squares with the areas.
func witnessDistance(a, b study.LoopWitness) float64 {
	return Point(a.CenterM).minus(Point(b.CenterM)).length() + math.Abs(math.Sqrt(a.AreaM2)-math.Sqrt(b.AreaM2))
}

// loopWitness is the witness of a closed loop. For a flat loop it is that of the lid. It
// also measures a loop that cannot have a lid, for example the outline of a curved face.
func loopWitness(points []Point) study.LoopWitness {
	normal := loopNormal(points).unit()
	return areaCenter(fan(points), func(n Point) float64 { return n.dot(normal) })
}

// areaCenter adds the triangles. doubleArea gives two times the area of a triangle from
// its normal, and the area can be negative. Without an area the center is the first corner.
func areaCenter(triangles [][3]Point, doubleArea func(normal Point) float64) study.LoopWitness {
	first, sum := triangles[0][0], 0.0
	var moment Point
	for _, t := range triangles {
		part := doubleArea(triangleNormal(t))
		arm := t[0].minus(first).plus(t[1].minus(first)).plus(t[2].minus(first))
		moment, sum = moment.plus(arm.times(part/3)), sum+part
	}
	if sum == 0 {
		return study.LoopWitness{CenterM: first}
	}
	return study.LoopWitness{CenterM: first.plus(moment.times(1 / sum)), AreaM2: sum / 2}
}
