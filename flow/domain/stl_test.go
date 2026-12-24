// SPDX-License-Identifier: GPL-3.0-or-later

package domain_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/study"
)

// fullDisk refuses each write.
type fullDisk struct{}

var errDiskFull = errors.New("disk full")

func (fullDisk) Write([]byte) (int, error) { return 0, errDiskFull }

func TestSTLHasNamedSolids(t *testing.T) {
	s, snap := pipeWithOpenings()
	surface := mustAssemble(t, s, snap)
	var first, second bytes.Buffer
	if err := errors.Join(domain.WriteSTL(&first, surface), domain.WriteSTL(&second, surface)); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(first.String(), "\n")
	for _, r := range surface.Regions {
		if !slices.Contains(lines, "solid "+string(r.Patch)) || !slices.Contains(lines, "endsolid "+string(r.Patch)) {
			t.Errorf("no solid block for %s", r.Patch)
		}
	}
	if !bytes.Equal(first.Bytes(), second.Bytes()) {
		t.Error("two writes of one surface are not equal")
	}
}

// The host does not promise an order of the faces, and an equal fingerprint must
// mean equal files.
func TestFilesDoNotDependOnTheFaceOrder(t *testing.T) {
	s, snap := pipeWithOpenings()
	swapped := snap
	swapped.Faces = slices.Clone(snap.Faces)
	slices.Reverse(swapped.Faces)
	if snap.Fingerprint() != swapped.Fingerprint() {
		t.Fatal("the fingerprint depends on the face order")
	}
	if !bytes.Equal(stlBytes(t, s, snap), stlBytes(t, s, swapped)) {
		t.Error("the STL file depends on the face order")
	}
	if !bytes.Equal(featureBytes(t, snap), featureBytes(t, swapped)) {
		t.Error("the OBJ file depends on the face order")
	}
}

func stlBytes(t *testing.T, s study.Study, snap domain.Snapshot) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := domain.WriteSTL(&out, mustAssemble(t, s, snap)); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func featureBytes(t *testing.T, snap domain.Snapshot) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := domain.WriteFeatureOBJ(&out, snap); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestSTLTextOfOneTriangle(t *testing.T) {
	corners := [3]domain.Point{{0, 0, 0}, {0.1, 0, 0}, {0, 1e-7, 0}}
	line := [3]domain.Point{{0, 0, 0}, {1, 0, 0}, {2, 0, 0}}
	surface := domain.Surface{Regions: []domain.Region{{Patch: "F0007", Triangles: [][3]domain.Point{corners, line}}}}
	var out bytes.Buffer
	if err := domain.WriteSTL(&out, surface); err != nil {
		t.Fatal(err)
	}
	want := `solid F0007
facet normal 0 0 1
outer loop
vertex 0 0 0
vertex 0.1 0 0
vertex 0 1e-07 0
endloop
endfacet
facet normal 0 0 0
outer loop
vertex 0 0 0
vertex 1 0 0
vertex 2 0 0
endloop
endfacet
endsolid F0007
`
	if out.String() != want {
		t.Fatalf("got\n%s\nwant\n%s", out.String(), want)
	}
}

// snappyHexMesh makes a corner of each point with more than 2 feature edges. An
// edge that two faces share must therefore be in the file one time only.
func TestFeatureEdgesAreWrittenOneTime(t *testing.T) {
	var out bytes.Buffer
	if err := domain.WriteFeatureOBJ(&out, flowtest.PipeSnapshot(0.010, 0.014, 0.1, 16)); err != nil {
		t.Fatal(err)
	}
	// 4 circles with 16 corners each. The seams of the two sides are no features.
	points, lines := strings.Count(out.String(), "v "), strings.Count(out.String(), "l ")
	if points != 64 || lines != 64 {
		t.Fatalf("got %d points and %d lines, want 64 and 64", points, lines)
	}
}

func TestFeatureTextOfOneTriangle(t *testing.T) {
	face := domain.Face{Key: "a", Vertices: []domain.Point{{0, 0, 0}, {0.5, 0, 0}, {0, 0.5, 0}}, Triangles: [][3]int{{0, 1, 2}}}
	var out bytes.Buffer
	if err := domain.WriteFeatureOBJ(&out, domain.Snapshot{Faces: []domain.Face{face}}); err != nil {
		t.Fatal(err)
	}
	if want := "v 0 0 0\nv 0.5 0 0\nv 0 0.5 0\nl 1 2\nl 2 3\nl 3 1\n"; out.String() != want {
		t.Fatalf("got %q, want %q", out.String(), want)
	}
}

func TestWritersReportAnError(t *testing.T) {
	s, snap := pipeWithOpenings()
	if err := domain.WriteSTL(fullDisk{}, mustAssemble(t, s, snap)); !errors.Is(err, errDiskFull) {
		t.Errorf("WriteSTL: got %v", err)
	}
	if err := domain.WriteFeatureOBJ(fullDisk{}, snap); !errors.Is(err, errDiskFull) {
		t.Errorf("WriteFeatureOBJ: got %v", err)
	}
	snap.Faces[0].Triangles = nil
	checkError(t, domain.WriteFeatureOBJ(&bytes.Buffer{}, snap), "bore", "no triangles")
}
