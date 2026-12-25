// SPDX-License-Identifier: GPL-3.0-or-later

package study_test

import (
	"testing"

	"oblikovati.org/flow/flow/study"
)

// The condition on L0001 has the ID "L0002", which is also the ID of a patch. Only
// the code of a finding tells what its target is.
func TestRegimeSourceDecidesByTheCode(t *testing.T) {
	s := study.Study{Conditions: []study.Condition{{ID: "L0002", Patch: "L0001"}, {ID: "out", Patch: "L0002"}}}
	for _, c := range []struct {
		code, target string
		want         study.Source
	}{
		{"regime.turbulent", "L0002", study.Source{Kind: study.SourceCondition, ID: "L0002"}},
		{"regime.noGeometry", "L0002", study.Source{Kind: study.SourceCondition, ID: "out"}},
		{"regime.noGeometry", "L0001", study.Source{Kind: study.SourceCondition, ID: "L0002"}},
		{"regime.noGeometry", "L0003", study.Source{Kind: study.SourcePatch, ID: "L0003"}},
	} {
		got := s.RegimeSource(study.Finding{Code: c.code, Target: c.target})
		if got == nil || *got != c.want {
			t.Errorf("%s %s: got %v, want %v", c.code, c.target, got, c.want)
		}
	}
	if got := s.RegimeSource(study.Finding{Code: "regime.turbulent"}); got != nil {
		t.Errorf("got %v for an empty target, want no source", got)
	}
}
