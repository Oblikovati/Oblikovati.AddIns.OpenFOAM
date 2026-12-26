// SPDX-License-Identifier: GPL-3.0-or-later

package domain_test

import (
	"bytes"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/domain"
)

func TestReadSTLGivesTheRegionsOfWriteSTL(t *testing.T) {
	s, snap := pipeWithOpenings()
	surface := mustAssemble(t, s, snap)
	got, err := domain.ReadSTL(bytes.NewReader(stlBytes(t, s, snap)))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(surface.Regions) {
		t.Fatalf("got %d regions, want %d", len(got), len(surface.Regions))
	}
	for i, want := range surface.Regions {
		if got[i].Patch != want.Patch || !reflect.DeepEqual(got[i].Triangles, want.Triangles) || math.Abs(got[i].AreaM2-want.AreaM2) > 1e-12*want.AreaM2 {
			t.Errorf("%s: the region is not equal after a write and a read", want.Patch)
		}
	}
}

const oneFacet = "solid L0001\nfacet normal 0 0 1\nouter loop\nvertex 0 0 0\nvertex 1 0 0\nvertex 0 1 0\nendloop\nendfacet\nendsolid L0001\n"

func TestReadSTLRefusesACutOrWrongFile(t *testing.T) {
	inFacet, _, _ := strings.Cut(oneFacet, "endloop")
	if got, err := domain.ReadSTL(strings.NewReader(oneFacet)); err != nil || len(got) != 1 || got[0].AreaM2 != 0.5 {
		t.Fatalf("got %+v and the error %v, want one region of 0.5 m2", got, err)
	}
	for name, text := range map[string]string{
		"empty":              "",
		"cut after a facet":  strings.TrimSuffix(oneFacet, "endsolid L0001\n"),
		"cut in a facet":     inFacet,
		"other end":          strings.Replace(oneFacet, "endsolid L0001", "endsolid L0002", 1),
		"solid without name": strings.Replace(oneFacet, "solid L0001", "solid", 1),
		"two numbers":        strings.Replace(oneFacet, "vertex 1 0 0", "vertex 1 0", 1),
		"no number":          strings.Replace(oneFacet, "vertex 1 0 0", "vertex 1 0 x", 1),
		"no finite number":   strings.Replace(oneFacet, "vertex 1 0 0", "vertex 1 0 inf", 1),
		"four corners":       strings.Replace(oneFacet, "endloop", "vertex 1 1 0\nendloop", 1),
		"no solid":           "facet normal 0 0 1\n",
	} {
		if got, err := domain.ReadSTL(strings.NewReader(text)); err == nil || !strings.Contains(err.Error(), "expected") || got != nil {
			t.Errorf("%s: got %+v and the error %v, want an error with the expected form", name, got, err)
		}
	}
}

type brokenDisk struct{}

func (brokenDisk) Read([]byte) (int, error) { return 0, errDiskBroken }

var errDiskBroken = errors.New("disk broken")

func TestReadSTLGivesTheReadError(t *testing.T) {
	if _, err := domain.ReadSTL(brokenDisk{}); !errors.Is(err, errDiskBroken) {
		t.Fatalf("got %v, want the error of the disk", err)
	}
}

func TestPlaneDistance(t *testing.T) {
	origin, normal := domain.Point{1, 0, 0}, domain.Point{0, 3, 4}
	for p, want := range map[domain.Point]float64{{9, 0, 0}: 0, {1, 5, 0}: 3, {1, 0, -5}: 4} {
		if got := domain.PlaneDistance(p, origin, normal); math.Abs(got-want) > 1e-15 {
			t.Errorf("%v: got %g, want %g", p, got, want)
		}
	}
}
