// SPDX-License-Identifier: GPL-3.0-or-later

package picture_test

import (
	"strings"
	"testing"

	"oblikovati.org/api/types"

	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/studybook"
	"oblikovati.org/flow/flow/vtp"
)

// widestLine is the number of letters that the card of the host has room for.
const widestLine = 22

// titleOf gives the words of the title in one line.
func titleOf(t *testing.T, shape vtp.PolyData, change func(*picture.Shown), budget int) string {
	t.Helper()
	s := pressures()
	change(&s)
	_, legend, err := picture.Result(wallLayer(shape, falling(shape, 5, 1)), s, budget)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(legend.Title+" ["+legend.Unit+"]", "\n") {
		if len([]rune(line)) > widestLine {
			t.Errorf("got the line %q with %d letters, want at most %d: the card cuts it", line, len([]rune(line)), widestLine)
		}
	}
	return strings.TrimSpace(strings.ReplaceAll(legend.Title, "\n", " "))
}

func TestLegendSaysNotConverged(t *testing.T) {
	for outcome, want := range map[pipeline.Outcome]string{
		pipeline.Complete: "Pressure, Pipe", pipeline.NotConverged: "Pressure, Pipe, Not converged", pipeline.Stopped: "Pressure, Pipe, Stopped",
	} {
		if got := titleOf(t, bore(t), func(s *picture.Shown) { s.Outcome = outcome }, picture.Budget); got != want {
			t.Errorf("%s: got the title %q, want %q", outcome, got, want)
		}
	}
}

func TestLegendSaysWhenTheResultIsNotSurelyForThePart(t *testing.T) {
	for freshness, want := range map[studybook.Freshness]string{
		studybook.Stale: "Pressure, Pipe, Not converged, Stale", studybook.Checking: "Pressure, Pipe, Not converged, Checking",
		studybook.Unknown: "Pressure, Pipe, Not converged, Not checked", studybook.Fresh: "Pressure, Pipe, Not converged",
	} {
		change := func(s *picture.Shown) { s.Freshness, s.Outcome = freshness, pipeline.NotConverged }
		if got := titleOf(t, bore(t), change, picture.Budget); got != want {
			t.Errorf("%s: got the title %q, want %q", freshness, got, want)
		}
	}
}

func TestLegendSaysReduced(t *testing.T) {
	if got := titleOf(t, bore(t), func(*picture.Shown) {}, 100); got != "Pressure, Pipe, reduced" {
		t.Errorf("got the title %q for a surface above the budget", got)
	}
}

func TestLegendSaysBadMesh(t *testing.T) {
	if got := titleOf(t, bore(t), func(s *picture.Shown) { s.BadMesh = true }, picture.Budget); got != "Pressure, Pipe, bad mesh" {
		t.Errorf("got the title %q for a bad mesh", got)
	}
}

// The state of the result must stay visible, so a long name is cut and not the words after it.
func TestLongNameLeavesTheStateInTheLegend(t *testing.T) {
	for _, name := range []string{strings.Repeat("manifold ", 9), strings.Repeat("m", 80)} {
		got := titleOf(t, bore(t), func(s *picture.Shown) { s.Study, s.Freshness, s.Unit = name, studybook.Stale, "kPa" }, picture.Budget)
		if !strings.HasPrefix(got, "Pressure, m") || !strings.HasSuffix(got, "..., Stale") || len(got) > 3*widestLine {
			t.Errorf("got the title %q, want a cut name and the state", got)
		}
	}
}

func TestTitleWithNewStateKeepsTheOtherWords(t *testing.T) {
	shape := bore(t)
	vals := falling(shape, 5, 1)
	s := pressures()
	_, fresh := shown(t, shape, vals, s)
	s.Freshness = studybook.Stale
	_, stale := shown(t, shape, vals, s)
	stale.Title = fresh.Title
	if stale != fresh {
		t.Errorf("got the legends %+v and %+v, want a difference only in the title", fresh, stale)
	}
}

func TestLegendIsThatOfTheSurface(t *testing.T) {
	shape := bore(t)
	vals := falling(shape, 5, 1)
	s := pressures()
	for budget, reduced := range map[int]bool{picture.Budget: false, 100: true} {
		_, want, err := picture.Result(wallLayer(shape, vals), s, budget)
		if got := picture.Legend(vals, s, reduced); err != nil || got != want {
			t.Errorf("budget %d: got the legend %+v, want %+v (error %v)", budget, got, want, err)
		}
	}
}

// In the other corner, the card would cover the navigation bar when the monitor makes the view low.
func TestLegendIsInTheFreeCorner(t *testing.T) {
	shape := bore(t)
	if _, legend := shown(t, shape, falling(shape, 5, 1), pressures()); legend.Placement != types.LegendUpperLeft {
		t.Errorf("got the placement %q, want %q", legend.Placement, types.LegendUpperLeft)
	}
}
