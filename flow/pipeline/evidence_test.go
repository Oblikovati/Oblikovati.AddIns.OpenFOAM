// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/study"
)

func TestNearestSource(t *testing.T) {
	sources := casegen.SourceMap{}
	for place, id := range map[string]string{
		"0/U/boundaryField/L0001": "inlet", "0/U/boundaryField/L00011": "other",
		"system/snappyHexMeshDict": "mesh", "system/snappyHexMeshDict/geometry": "domain",
	} {
		sources[place] = study.Source{Kind: study.SourceField, ID: id}
	}
	const folder = "/home/ana/cases/S1"
	for file, want := range map[string]string{
		"0/U/boundaryField/L0001":                           "inlet",
		"/work/0/U/boundaryField/L0001":                     "inlet",
		folder + "/0/U/boundaryField/L0001/value":           "inlet",
		"processor2/0/U/boundaryField/L0001":                "inlet",
		"/work/processor0/0/U/boundaryField/L0001":          "inlet",
		folder + "/processor1/../system/snappyHexMeshDict":  "mesh",
		"system/snappyHexMeshDict/geometry/domain.stl/type": "domain",
		"0/U/boundaryField/L0002":                           "",
		"/other/0/U/boundaryField/L0001":                    "",
		"system/controlDict":                                "",
		"":                                                  "",
	} {
		if got := idOf(nearestSource(file, folder, sources)); got != want {
			t.Errorf("got %q for %q, want %q", got, file, want)
		}
	}
}

// idOf is "" without a source.
func idOf(source *study.Source) string {
	if source == nil {
		return ""
	}
	return source.ID
}

var judgedCase = casegen.Case{
	Files:   []casegen.File{{Path: "0/U"}, {Path: "system/controlDict"}},
	Sources: casegen.SourceMap{"0/U": {Kind: study.SourceCondition, ID: "inlet"}},
}

func judgeText(t *testing.T, text string, exit foamrun.Exit) StageReport {
	t.Helper()
	path := filepath.Join(t.TempDir(), "log.program")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return judgeProgram(programEnd{program: "checkMesh", exit: exit, logPath: path}, "/cases/S1", judgedCase)
}

func TestJudgeProgram(t *testing.T) {
	const fatal = "--> FOAM FATAL IO ERROR: (openfoam-2612)\nUnknown patchField type abc\n\nfile: /work/0/U at line 12.\n\n    From x\n"
	cases := []struct {
		name, log string
		exit      foamrun.Exit
		want      Outcome
		reason    string
	}{
		{"complete", "Create time\nEnd\n", foamrun.Exit{}, Complete, ""},
		{"complete parallel run", "End\n\nFinalising parallel run\n", foamrun.Exit{}, Complete, ""},
		{"cut log", "Create time\nTime = 1\n", foamrun.Exit{}, Failed, "Time = 1"},
		{"empty log", "", foamrun.Exit{}, Failed, "empty"},
		{"fatal with code 0", fatal + "\nEnd\n", foamrun.Exit{}, Failed, "Unknown patchField type abc"},
		{"container engine", "docker: Error response from daemon: no such image.\n", foamrun.Exit{Code: 125}, Failed, "no such image"},
		{"stop", "Create time\n", foamrun.Exit{Code: -1, StoppedBy: "signal"}, Stopped, "signal"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := judgeText(t, c.log, c.exit)
			if got.Outcome != c.want || !strings.Contains(got.Text(), c.reason) || (got.Reason == "") != (c.want == Complete) {
				t.Fatalf("got %s (%s), want %s with %q in the reason or detail", got.Outcome, got.Text(), c.want, c.reason)
			}
		})
	}
	if got := judgeText(t, fatal, foamrun.Exit{Code: 1}); got.Source == nil || *got.Source != (study.Source{Kind: study.SourceCondition, ID: "inlet"}) || got.Fatal == nil || got.Fatal.Line != 12 {
		t.Fatalf("got %+v, want the source inlet and the fatal block", got)
	}
}

func TestJudgeProgramWithoutALog(t *testing.T) {
	end := programEnd{program: "checkMesh", logPath: filepath.Join(t.TempDir(), "none")}
	if got := judgeProgram(end, "/cases/S1", casegen.Case{}); got.Outcome != Failed || !strings.Contains(got.Detail, "none") {
		t.Fatalf("got %+v, want Failed with the path of the log", got)
	}
}

func TestLastLinesReadsOnlyTheEnd(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	text := strings.Repeat("a long line of a solver\n", 10_000) + "\nlast but one\n\nlast\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := lastLines(path)
	if err != nil || len(got) != reasonLines || !slices.Equal(got[len(got)-2:], []string{"last but one", "last"}) {
		t.Fatalf("got %q and the error %v, want %d lines", got, err, reasonLines)
	}
}
