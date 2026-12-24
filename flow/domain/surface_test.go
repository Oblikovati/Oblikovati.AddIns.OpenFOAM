// SPDX-License-Identifier: GPL-3.0-or-later

package domain_test

import (
	"slices"
	"testing"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/study"
)

func pipeWithOpenings() (study.Study, domain.Snapshot) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
	s := study.New("S1", "Pipe")
	for _, f := range snap.Faces {
		s.BindFace(f.Key)
	}
	s.AddOpening("end-0", 1)
	s.AddOpening("end-1", 1)
	return s, snap
}

func mustAssemble(t *testing.T, s study.Study, snap domain.Snapshot) domain.Surface {
	t.Helper()
	surface, err := domain.Assemble(s, snap)
	if err != nil {
		t.Fatal(err)
	}
	return surface
}

func patches(surface domain.Surface) []study.PatchID {
	var ids []study.PatchID
	for _, r := range surface.Regions {
		ids = append(ids, r.Patch)
	}
	return ids
}

func TestAssembleGivesOneRegionForEachFace(t *testing.T) {
	s, snap := pipeWithOpenings()
	surface := mustAssemble(t, s, snap)
	want := []study.PatchID{"F0001", "F0002", "F0003", "F0004", "L0001", "L0002"}
	if got := patches(surface); !slices.Equal(got, want) {
		t.Fatalf("got the regions %v, want %v", got, want)
	}
	for i, f := range snap.Faces {
		r := surface.Regions[i]
		if r.AreaM2 != domain.Area(f) || len(r.Triangles) != len(f.Triangles) {
			t.Errorf("region %s has the area %g, want %g of face %q", r.Patch, r.AreaM2, domain.Area(f), f.Key)
		}
	}
	for i, key := range []string{"end-0", "end-1"} {
		if got, want := surface.Regions[4+i].AreaM2, domain.Area(mustLid(t, faceByKey(t, snap, key), 1)); got != want {
			t.Errorf("lid %d has the area %g, want %g", i, got, want)
		}
	}
	if surface.Min != (domain.Point{0, -0.007, -0.007}) || surface.Max != (domain.Point{0.1, 0.007, 0.007}) {
		t.Errorf("got the box %v to %v", surface.Min, surface.Max)
	}
}

func TestFaceAsOpeningOfAFluidBody(t *testing.T) {
	s := study.New("S1", "Fluid")
	s.Domain = study.DomainFluidBody
	s.BindFace("side")
	s.AddOpening("end-0", 0)
	s.AddOpening("end-1", 0)
	snap := flowtest.FluidCylinder(0.010, 0.100, 64)
	want := []study.PatchID{"F0001", "L0001", "L0002"}
	if got := patches(mustAssemble(t, s, snap)); !slices.Equal(got, want) {
		t.Fatalf("got the regions %v, want %v", got, want)
	}
	s.BindFace("end-0")
	if got := patches(mustAssemble(t, s, snap)); !slices.Equal(got, want) {
		t.Fatalf("got the regions %v for a bound opening, want %v", got, want)
	}
}

func TestAssembleNamesAMissingFaceKey(t *testing.T) {
	s, snap := pipeWithOpenings()
	s.BindFace("lost-face")
	_, err := domain.Assemble(s, snap)
	checkError(t, err, "lost-face", "F0005")

	s, snap = pipeWithOpenings()
	s.AddOpening("lost-opening", 1)
	_, err = domain.Assemble(s, snap)
	checkError(t, err, "lost-opening", "L0003")
}

func TestAssembleRefusesAWrongPatchMap(t *testing.T) {
	cases := []struct {
		name   string
		change func(*study.Study, *domain.Snapshot)
		parts  []string
	}{
		{"face without a patch", func(s *study.Study, _ *domain.Snapshot) { s.Faces = s.Faces[1:] }, []string{"bore", "patch ID"}},
		{"patch used twice", func(s *study.Study, _ *domain.Snapshot) { s.Faces[1].Patch = "F0001" }, []string{"F0001", "one time"}},
		{"face bound twice", func(s *study.Study, _ *domain.Snapshot) { s.Faces[1].FaceKey = "bore" }, []string{"bore", "F0001", "F0002"}},
		{"equal face keys", func(_ *study.Study, snap *domain.Snapshot) { snap.Faces[1].Key = "bore" }, []string{"bore", "one time"}},
		{"no faces", func(_ *study.Study, snap *domain.Snapshot) { snap.Faces = nil }, []string{"no faces"}},
		{"unknown loop", func(s *study.Study, _ *domain.Snapshot) { s.Openings[1].Loop = 5 }, []string{"L0002", "loop 5"}},
		{"wrong facets", func(_ *study.Study, snap *domain.Snapshot) { snap.Faces[0].Triangles[0][0] = -1 }, []string{"F0001", "bore", "-1"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, snap := pipeWithOpenings()
			c.change(&s, &snap)
			_, err := domain.Assemble(s, snap)
			checkError(t, err, c.parts...)
		})
	}
}
