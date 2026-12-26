// SPDX-License-Identifier: GPL-3.0-or-later

package study_test

import (
	"bytes"
	"errors"
	"math"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/study"
)

func TestEncodeDecodeKeepsTheStudy(t *testing.T) {
	s := pipeStudy()
	s.BindFace("face-wall")
	s.Conditions[0].Direction = [3]float64{0, 0, 1}
	raw, err := study.Encode(s)
	if err != nil {
		t.Fatal(err)
	}
	got, err := study.Decode(raw)
	if err != nil || !reflect.DeepEqual(got, s) {
		t.Fatalf("got %+v, %v; want %+v", got, err, s)
	}
}

// The study format stays 1, so a study without a witness has no new field.
func TestEncodeKeepsTheWitness(t *testing.T) {
	s := pipeStudy()
	s.SetWitness("L0002", study.LoopWitness{CenterM: [3]float64{0.1, 0, 0}, AreaM2: 7.8e-05, Holes: 2})
	raw, err := study.Encode(s)
	if err != nil {
		t.Fatal(err)
	}
	if text := string(raw); !strings.Contains(text, `"loop":1,"witness":{"centerM":[0.1,0,0],"areaM2":0.000078,"holes":2}`) || strings.Count(text, "witness") != 1 {
		t.Errorf("got %s, want one witness", text)
	}
	if got, err := study.Decode(raw); err != nil || !reflect.DeepEqual(got, s) {
		t.Errorf("got %+v, %v; want %+v", got, err, s)
	}
}

func TestDecodeRefusesANewerFormat(t *testing.T) {
	_, err := study.Decode([]byte(`{"format":2,"id":"S1"}`))
	if err == nil || !strings.Contains(err.Error(), "format 2") || !strings.Contains(err.Error(), "1") {
		t.Fatalf("got %v, want an error that names format 2 and format 1", err)
	}
	if newer, isNewer := errors.AsType[study.NewerFormatError](err); !isNewer || newer != (study.NewerFormatError{Found: 2, Supported: 1}) {
		t.Errorf("got %#v, want a NewerFormatError for 2", err)
	}
	if _, err := study.Decode([]byte(`{"format":0}`)); err == nil || errors.As(err, new(study.NewerFormatError)) {
		t.Errorf("got %v for format 0, want an error that is not about a newer Flow", err)
	}
}

func TestDecodeRefusesBadInput(t *testing.T) {
	cases := []struct{ raw, part string }{
		{`{"format":2,"newField":true}`, "format 2"},
		{`{"id":"S1"}`, "format 0"},
		{`{"format":1,"colour":"red"}`, "colour"},
		{`{"format":1,"mesh":{"cells":3}}`, "cells"},
		{`{"format":1} {"format":1}`, "JSON"},
		{`not json`, "JSON"},
	}
	for _, c := range cases {
		if _, err := study.Decode([]byte(c.raw)); err == nil || !strings.Contains(err.Error(), c.part) {
			t.Errorf("%s: got %v, want an error with %q", c.raw, err, c.part)
		}
	}
}

func TestEncodeRefusesANumberThatIsNotFinite(t *testing.T) {
	s := pipeStudy()
	s.Fluid.DensityKgM3 = math.NaN()
	if _, err := study.Encode(s); err == nil || !strings.Contains(err.Error(), "S1") {
		t.Errorf("got %v, want an error that names the study", err)
	}
	if got := s.Digest(); got != "" {
		t.Errorf("got digest %q, want none", got)
	}
}

// A name does not change the flow, so a result stays valid after a new name.
func TestDigestHasNoName(t *testing.T) {
	s, renamed := pipeStudy(), pipeStudy()
	renamed.Name = "A different name"
	if s.Digest() != renamed.Digest() {
		t.Errorf("got the digests %s and %s, want equal ones", s.Digest(), renamed.Digest())
	}
	if renamed.Name != "A different name" {
		t.Errorf("got the name %q after the digest, want no change", renamed.Name)
	}
}

// Flow gives an ID to each wall when a run starts. The IDs change neither the flow nor the walls.
func TestDigestHasNoNamesOfDefaultWalls(t *testing.T) {
	s := study.New("S1", "Pipe")
	before := s.Digest()
	s.BindFace("bore")
	slip := s.BindFace("outer")
	if got := s.Digest(); got != before {
		t.Error("the digest changed with the ID of a wall without a condition")
	}
	s.Conditions = []study.Condition{{ID: "slip", Kind: study.ConditionSlipWall, Patch: slip}}
	moved := s
	moved.Faces = []study.PatchBinding{{Patch: "F0001", FaceKey: "outer"}, {Patch: slip, FaceKey: "bore"}}
	if s.Digest() == before || s.Digest() == moved.Digest() {
		t.Error("the digest is the same for a different condition or a different face")
	}
}

func TestDigestFollowsTheStudy(t *testing.T) {
	s, same, other := pipeStudy(), pipeStudy(), pipeStudy()
	other.Conditions[0].Value.Value *= 2
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(s.Digest()) {
		t.Fatalf("got %q, want 64 hex digits", s.Digest())
	}
	if s.Digest() != same.Digest() || s.Digest() == other.Digest() {
		t.Fatalf("got %s, %s, %s", s.Digest(), same.Digest(), other.Digest())
	}
}

func TestRemovedListsEncodeAsAbsentLists(t *testing.T) {
	s, emptied := study.New("S1", "Pipe"), study.New("S1", "Pipe")
	emptied.RemoveOpening(emptied.AddOpening("face-a", 1))
	emptied.NextLid = 0
	want, _ := study.Encode(s)
	got, err := study.Encode(emptied)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("got %s, %v; want %s", got, err, want)
	}
}

var badIDCases = []struct {
	raw   string
	parts []string
}{
	{`{"format":1,"faces":[{"patch":"F0002"}],"nextFace":1}`, []string{"F0002", "nextFace 1"}},
	{`{"format":1,"openings":[{"patch":"L0001"}]}`, []string{"L0001", "nextLid 0"}},
	{`{"format":1,"conditions":[{"patch":"L0003"}],"nextLid":2}`, []string{"L0003", "nextLid 2"}},
	{`{"format":1,"conditions":[{"patch":"F0001"}]}`, []string{"F0001", "nextFace 0"}},
	{`{"format":1,"faces":[{"patch":"L0001"}],"nextFace":1,"nextLid":1}`, []string{"L0001", "F0001"}},
	{`{"format":1,"openings":[{"patch":"F0001"}],"nextFace":1,"nextLid":1}`, []string{"F0001", "L0001"}},
	{`{"format":1,"faces":[{"patch":"F1"}],"nextFace":1}`, []string{"F1", "F0001"}},
	{`{"format":1,"faces":[{"patch":"F00001"}],"nextFace":1}`, []string{"F00001", "F0001"}},
	{`{"format":1,"faces":[{"patch":"F0000"}]}`, []string{"F0000", "F0001"}},
	{`{"format":1,"openings":[{"patch":"L000x"}],"nextLid":1}`, []string{"L000x", "L0001"}},
	{`{"format":1,"openings":[{"patch":""}]}`, []string{`""`, "L0001"}},
	{`{"format":1,"nextFace":-1}`, []string{"nextFace -1"}},
	{`{"format":1,"nextLid":-2}`, []string{"nextLid -2"}},
}

func TestDecodeRefusesAWrongPatchID(t *testing.T) {
	for _, c := range badIDCases {
		_, err := study.Decode([]byte(c.raw))
		for _, part := range c.parts {
			if err == nil || !strings.Contains(err.Error(), part) {
				t.Errorf("%s: got %v, want an error with %q", c.raw, err, part)
			}
		}
	}
}

func TestDecodeAcceptsIDsUpToTheCounters(t *testing.T) {
	raw := `{"format":1,"faces":[{"patch":"F10000"}],"openings":[{"patch":"L0002"}],` +
		`"conditions":[{"patch":"elsewhere"}],"nextFace":10000,"nextLid":2}`
	if _, err := study.Decode([]byte(raw)); err != nil {
		t.Fatal(err)
	}
}

func TestLocalMeshSizeAffectsDigestAndChecks(t *testing.T) {
	s := pipeStudy()
	bore := s.BindFace("bore")
	base := s.Digest()
	s.Mesh.LocalSizes = []study.LocalMeshSize{{ID: "M1", Name: "Bore", Patches: []study.PatchID{bore}, Level: 2}}
	if s.Digest() == base {
		t.Fatal("adding LocalMeshSize did not change Digest")
	}
	if findings := study.Check(s); len(findings) != 0 {
		t.Fatalf("valid LocalMeshSize got findings %+v", findings)
	}
	// Duplicate ID, empty ID, empty patches, unknown patch, and out-of-range level all report CodeMeshRange.
	bad := pipeStudy()
	bad.BindFace("bore")
	bad.Mesh.LocalSizes = []study.LocalMeshSize{
		{ID: "", Patches: []study.PatchID{"F0001"}, Level: 2},
		{ID: "M1", Patches: nil, Level: 0},
		{ID: "M1", Patches: []study.PatchID{"F9999"}, Level: 7},
	}
	findings := study.Check(bad)
	if len(findings) < 5 {
		t.Fatalf("expected >=5 findings for invalid local sizes, got %+v", findings)
	}
	for _, f := range findings {
		if f.Code != study.CodeMeshRange {
			t.Errorf("got code %q for %+v, want %q", f.Code, f, study.CodeMeshRange)
		}
	}
}
