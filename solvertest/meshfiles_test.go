// SPDX-License-Identifier: GPL-3.0-or-later

//go:build solvers

package solvertest

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/pipeline"
)

// timeFolder is a folder with the result of one iteration.
type timeFolder struct {
	iteration int
	folder    string
}

func lastIteration(t *testing.T, folder string) timeFolder {
	t.Helper()
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	var last timeFolder
	for _, entry := range entries {
		if n, err := strconv.Atoi(entry.Name()); err == nil && n > last.iteration {
			last = timeFolder{n, filepath.Join(folder, entry.Name())}
		}
	}
	return last
}

// The entries of the ASCII files of a mesh: "(x y z)" and "4(a b c d)".
var (
	meshPoint = regexp.MustCompile(`(?m)^\(([^()]+)\)$`)
	meshFace  = regexp.MustCompile(`(?m)^\d+\(([^()]+)\)$`)
)

// patchAreas gives the area in m2 of each patch of the mesh of a case. The faces of
// the patches are the last faces of the mesh, in the order of the boundary file.
func patchAreas(t *testing.T, folder string) map[string]float64 {
	t.Helper()
	mesh := filepath.Join(folder, "constant", "polyMesh")
	points := numberRows(t, meshPoint, filepath.Join(mesh, "points"))
	faces := numberRows(t, meshFace, filepath.Join(mesh, "faces"))
	patches, err := pipeline.PatchCounts(strings.NewReader(readText(t, filepath.Join(mesh, "boundary"))))
	if err != nil {
		t.Fatal(err)
	}
	first := len(faces)
	for _, patch := range patches {
		first -= patch.Faces
	}
	areas := map[string]float64{}
	for _, patch := range patches {
		for _, face := range faces[first : first+patch.Faces] {
			areas[patch.Name] += polygonArea(points, face)
		}
		first += patch.Faces
	}
	return areas
}

func numberRows(t *testing.T, row *regexp.Regexp, path string) [][]float64 {
	t.Helper()
	var rows [][]float64
	for _, found := range row.FindAllStringSubmatch(readText(t, path), -1) {
		var numbers []float64
		for _, word := range strings.Fields(found[1]) {
			value, err := strconv.ParseFloat(word, 64)
			if err != nil {
				t.Fatalf("%s: %v", path, err)
			}
			numbers = append(numbers, value)
		}
		rows = append(rows, numbers)
	}
	if len(rows) == 0 {
		t.Fatalf("%s has no rows, want an ASCII file of a mesh", path)
	}
	return rows
}

// polygonArea is half the length of the sum of the cross products from one corner.
func polygonArea(points [][]float64, face []float64) float64 {
	var sum [3]float64
	origin := points[int(face[0])]
	for i := 2; i < len(face); i++ {
		a, b := points[int(face[i-1])], points[int(face[i])]
		for axis := range sum {
			j, k := (axis+1)%3, (axis+2)%3
			sum[axis] += (a[j]-origin[j])*(b[k]-origin[k]) - (a[k]-origin[k])*(b[j]-origin[j])
		}
	}
	return math.Hypot(math.Hypot(sum[0], sum[1]), sum[2]) / 2
}
