// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"slices"
	"testing"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/study"
)

// rectangle is in the plane x = 0 for a lid, and along x for a face.
func rectangle(patch study.PatchID, corners [4]domain.Point) domain.Region {
	a, b, c, d := corners[0], corners[1], corners[2], corners[3]
	return domain.Region{Patch: patch, Triangles: [][3]domain.Point{{a, b, c}, {a, c, d}}, AreaM2: domain.PolygonArea(corners[:])}
}

// The rod F0001 comes out of the opening L0001. One half of it is in the fluid, and it
// also takes a part of the opening. The faces F0002 and L0002 have a real difference.
func TestFaceThroughAnOpeningGivesNoAreaFault(t *testing.T) {
	regions := []domain.Region{
		rectangle("F0001", [4]domain.Point{{-4, 0, 0.5}, {4, 0, 0.5}, {4, 1, 0.5}, {-4, 1, 0.5}}),
		rectangle("F0002", [4]domain.Point{{0, -2, -2}, {0, 2, -2}, {9, 2, -2}, {9, -2, -2}}),
		rectangle("F0003", [4]domain.Point{{20, 0, 0}, {21, 0, 0}, {21, 1, 0}, {20, 1, 0}}),
		rectangle("L0001", [4]domain.Point{{0, -2, -2}, {0, 2, -2}, {0, 2, 2}, {0, -2, 2}}),
		rectangle("L0002", [4]domain.Point{{9, -2, -2}, {9, 2, -2}, {9, 2, 2}, {9, -2, 2}}),
	}
	areas := map[study.PatchID]float64{"F0001": 4, "F0002": 40, "L0001": 14, "L0002": 13} // F0003 is dry
	compared := compareAreas(areas, regions)
	if faults := compared.faults; len(faults) != 2 || faults[0].patch != "L0002" || faults[1].patch != "F0002" {
		t.Errorf("got the faults %+v, want L0002 and then F0002", faults)
	}
	if want := []study.PatchID{"F0001", "L0001"}; !slices.Equal(compared.partial, want) {
		t.Errorf("got the patches %v without a value to compare with, want %v", compared.partial, want)
	}
}

func TestFaceOfAPatch(t *testing.T) {
	s := study.New("S1", "Box")
	s.BindFace("wall")
	s.AddOpening("side", 0)
	s.AddOpening("top", 2)
	for patch, want := range map[study.PatchID]string{
		"F0001": ` (CAD face "wall")`, "L0001": ` (loop 0 of the CAD face "side")`, "L0002": ` (loop 2 of the CAD face "top")`, "F0009": "",
	} {
		if got := faceOf(s, patch); got != want {
			t.Errorf("%s: got %q, want %q", patch, got, want)
		}
	}
	s.Domain = study.DomainFluidBody
	if got := faceOf(s, "L0001"); got != ` (CAD face "side")` {
		t.Errorf("got %q for a fluid body, want the face itself", got)
	}
}
