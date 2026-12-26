// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"maps"
	"math"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/study"
)

// Two cubes with an edge of 1 mm, one beside the other along x. The face between them
// is the first one and is on no patch. The outlet is one rectangle of 2 triangles.
const (
	cubesHeader = "/*---- C++ ----*\\\n| (a comment) |\n\\*----*/\nFoamFile\n{\n    version     2.0;\n    format      ascii;\n    class       faceList;\n}\n// * * * //\n\n\n"
	cubesPoints = cubesHeader + "12\n(\n(0 0 0)\n(0.001 0 0)\n(0.002 0 0)\n(0 0.001 0)\n(0.001 0.001 0)\n(0.002 0.001 0)\n" +
		"(0 0 1e-03)\n(0.001 0 1e-03)\n(0.002 0 1e-03)\n(0 0.001 1e-03)\n(0.001 0.001 1e-03)\n(0.002 0.001 1e-03)\n)\n\n\n// ***** //\n"
	cubesFaces = cubesHeader + "9\n(\n4(1 4 10 7)\n4(0 6 9 3)\n3(2 5 11)\n3(2 11 8)\n6(0 1 2 8 7 6)\n6(3 9 10 11 5 4)\n" +
		"4(0 3 4 1)\n4(1 4 5 2)\n6(6 7 8 11 10 9)\n)\n\n\n// ***** //\n"
)

var cubesPatches = []PatchCount{{Name: "L0001", Faces: 1}, {Name: "L0002", Faces: 2}, {Name: "F0002", Faces: 0}, {Name: "F0001", Faces: 5}}

func TestPatchAreasOfTwoCubes(t *testing.T) {
	got, err := patchAreas(cubesPatches, strings.NewReader(cubesFaces), strings.NewReader(cubesPoints))
	if err != nil {
		t.Fatal(err)
	}
	want := map[study.PatchID]float64{"L0001": 1e-6, "L0002": 1e-6, "F0001": 8e-6}
	if !maps.EqualFunc(got, want, func(a, b float64) bool { return math.Abs(a-b) < 1e-15 }) {
		t.Fatalf("got the areas %v, want %v", got, want)
	}
}

func TestPatchAreasRefuseAWrongMesh(t *testing.T) {
	cutAt := func(text, at string) string { before, _, _ := strings.Cut(text, at); return before }
	for name, c := range map[string]struct{ faces, points, want string }{
		"no header":             {"9(4(0 1 2 3))", cubesPoints, "FoamFile"},
		"binary":                {strings.Replace(cubesFaces, "ascii", "binary", 1), cubesPoints, "ascii"},
		"no number of faces":    {strings.Replace(cubesFaces, "9\n(", "many\n(", 1), cubesPoints, "number of entries"},
		"fewer than patches":    {strings.Replace(cubesFaces, "9\n(", "7\n(", 1), cubesPoints, "at least the 8 faces"},
		"fewer than its number": {strings.Replace(cubesFaces, "9\n(", "10\n(", 1), cubesPoints, "expected 10 entries"},
		"more than its number":  {strings.Replace(cubesFaces, "9\n(", "8\n(", 1), cubesPoints, "expected 8 entries"},
		"cut faces":             {cutAt(cubesFaces, " 10 9)"), cubesPoints, "mesh file faces"},
		"cut before the end":    {cutAt(cubesFaces, "\n)\n"), cubesPoints, "mesh file faces"},
		"label is no number":    {strings.Replace(cubesFaces, "3(2 5 11)", "3(2 x 11)", 1), cubesPoints, "\"x\""},
		"label too high":        {strings.Replace(cubesFaces, "3(2 5 11)", "3(2 5 12)", 1), cubesPoints, "label 12, expected 0 to 11"},
		"cut points":            {cubesFaces, cutAt(cubesPoints, "(0.002 0.001 1e-03)"), "mesh file points"},
		"point of 2 numbers":    {cubesFaces, strings.Replace(cubesPoints, "(0.002 0 0)", "(0.002 0)", 1), "0.002 0"},
		"point not finite":      {cubesFaces, strings.Replace(cubesPoints, "(0.002 0 0)", "(nan 0 0)", 1), "nan"},
	} {
		got, err := patchAreas(cubesPatches, strings.NewReader(c.faces), strings.NewReader(c.points))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v and the error %v, want an error with %q", name, got, err, c.want)
		}
	}
}
