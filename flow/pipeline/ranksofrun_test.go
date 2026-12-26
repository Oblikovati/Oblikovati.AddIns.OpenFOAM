// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/pipeline"
)

// The mesher needs many more cells during its run than the solver gets, so only the counted
// cells of the mesh give the number (review of pull request 1).
func TestRanksComeFromTheCellsOfTheMesh(t *testing.T) {
	cases := []struct {
		cores, cells, want int
	}{{16, 23_124, 2}, {16, 24_198, 2}, {16, 9_999, 1}, {4, 1_000_000, 2}, {2, 1_000_000, 1}, {16, 139_999, 13}}
	for _, c := range cases {
		pipe := newScriptedPipe(t, c.want)
		pipe.change("checkMesh", func(s *flowtest.Script) { s.Log = checkedMesh(c.cells) })
		report, err := pipe.engine.RunOnCores(context.Background(), pipe.study, pipe.snap, c.cores)
		if err != nil || report.Outcome != pipeline.Complete || report.Ranks != c.want {
			t.Errorf("%+v: got %+v and the error %v, want Complete", c, report, err)
		}
		expectSteps(t, pipe, c.want)
		if got := caseText(t, pipe, "system/decomposeParDict"); !strings.Contains(got, fmt.Sprintf("numberOfSubdomains %d;", c.want)) {
			t.Errorf("%+v: got %s, want the number of the solver", c, got)
		}
	}
}

func checkedMesh(cells int) string {
	return fmt.Sprintf("Mesh stats\n    cells:            %d\n\nMesh OK.\n\nEnd\n\n", cells)
}

func expectSteps(t *testing.T, pipe *scriptedPipe, ranks int) {
	t.Helper()
	var want []string
	for _, step := range casegen.RunSteps(ranks) {
		want = append(want, commandOf(step, ranks))
	}
	if got := pipe.runner.Commands(); !slices.Equal(got, want) {
		t.Errorf("got the commands %q, want %q", got, want)
	}
}

func caseText(t *testing.T, pipe *scriptedPipe, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(pipe.root, "S1", filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestAGivenNumberOfRanksStaysExact(t *testing.T) {
	pipe := newScriptedPipe(t, 7)
	pipe.change("checkMesh", func(s *flowtest.Script) { s.Log = checkedMesh(100) })
	if report := pipe.run(t, context.Background(), 7); report.Outcome != pipeline.Complete || report.Ranks != 7 {
		t.Errorf("got %+v, want Complete on 7 ranks", report)
	}
	expectSteps(t, pipe, 7)
}

// Without a mesh there is no number, and no program can use one.
func TestABadMeshGivesNoRanks(t *testing.T) {
	pipe := newScriptedPipe(t, 2)
	pipe.change("checkMesh", func(s *flowtest.Script) { s.Log = "    cells:   50000\nFailed 1 mesh checks.\n\nEnd\n" })
	report, err := pipe.engine.RunOnCores(context.Background(), pipe.study, pipe.snap, 16)
	if err != nil {
		t.Fatal(err)
	}
	expectStage(t, report, pipeline.StageMesh, pipeline.Failed, "checkMesh does not accept")
	if report.Ranks != 0 {
		t.Errorf("got %d ranks, want 0 for a run without a mesh", report.Ranks)
	}
}

// A fault of the disk must not start a solver on a number of ranks that the case does not have.
func TestAFaultOfTheNumberOfRanksFailsTheMesh(t *testing.T) {
	pipe := newScriptedPipe(t, 2)
	pipe.change("checkMesh", func(s *flowtest.Script) {
		s.BeforeEnd = func(caseFolder string) {
			dictionary := filepath.Join(caseFolder, "system", "decomposeParDict")
			if err := errors.Join(os.Remove(dictionary), os.Mkdir(dictionary, 0o700)); err != nil {
				t.Error(err)
			}
		}
	})
	report, err := pipe.engine.RunOnCores(context.Background(), pipe.study, pipe.snap, 16)
	if err != nil {
		t.Fatal(err)
	}
	expectStage(t, report, pipeline.StageMesh, pipeline.Failed, "number of ranks")
}
