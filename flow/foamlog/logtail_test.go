// SPDX-License-Identifier: GPL-3.0-or-later

package foamlog_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/foamlog"
)

// growingLog is a log that a program writes during the test.
type growingLog struct {
	*testing.T
	path string
	tail *foamlog.LogTail
}

func newGrowingLog(t *testing.T) growingLog {
	path := filepath.Join(t.TempDir(), "log.simpleFoam")
	return growingLog{t, path, foamlog.NewLogTail(path)}
}

func (g growingLog) add(text string) {
	g.Helper()
	file, err := os.OpenFile(g.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		g.Fatal(err)
	}
	_, writeErr := file.WriteString(text)
	if err := file.Close(); err != nil || writeErr != nil {
		g.Fatal(err, writeErr)
	}
}

func (g growingLog) expect(want ...string) {
	g.Helper()
	got, err := g.tail.Next()
	if err != nil || !slices.Equal(got, want) {
		g.Errorf("got %q, %v; want %q", got, err, want)
	}
}

func TestLogTailGivesEachLineOnce(t *testing.T) {
	g := newGrowingLog(t)
	g.expect() // the program did not start yet
	g.add("Time = 1\r\n\nsmooth")
	g.expect("Time = 1", "")
	g.expect()
	g.add("Solver:  Solving for Ux\n")
	g.expect("smoothSolver:  Solving for Ux")
}

func TestLogTailStartsAgainWithANewLog(t *testing.T) {
	g := newGrowingLog(t)
	g.add("a long line of the first run\n")
	g.expect("a long line of the first run")
	if err := os.Remove(g.path); err != nil {
		t.Fatal(err)
	}
	g.add("second\n")
	g.expect("second")
}

// A solver can write more between two calls than a window can show.
func TestLogTailSkipsTheStartOfALargePart(t *testing.T) {
	g := newGrowingLog(t)
	g.add(strings.Repeat("an old line\n", 100_000) + "the newest line\n")
	got, err := g.tail.Next()
	if err != nil || len(got) == 0 || len(got) > 50_000 || got[0] != "an old line" || got[len(got)-1] != "the newest line" {
		t.Errorf("got %d lines and %v, want the newest ones, each complete", len(got), err)
	}
	g.expect()
}

func TestLogTailMakesTheTextValid(t *testing.T) {
	g := newGrowingLog(t)
	g.add("caf\xe9\n")
	g.expect("caf?")
}

func TestLogTailNamesTheFileThatItCannotRead(t *testing.T) {
	if _, err := foamlog.NewLogTail(t.TempDir()).Next(); err == nil {
		t.Error("got no error for a folder")
	}
}
