// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"bufio"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/study"
)

// patchAreas gives the area in m² of each patch, from the files faces and points of
// constant/polyMesh. OpenFOAM keeps the faces of the patches at the end of the list, in
// the order of the boundary file. Only these faces and their points are kept, because
// a mesh can have a million times more numbers than a patch.
func patchAreas(patches []PatchCount, faces, points io.Reader) (map[study.PatchID]float64, error) {
	total := 0
	for _, patch := range patches {
		total += patch.Faces
	}
	corners, err := lastFaces(faces, total)
	if err != nil {
		return nil, err
	}
	places, err := meshPoints(points, corners)
	if err != nil {
		return nil, err
	}
	areas := map[study.PatchID]float64{}
	for _, patch := range patches {
		for _, labels := range corners[:patch.Faces] {
			areas[study.PatchID(patch.Name)] += faceArea(labels, places)
		}
		corners = corners[patch.Faces:]
	}
	return areas, nil
}

func faceArea(labels []int, places map[int]domain.Point) float64 {
	polygon := make([]domain.Point, len(labels))
	for i, label := range labels {
		polygon[i] = places[label]
	}
	return domain.PolygonArea(polygon)
}

// lastFaces gives the point labels of the last faces of the list.
func lastFaces(file io.Reader, wanted int) ([][]int, error) {
	list, err := openMeshList("faces", file)
	if err != nil {
		return nil, err
	}
	if list.count < wanted {
		return nil, fmt.Errorf("mesh file faces: it has %d faces, expected at least the %d faces of the patches", list.count, wanted)
	}
	if err := list.skip(list.count - wanted); err != nil {
		return nil, err
	}
	faces := make([][]int, wanted)
	for i := range faces {
		if faces[i], err = list.labels(); err != nil {
			return nil, err
		}
	}
	return faces, list.end()
}

func usedLabels(faces [][]int) map[int]bool {
	used := map[int]bool{}
	for _, labels := range faces {
		for _, label := range labels {
			used[label] = true
		}
	}
	return used
}

// meshPoints gives the points that the faces use.
func meshPoints(file io.Reader, faces [][]int) (map[int]domain.Point, error) {
	needed := usedLabels(faces)
	list, err := openMeshList("points", file)
	if err != nil {
		return nil, err
	}
	places := make(map[int]domain.Point, len(needed))
	for label := 0; label < list.count && err == nil; label++ {
		if needed[label] {
			places[label], err = list.point()
		} else {
			err = list.skip(1)
		}
	}
	if err != nil {
		return nil, err
	}
	if len(places) < len(needed) {
		return nil, fmt.Errorf("mesh file points: the faces use the point with the label %d, expected 0 to %d", slices.Max(slices.Collect(maps.Keys(needed))), list.count-1)
	}
	return places, list.end()
}

// meshList reads an ASCII list of a mesh, "count ( entry entry ... )". Each entry ends
// with a bracket: "(x y z)" for a point and "4(a b c d)" for a face.
type meshList struct {
	name  string
	in    *bufio.Reader
	count int
	read  int
}

var binaryFormat = regexp.MustCompile(`format\s+binary`)

func openMeshList(name string, file io.Reader) (*meshList, error) {
	list := &meshList{name: name, in: bufio.NewReaderSize(file, 1<<16)}
	header, err := list.in.ReadString('}')
	if err != nil || !strings.Contains(header, "FoamFile") || binaryFormat.MatchString(header) {
		return nil, fmt.Errorf("mesh file %s: got the start %.80q (%v), expected a FoamFile header with the format ascii", name, header, err)
	}
	start, err := list.in.ReadString('(')
	words := strings.Fields(strings.TrimSuffix(start, "(")) // the last word: a comment can be before the number
	if err != nil || len(words) == 0 {
		return nil, fmt.Errorf("mesh file %s: got %.80q (%v), expected the number of entries and a \"(\"", name, start, err)
	}
	if list.count, err = strconv.Atoi(words[len(words)-1]); err != nil || list.count < 0 {
		return nil, fmt.Errorf("mesh file %s: got %q, expected the number of entries", name, words[len(words)-1])
	}
	return list, nil
}

// entry gives the numbers in the brackets of the next entry.
func (l *meshList) entry() ([]string, error) {
	text, err := l.in.ReadSlice(')')
	_, numbers, opened := strings.Cut(strings.TrimSuffix(string(text), ")"), "(")
	if err != nil || !opened {
		return nil, l.fault(string(text), err)
	}
	l.read++
	return strings.Fields(numbers), nil
}

func (l *meshList) fault(got string, err error) error {
	return fmt.Errorf("mesh file %s: got %.80q after %d entries (%v), expected %d entries with numbers in brackets and a \")\"", l.name, got, l.read, err, l.count)
}

// skip does not examine the entries, because almost all of a mesh is not on a patch.
func (l *meshList) skip(entries int) error {
	for range entries {
		if text, err := l.in.ReadSlice(')'); err != nil {
			return l.fault(string(text), err)
		}
		l.read++
	}
	return nil
}

func (l *meshList) labels() ([]int, error) {
	words, err := l.entry()
	if err != nil {
		return nil, err
	}
	labels := make([]int, len(words))
	for i, word := range words {
		if labels[i], err = strconv.Atoi(word); err != nil {
			return nil, l.fault(word, err)
		}
	}
	return labels, nil
}

func (l *meshList) point() (domain.Point, error) {
	var p domain.Point
	words, err := l.entry()
	if err != nil || len(words) != len(p) {
		return p, l.fault(strings.Join(words, " "), err)
	}
	for axis, word := range words {
		if p[axis], err = strconv.ParseFloat(word, 64); err != nil || !isFinite(p[axis]) {
			return p, l.fault(word, err)
		}
	}
	return p, nil
}

// end finds a list that has more entries than its number, or that was cut.
func (l *meshList) end() error {
	if text, err := l.in.ReadString(')'); err != nil || strings.TrimSpace(text) != ")" {
		return l.fault(text, err)
	}
	return nil
}
