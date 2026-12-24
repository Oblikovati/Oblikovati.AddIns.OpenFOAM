// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline_test

import (
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/pipeline"
)

func TestPatchCounts(t *testing.T) {
	got, err := pipeline.PatchCounts(strings.NewReader(flowtest.BoundaryFile("F0001 3720", "L0001 0")))
	want := []pipeline.PatchCount{{Name: "F0001", Type: "wall", Faces: 3720}, {Name: "L0001", Type: "wall", Faces: 0}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %v and the error %v, want %v", got, err, want)
	}
}

// OpenFOAM divides a long list of groups into lines, and a user can add comments.
func TestPatchCountsReadsListsAndComments(t *testing.T) {
	text := "/* 9 ( */ FoamFile { format ascii; note \"a } b\"; }\n1\n(\n  F0001 // bore\n  {\n    type wall;\n    inGroups\n2\n(\nwall\nbore\n)\n;\n    nFaces 12;\n  }\n)\n"
	got, err := pipeline.PatchCounts(strings.NewReader(text))
	if err != nil || len(got) != 1 || got[0] != (pipeline.PatchCount{Name: "F0001", Type: "wall", Faces: 12}) {
		t.Fatalf("got %v and the error %v, want F0001 with 12 faces", got, err)
	}
}

func TestPatchCountsRefusesACutOrWrongFile(t *testing.T) {
	complete := flowtest.BoundaryFile("F0001 3720", "L0001 222")
	inPatch, _, _ := strings.Cut(complete, "222")
	afterPatch, _, _ := strings.Cut(complete, "    L0001")
	for name, text := range map[string]string{
		"empty":               "",
		"cut in a patch":      inPatch,
		"cut after a patch":   afterPatch,
		"no number of faces":  strings.Replace(complete, "nFaces", "faces", 1),
		"faces are not whole": strings.Replace(complete, "3720", "many", 1),
		"negative faces":      strings.Replace(complete, "3720", "-1", 1),
		"wrong patch number":  strings.Replace(complete, "\n2\n(", "\n3\n(", 1),
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := pipeline.PatchCounts(strings.NewReader(text)); err == nil {
				t.Fatalf("got %v and no error", got)
			}
		})
	}
}
