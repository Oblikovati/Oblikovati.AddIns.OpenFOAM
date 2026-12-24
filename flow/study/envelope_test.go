// SPDX-License-Identifier: GPL-3.0-or-later

package study_test

import (
	"bytes"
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

func TestDecodeRefusesANewerFormat(t *testing.T) {
	_, err := study.Decode([]byte(`{"format":2,"id":"S1"}`))
	if err == nil || !strings.Contains(err.Error(), "format 2") || !strings.Contains(err.Error(), "1") {
		t.Fatalf("got %v, want an error that names format 2 and format 1", err)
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
