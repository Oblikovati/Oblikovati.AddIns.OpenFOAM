// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"oblikovati.org/flow/flow/foamlog"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

func completeReport() pipeline.Report {
	return pipeline.Report{
		Format: pipeline.ReportFormat, StudyDigest: "d1", Fingerprint: "f1", RuntimeLabel: "native 2612 /opt/of", Version: foamrun.Version{API: 2612, Patch: 1},
		Stages: []pipeline.StageReport{{Stage: pipeline.StageMesh, Outcome: pipeline.Complete}},
		Values: []pipeline.ReportedValue{{Name: "pressureDrop", Unit: "Pa", Definition: "inlet minus outlet", Value: 0.5, Outcome: pipeline.Complete}},
		Mesh: foamlog.MeshReport{OK: true, Cells: 100, FailedChecks: []string{"***check"},
			Layers: []foamlog.LayerRow{{Patch: "F0001", Faces: 10, Requested: 3, Obtained: 2.5, ThicknessPercent: 90}}},
		Ranks: 2, SurfaceCellM: 0.0005, DryPatches: []study.PatchID{"F0002"}, Warnings: []string{"layers: thin"}, Outcome: pipeline.Complete,
	}
}

// failedReport has no values and no lists, which are [] and not null.
func failedReport() pipeline.Report {
	fatal := &foamlog.Fatal{Kind: "FATAL IO ERROR", Message: "bad entry", File: "0/U", Line: 7}
	return pipeline.Report{
		Format: pipeline.ReportFormat, StudyDigest: "d1", RuntimeLabel: "native 2612 /opt/of", Version: foamrun.Version{API: 2612},
		Stages:  []pipeline.StageReport{{Stage: pipeline.StageSolve, Outcome: pipeline.Failed, Reason: "bad entry", Source: &study.Source{Kind: study.SourceCondition, ID: "inlet"}, Fatal: fatal}},
		Outcome: pipeline.Failed,
	}
}

// The JSON of a report is a contract for scripts and for the add-in.
func TestReportJSON(t *testing.T) {
	for name, report := range map[string]pipeline.Report{"complete": completeReport(), "failed": failedReport()} {
		raw, err := json.Marshal(report)
		if err != nil {
			t.Fatal(err)
		}
		var got bytes.Buffer
		if err := json.Indent(&got, raw, "", "  "); err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join("testdata", "report-"+name+".json"))
		if err != nil || got.String()+"\n" != string(want) {
			t.Errorf("%s: %v\ngot  %s\nwant %s", name, err, got.String(), want)
		}
	}
}

func TestReportHasATypedSource(t *testing.T) {
	for want, source := range map[string]*study.Source{
		`"source":{"kind":"condition","id":"inlet"}`: {Kind: study.SourceCondition, ID: "inlet"},
		`"source":null`: nil,
	} {
		raw, err := json.Marshal(pipeline.StageReport{Source: source})
		if err != nil || !bytes.Contains(raw, []byte(want)) {
			t.Errorf("got %s and the error %v, want %s in it", raw, err, want)
		}
	}
}

func TestStageTextHasTheReasonAndTheDetail(t *testing.T) {
	for want, stage := range map[string]pipeline.StageReport{
		"":             {},
		"why":          {Reason: "why"},
		"the log line": {Detail: "the log line"},
		"why: line":    {Reason: "why", Detail: "line"},
	} {
		if got := stage.Text(); got != want {
			t.Errorf("got %q for %+v, want %q", got, stage, want)
		}
	}
}
