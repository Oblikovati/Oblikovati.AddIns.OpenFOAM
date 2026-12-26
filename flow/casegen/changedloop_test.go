// SPDX-License-Identifier: GPL-3.0-or-later

package casegen_test

import (
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/study"
)

// slottedEnd is a plate of 9 x 3 cells of 5 mm with the key "end-0". It has two slots, one
// from the column 1 on and one from the column 5 on.
func slottedEnd(firstCells, secondCells int) domain.Face {
	const columns, rows = 9, 3
	face := domain.Face{Key: "end-0"}
	for i := range (columns + 1) * (rows + 1) {
		face.Vertices = append(face.Vertices, domain.Point{0, 0.005 * float64(i%(columns+1)), 0.005 * float64(i/(columns+1))})
	}
	for i := range columns * rows {
		column, row := i%columns, i/columns
		inFirst, inSecond := column >= 1 && column < 1+firstCells, column >= 5 && column < 5+secondCells
		if row == 1 && (inFirst || inSecond) {
			continue
		}
		v := row*(columns+1) + column
		face.Triangles = append(face.Triangles, [3]int{v, v + 1, v + columns + 2}, [3]int{v, v + columns + 2, v + columns + 1})
	}
	return face
}

// The second slot grows and becomes loop 1. The condition of the study would then be on a
// different hole without a message.
func TestGenerateRefusesAChangedLoop(t *testing.T) {
	const code = "opening.loopChanged (L0001)"
	in := flowtest.PipeInput()
	in.Snapshot.Faces[2] = slottedEnd(2, 1)
	in.Study.SetWitness("L0001", witnessOfEnd(t, in.Snapshot))
	if got, err := casegen.Generate(in); err != nil || len(got.Files) == 0 {
		t.Fatalf("got %d files and %v for the hole of the witness, want a case", len(got.Files), err)
	}
	in.Snapshot.Faces[2] = slottedEnd(2, 3)
	got, err := casegen.Generate(in)
	if err == nil || !strings.Contains(err.Error(), code) || len(got.Files) != 0 {
		t.Errorf("got %d files and %v, want only the finding %s", len(got.Files), err, code)
	}
	if _, err := casegen.NewInput(in.Study, in.Snapshot, 1); err == nil || !strings.Contains(err.Error(), code) {
		t.Errorf("got %v from NewInput, want the finding %s", err, code)
	}
}

// The witness does not hide what the study itself needs, and the other way round.
func TestAChangedLoopIsReportedTogetherWithAnIncompleteStudy(t *testing.T) {
	in := flowtest.PipeInput()
	in.Study.Fluid.DensityKgM3, in.Study.Openings[0].Loop = 0, 2
	in.Study.SetWitness("L0001", witnessOfEnd(t, in.Snapshot))
	_, err := casegen.Generate(in)
	for _, want := range []string{"fluid.missing", "opening.loopChanged (L0001)"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want the finding %s", err, want)
		}
	}
}

// witnessOfEnd is for the first hole of the face "end-0".
func witnessOfEnd(t *testing.T, snap domain.Snapshot) study.LoopWitness {
	t.Helper()
	w, err := domain.Witness(snap.Faces[2], 1)
	if err != nil {
		t.Fatal(err)
	}
	return w
}
