// SPDX-License-Identifier: GPL-3.0-or-later

package study_test

import (
	"testing"

	"oblikovati.org/flow/flow/study"
)

func TestConditionOnAPatch(t *testing.T) {
	s := study.Study{Conditions: []study.Condition{{ID: "in", Patch: "L0001"}, {ID: "out", Patch: "L0002"}, {ID: "again", Patch: "L0002"}}}
	for patch, want := range map[study.PatchID]string{"L0001": "in", "L0002": "out", "F0001": "", "": ""} {
		got, found := s.ConditionOn(patch)
		if got.ID != want || found != (want != "") {
			t.Errorf("%q: got the condition %+v (found: %v), want the ID %q", patch, got, found, want)
		}
	}
	if _, found := (study.Study{}).ConditionOn("L0001"); found {
		t.Error("got a condition of a study without one")
	}
}
