// SPDX-License-Identifier: GPL-3.0-or-later

package studybook_test

import (
	"context"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/flowtest"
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
		"/home/ana/of":                                  "(folder) 2612",
	}
	for label, want := range labels {
		got := studybook.Summarize(pipeline.Report{RuntimeLabel: label, Version: foamrun.Version{API: 2612}})
		if got.RuntimeLabel != want {
			t.Errorf("%q: got %q, want %q", label, got.RuntimeLabel, want)
		}
	}
}

func TestSummaryReplacesEachPathInReasonAndWarnings(t *testing.T) {
	cases := map[string]string{
		"the lock file /home/ana/cases/S1.lock stays, and more": "the lock file (folder) stays, and more",
		`program ["/opt/of/etc/openfoam" "blockMesh"] failed`:   `program ["(folder)" "blockMesh"] failed`,
		`open C:\Users\Ana Lee\AppData\cases\S1\log: denied`:    "open (folder): denied",
		"mkdir ~/cases/S1: denied":                              "mkdir (folder): denied",
		"connect unix:///var/run/docker.sock: refused":          "connect unix:(folder): refused",
		"-v /home/ana/S1:/work":                                 "-v (folder):(folder)",
		`share \\server\ana\S1 is gone`:                         "share (folder) is gone",
		"the flow is 2 m3/s in 0/U with 3 kg/m3, a / b":         "the flow is 2 m3/s in 0/U with 3 kg/m3, a / b",
		"first fault\nsecond fault":                             "first fault; second fault",
	}
	for text, want := range cases {
		got := studybook.Summarize(failedReport(text))
		if got.Reason != want || !slices.Equal(got.Warnings, []string{want}) {
			t.Errorf("got %q and %q, want %q", got.Reason, got.Warnings, want)
		}
	}
}

func failedReport(text string) pipeline.Report {
	return pipeline.Report{Outcome: pipeline.Failed, Warnings: []string{text},
		Stages: []pipeline.StageReport{{Outcome: pipeline.Failed, Reason: text}}}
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
	got := studybook.Summarize(report)
	if got.Reason != "one" || !reflect.DeepEqual(got.Source, first) || got.Source == first {
		t.Errorf("got %q and %v, want a copy of the first source", got.Reason, got.Source)
	}
	if got.StudyDigest != "d" || got.Fingerprint != "f" || got.Outcome != pipeline.NotConverged || !reflect.DeepEqual(got.Values, values) {
		t.Errorf("got %+v, want the numbers of the report in their order", got)
	}
}

func TestSummaryOfAReportWithoutStages(t *testing.T) {
	got := studybook.Summarize(pipeline.Report{Outcome: pipeline.Stopped, Values: []pipeline.ReportedValue{}, Warnings: []string{}})
	if got.Reason != "" || got.Source != nil || got.Values != nil || got.Warnings != nil {
		t.Errorf("got %+v, want no reason, source, or lists", got)
	}
}

// The reasons with text of a log come from package pipeline, so these tests run it.
func TestSummaryHasNoTextOfALog(t *testing.T) {
	const secret = "user ana in /home/ana/secret"
	fatal := "--> FOAM FATAL ERROR:\n" + secret + "\n\nFOAM exiting\n"
	cases := map[string]struct {
		program string
		script  flowtest.Script
		want    string
	}{
		"exit code":  {"blockMesh", flowtest.Script{Log: secret + "\nmore\n", Exit: foamrun.Exit{Code: 3}}, "blockMesh ended with the exit code 3"},
		"no end":     {"blockMesh", flowtest.Script{Log: secret + "\n"}, "the log of blockMesh stops before its end"},
		"fatal":      {"blockMesh", flowtest.Script{Log: fatal}, "blockMesh ends with FATAL ERROR"},
		"mesh check": {"checkMesh", flowtest.Script{Log: "***" + secret + "\nFailed 1 mesh checks.\n\nEnd\n"}, "checkMesh does not accept the mesh"},
		"bad line":   {"checkMesh", flowtest.Script{Log: "cells: ana\nMesh OK.\nEnd\n"}, "the result of checkMesh cannot be read"},
		"not run":    {"blockMesh", flowtest.Script{Err: errors.New("exec /home/ana/of: denied")}, "blockMesh did not run correctly: exec (folder): denied"},
	}
	for name, c := range cases {
		report := scriptedRun(t, c.program, c.script)
		if got := studybook.Summarize(report).Reason; got != c.want {
			t.Errorf("%s: got %q from %q, want %q", name, got, report.Stages[len(report.Stages)-1].Reason, c.want)
		}
	}
}

func scriptedRun(t *testing.T, program string, script flowtest.Script) pipeline.Report {
	t.Helper()
	store, err := pipeline.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	runner := flowtest.PipeRunner(1)
	runner.Scripts[program] = script
	engine := pipeline.Engine{Runtime: foamrun.NewNative("/opt/openfoam2612", foamrun.Version{API: 2612}),
		Window: foamrun.TestedWindow, Runner: runner, Store: store}
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
	report, err := engine.Run(context.Background(), flowtest.PipeStudy(snap), snap, 1)
	if err != nil {
		t.Fatal(err)
	}
	assertNoFolder(t, report, os.TempDir())
	return report
}

func assertNoFolder(t *testing.T, report pipeline.Report, folder string) {
	t.Helper()
	got := studybook.Summarize(report)
	if text := got.Reason + strings.Join(got.Warnings, " ") + got.RuntimeLabel; strings.Contains(text, folder) || strings.Contains(text, "/opt") {
		t.Errorf("got %q, want no folder", text)
	}
}
