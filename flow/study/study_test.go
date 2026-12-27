// SPDX-License-Identifier: GPL-3.0-or-later

package study_test

import (
	"reflect"
	"slices"
	"testing"

	"oblikovati.org/flow/flow/study"
)

func TestNewHasTheDefaults(t *testing.T) {
	s := study.New("S1", "Pipe")
	mesh := study.MeshRequest{CellsAcrossOpening: 12, SurfaceLevel: 1, Layers: 3, LayerGrowth: 1.2, MaxCells: 2000000}
	stop := study.StopRules{MaxIterations: 2000, StableWindow: 50, ResidualTarget: 1e-6, StableTolerance: 1e-3}
	if s.Format != study.EnvelopeFormat || s.ID != "S1" || s.Name != "Pipe" || s.Domain != study.DomainInternal {
		t.Errorf("got %+v", s)
	}
	if !reflect.DeepEqual(s.Mesh, mesh) || s.Stop != stop {
		t.Errorf("got %+v and %+v, want %+v and %+v", s.Mesh, s.Stop, mesh, stop)
	}
}

func TestBindFaceReturnsThePresentID(t *testing.T) {
	s := study.New("S1", "Pipe")
	got := []study.PatchID{s.BindFace("face-a"), s.BindFace("face-b"), s.BindFace("face-a")}
	if !slices.Equal(got, []study.PatchID{"F0001", "F0002", "F0001"}) || len(s.Faces) != 2 {
		t.Fatalf("got %v with faces %v", got, s.Faces)
	}
}

func TestKindOfAPatchID(t *testing.T) {
	var s study.Study
	for id, want := range map[study.PatchID]study.PatchKind{
		s.BindFace("a"): study.PatchFace, s.AddOpening("a", 1): study.PatchOpening, "L12345": study.PatchOpening,
		"": "", "L": "", "L1": "", "L0000": "", "Lid": "", "background": "", "X0001": "",
	} {
		if got := id.Kind(); got != want {
			t.Errorf("%q: got the kind %q, want %q", id, got, want)
		}
	}
}

func TestPatchIDIsNeverUsedAgain(t *testing.T) {
	s := study.New("S1", "Pipe")
	first := s.AddOpening("face-a", 1)
	s.RemoveOpening(first)
	if second := s.AddOpening("face-a", 1); first != "L0001" || second != "L0002" {
		t.Fatalf("got %s then %s, want L0001 then L0002", first, second)
	}
}

func TestAddOpeningReturnsThePresentIDForTheSameLoop(t *testing.T) {
	s := study.New("S1", "Pipe")
	got := []study.PatchID{s.AddOpening("face-a", 1), s.AddOpening("face-a", 2), s.AddOpening("face-a", 1)}
	if !slices.Equal(got, []study.PatchID{"L0001", "L0002", "L0001"}) || len(s.Openings) != 2 {
		t.Fatalf("got %v with openings %v", got, s.Openings)
	}
}

func TestOpeningOfAWholeFaceHasNoFaceBinding(t *testing.T) {
	s := study.New("S1", "Body")
	if got := s.AddOpening("face-a", 0); got != "L0001" || len(s.Faces) != 0 {
		t.Fatalf("got %s with faces %v, want L0001 and no face", got, s.Faces)
	}
}

func TestSetWitnessIsForOneOpening(t *testing.T) {
	s := study.New("S1", "Pipe")
	first, second := s.AddOpening("face-a", 1), s.AddOpening("face-a", 2)
	want := study.LoopWitness{CenterM: [3]float64{0.01, 0, 0}, AreaM2: 7.8e-5}
	s.SetWitness(second, study.LoopWitness{AreaM2: 1})
	s.SetWitness(second, want)
	s.SetWitness("L0099", study.LoopWitness{AreaM2: 2})
	if s.Openings[0].Patch != first || s.Openings[0].Witness != nil {
		t.Errorf("got the witness %v for %s, want none", s.Openings[0].Witness, first)
	}
	if got := s.Openings[1].Witness; got == nil || *got != want {
		t.Errorf("got the witness %v for %s, want %v", got, second, want)
	}
}

func TestRemoveOpeningKeepsTheOtherOpenings(t *testing.T) {
	s := study.New("S1", "Pipe")
	first := s.AddOpening("face-a", 1)
	s.AddOpening("face-b", 1)
	s.RemoveOpening(first)
	s.RemoveOpening("L0099")
	want := []study.Opening{{Patch: "L0002", FaceKey: "face-b", Loop: 1}}
	if !slices.Equal(s.Openings, want) {
		t.Fatalf("got %v, want %v", s.Openings, want)
	}
}
