// SPDX-License-Identifier: GPL-3.0-or-later

package studybook_test

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/foamlog"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

func TestSummaryHasNoPath(t *testing.T) {
	labels := map[string]string{
		"native 2612 /opt/of":                           "native 2612",
		"docker 2612 opencfd/openfoam-run:2612":         "docker 2612",
		"native 2612 /home/ana lee/openfoam/openfoam26": "native 2612",
	}
	for label, want := range labels {
		got := studybook.Summarize(pipeline.Report{RuntimeLabel: label, Version: foamrun.Version{API: 2612}}, study.Study{})
		if got.RuntimeLabel != want {
			t.Errorf("%q: got %q, want %q", label, got.RuntimeLabel, want)
		}
	}
}

// Package pipeline tests that Reason and Warnings have no path and no text of a log.
func TestSummaryNeverTakesTheDetail(t *testing.T) {
	got := studybook.Summarize(pipeline.Report{Outcome: pipeline.Failed, Warnings: []string{"layers: thin"},
		Stages: []pipeline.StageReport{{Outcome: pipeline.Failed, Reason: "checkMesh does not accept the mesh",
			Detail: "/home/ana/secret", Fatal: &foamlog.Fatal{Message: "/home/ana/secret"}}}}, study.Study{})
	raw, err := json.Marshal(got)
	if err != nil || strings.Contains(string(raw), "secret") {
		t.Errorf("got %s, %v; want no detail", raw, err)
	}
	if got.Reason != "checkMesh does not accept the mesh" || !slices.Equal(got.Warnings, []string{"layers: thin"}) {
		t.Errorf("got %q and %q, want the reason and the warnings", got.Reason, got.Warnings)
	}
}

func TestSummaryTakesTheFirstStageWithTheOutcome(t *testing.T) {
	first, second := &study.Source{Kind: study.SourcePatch, ID: "F0001"}, &study.Source{Kind: study.SourceField, ID: "mesh"}
	values := []pipeline.ReportedValue{{Name: "b", Value: 2}, {Name: "a", Value: 1}}
	report := pipeline.Report{StudyDigest: "d", Fingerprint: "f", Outcome: pipeline.NotConverged, Values: values,
		Stages: []pipeline.StageReport{
			{Outcome: pipeline.Complete},
			{Outcome: pipeline.NotConverged, Reason: "one", Source: first},
			{Outcome: pipeline.NotConverged, Reason: "two", Source: second},
		}}
	got := studybook.Summarize(report, study.Study{})
	if got.Reason != "one" || !reflect.DeepEqual(got.Source, first) || got.Source == first {
		t.Errorf("got %q and %v, want a copy of the first source", got.Reason, got.Source)
	}
	if got.StudyDigest != "d" || got.Fingerprint != "f" || got.Outcome != pipeline.NotConverged || !reflect.DeepEqual(got.Values, values) {
		t.Errorf("got %+v, want the numbers of the report in their order", got)
	}
}

// The numbers stay in Pa, so a different program needs no table of units.
func TestSummaryHasTheUnitForTheDisplay(t *testing.T) {
	of := study.Study{Conditions: []study.Condition{{Kind: study.ConditionPressureOutlet, Value: study.Quantity{Value: 2, Unit: "bar"}}}}
	got := studybook.Summarize(pipeline.Report{Values: []pipeline.ReportedValue{{Name: "pressureDrop", Unit: "Pa", Value: 7}}}, of)
	if got.PressureUnit != "bar" || got.Values[0].Unit != "Pa" || got.Values[0].Value != 7 {
		t.Errorf("got %+v, want 7 Pa and the unit bar", got)
	}
}

func TestSummaryOfAReportWithoutStages(t *testing.T) {
	got := studybook.Summarize(pipeline.Report{Outcome: pipeline.Stopped, Values: []pipeline.ReportedValue{}, Warnings: []string{}}, study.Study{})
	if got.Reason != "" || got.Source != nil || got.Values != nil || got.Warnings != nil {
		t.Errorf("got %+v, want no reason, source, or lists", got)
	}
}
