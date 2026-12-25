// SPDX-License-Identifier: GPL-3.0-or-later

//go:build solvers

package solvertest

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/vtp"
)

// pressureCase is a pipe with a total pressure at the inlet and 0 Pa at the outlet.
func pressureCase(id string, lengthM, inletPa float64) flowCase {
	snap := flowtest.PipeSnapshot(0.010, 0.014, lengthM, usualFacets)
	s := flowtest.PipeStudy(snap)
	s.ID = id
	s.Conditions[0].Kind = study.ConditionTotalPressureInlet
	s.Conditions[0].Value = study.Quantity{Value: inletPa, Unit: "Pa"}
	return flowCase{study: s, snap: snap, ranks: ranksUpTo(4)}
}

// divergingRun is a short pipe with 20 Pa at the inlet. casegen gives U the relaxation
// 0.7 for this inlet, because the usual 0.9 makes each iteration worse. The error thus
// grows without an end, and not only in the first iterations.
func divergingRun(t *testing.T, id string, maxIterations int) solved {
	t.Helper()
	c := pressureCase(id, 0.020, 20)
	c.study.Stop.MaxIterations = maxIterations
	scale := pipeline.PressureScale(0.2, 2000, 0.020, 0.010) // the speed of 20 Pa without losses
	return c.changed(t, scale, func(made casegen.Case) casegen.Case {
		return replaceInCase(t, made, "system/fvSolution", "U 0.7;", "U 0.9;")
	})
}

// TestRealDivergenceIsReported has two ends of the same calculation. In v2512 the
// pressure passes the limit of 4e4 m2/s2 near the iteration 21, was between 1e62 and
// 1e83 at the iteration 200, and is too large for a number near the iteration 500. With
// a limit of 200 iterations the solver thus has a normal end and a wrong result.
func TestRealDivergenceIsReported(t *testing.T) {
	for _, c := range []struct {
		id            string
		maxIterations int
		crash         bool
	}{{"diverged-crash", 2000, true}, {"diverged-code-0", 200, false}} {
		run := divergingRun(t, c.id, c.maxIterations)
		run.mustBe(t, pipeline.Diverged)
		last := run.lastProgram(t)
		t.Logf("%s ended with the code %d: %s", last.name, last.exit.Code, firstLine(run.report.Stages[len(run.report.Stages)-1].Text()))
		if last.name != "simpleFoam" || (last.exit.Code != 0) != c.crash {
			t.Errorf("%s: the last program is %s with the code %d, want simpleFoam and a crash: %t", c.id, last.name, last.exit.Code, c.crash)
		}
		if !strings.Contains(run.lastReason(), "the kinematic pressure on L0001 is") {
			t.Errorf("%s: the reason %q does not name the pressure that is out of bounds", c.id, run.lastReason())
		}
	}
}

func (s solved) lastReason() string { return s.report.Stages[len(s.report.Stages)-1].Reason }

func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return line
}

// TestOpenEndLeaks keeps the region of the lid with one triangle. Without the region
// the mesher stops with "Unknown region name" and looks for no leak.
func TestOpenEndLeaks(t *testing.T) {
	c := pipeCase("leak", defaultCells, usualFacets, 1)
	run := c.execute(t, c.inputWithOpenOutlet(t), 1e-4, func(made casegen.Case) casegen.Case { return made })
	run.mustBe(t, pipeline.Failed)
	leakFile, named := strings.CutPrefix(run.lastReason(), "leak: ")
	if !named {
		t.Fatalf("the reason is %q, want a leak", run.lastReason())
	}
	path := readShape(t, filepath.Join(run.folder, filepath.FromSlash(leakFile)))
	t.Logf("%s has %d points", leakFile, len(path.Points))
	if len(path.Points) == 0 {
		t.Error("the leak path has no points")
	}
}

func (c flowCase) inputWithOpenOutlet(t *testing.T) casegen.Input {
	t.Helper()
	in, err := casegen.NewInput(c.study, c.snap, c.ranks)
	if err != nil {
		t.Fatal(err)
	}
	outlet := &in.Surface.Regions[len(in.Surface.Regions)-1]
	if outlet.Patch != "L0002" {
		t.Fatalf("the last region is %s, want L0002", outlet.Patch)
	}
	outlet.Triangles = outlet.Triangles[:1]
	return in
}

func readShape(t *testing.T, path string) vtp.PolyData {
	t.Helper()
	shape, err := vtp.Read(strings.NewReader(readText(t, path)))
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return shape
}

// TestStopKeepsTheFields has a residual target that the solver cannot reach, so that
// it does not end before the stop. The progress comes one time each second, so the
// stop is at some iteration after 20.
func TestStopKeepsTheFields(t *testing.T) {
	c := pipeCase("stopped", defaultCells, usualFacets, 1)
	c.study.Stop.ResidualTarget, c.study.Stop.MaxIterations = 1e-30, 1_000_000
	run, atStop := c.runUntil(t, 20)
	run.mustBe(t, pipeline.Stopped)
	if atStop == 0 {
		t.Fatal("the run stopped at the time limit of the test, want a stop after 20 iterations")
	}
	last := lastIteration(t, run.folder)
	t.Logf("stop at the iteration %d, last result %d, %s", atStop, last.iteration, firstLine(run.lastReason()))
	if last.iteration < atStop {
		t.Errorf("the last result is of the iteration %d, want %d or more", last.iteration, atStop)
	}
	last.checkFields(t)
}

// runUntil stops the run as a user does, at the first progress from an iteration on. It
// gives that iteration, or 0 when the run ended before it.
func (c flowCase) runUntil(t *testing.T, iteration int) (run solved, atStop int) {
	t.Helper()
	ctx, cancel := testContext(t)
	defer cancel()
	stop := func(_ string, now, _ int) {
		if now >= iteration && atStop == 0 {
			atStop = now
			cancel()
		}
	}
	run = c.runWith(t, stop, func(_ context.Context, e pipeline.Engine) (pipeline.Report, error) {
		return e.Run(ctx, c.study, c.snap, c.ranks)
	})
	return run, atStop
}

func (f timeFolder) checkFields(t *testing.T) {
	t.Helper()
	for _, field := range []string{"U", "p"} {
		if info, err := os.Stat(filepath.Join(f.folder, field)); err != nil || info.Size() == 0 {
			t.Errorf("the field %s is empty or absent: %v", field, err)
		}
	}
}
