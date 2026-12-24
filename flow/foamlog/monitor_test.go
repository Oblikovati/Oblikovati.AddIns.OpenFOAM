// SPDX-License-Identifier: GPL-3.0-or-later

package foamlog_test

import (
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"oblikovati.org/flow/flow/foamlog"
)

func appendText(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func next(t *testing.T, tail *foamlog.Tail) []foamlog.Row {
	t.Helper()
	rows, err := tail.Next()
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func times(rows []foamlog.Row) []float64 {
	var out []float64
	for _, row := range rows {
		out = append(out, row.Time)
	}
	return out
}

func TestTailWaitsForTheEndOfTheLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.dat")
	appendText(t, path, "# Time\tareaAverage(L0001) of p\n1\t2.5\n2\t1.2")
	tail := foamlog.NewTail(path)
	first := next(t, tail)
	appendText(t, path, "e-05\n")
	second := next(t, tail)
	if len(first) != 1 || len(second) != 1 || second[0].Values[0] != 1.2e-05 {
		t.Fatalf("got %v then %v, want one row and then 1.2e-05", first, second)
	}
	if third := next(t, tail); len(third) != 0 {
		t.Fatalf("got %v, want no new rows", third)
	}
}

func TestTailOfAFileThatDoesNotExistYet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.dat")
	tail := foamlog.NewTail(path)
	if rows := next(t, tail); len(rows) != 0 {
		t.Fatalf("got %v", rows)
	}
	appendText(t, path, "# Ti")
	next(t, tail)
	appendText(t, path, "me\tp\n1 2\n")
	if got := times(next(t, tail)); !slices.Equal(got, []float64{1}) {
		t.Fatalf("got times %v", got)
	}
}

func TestTailStartsAgainAfterANewStart(t *testing.T) {
	const header = "# Area : 1\n# Time\tp\n"
	cases := map[string]string{
		"shorter file":        header + "7 1\n",
		"other header":        "# Area : 2\n# Time\tp\n7 1\n8 1\n9 1\n",
		"same header, longer": header + "7 1.25\n8 1.25\n9 1.25\n",
	}
	for name, restarted := range cases {
		path := filepath.Join(t.TempDir(), "p.dat")
		appendText(t, path, header+"1 2\n2 2\n")
		tail := foamlog.NewTail(path)
		next(t, tail)
		if err := os.WriteFile(path, []byte(restarted), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := times(next(t, tail)); len(got) == 0 || got[0] != 7 {
			t.Errorf("%s: got times %v, want them from 7", name, got)
		}
	}
}

func TestTailSeesARewriteWithAnEqualLastLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.dat")
	appendText(t, path, "# Time\tp\n1 2\n2 9\n")
	tail := foamlog.NewTail(path)
	next(t, tail)
	if err := os.WriteFile(path, []byte("# Time\tp\n1 5\n2 9\n3 9\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := times(next(t, tail)); !slices.Equal(got, []float64{1, 2, 3}) {
		t.Fatalf("got times %v", got)
	}
}

func TestTailSeesANewFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.dat")
	appendText(t, path, "1 2\n")
	tail := foamlog.NewTail(path)
	next(t, tail)
	appendText(t, path+".new", "1 2\n2 3\n")
	if err := os.Rename(path+".new", path); err != nil {
		t.Fatal(err)
	}
	if got := times(next(t, tail)); !slices.Equal(got, []float64{1, 2}) {
		t.Fatalf("got times %v", got)
	}
}

func TestColumnsReportsAReadError(t *testing.T) {
	var cause *fs.PathError
	if _, err := foamlog.Columns(t.TempDir()); !errors.As(err, &cause) {
		t.Fatalf("got %v, want the read error", err)
	}
}

func TestVectorColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "u.dat")
	appendText(t, path, "# Time\tU\n1\t(1 2 3)\n")
	rows := next(t, foamlog.NewTail(path))
	if len(rows) != 1 || !slices.Equal(rows[0].Values, []float64{1, 2, 3}) {
		t.Fatalf("got %v", rows)
	}
}

func TestTextValuesKeepTheirColumn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "solverInfo.dat")
	appendText(t, path, "1 \tsmoothSolver\tN/A\t3\n")
	rows := next(t, foamlog.NewTail(path))
	if len(rows) != 1 || len(rows[0].Values) != 3 || !math.IsNaN(rows[0].Values[1]) || rows[0].Values[2] != 3 {
		t.Fatalf("got %v", rows)
	}
}

func TestTailReportsABadTimeAndGoesOn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.dat")
	appendText(t, path, "x 2\n2 3\n")
	tail := foamlog.NewTail(path)
	rows, err := tail.Next()
	if err == nil || !slices.Equal(times(rows), []float64{2}) || len(next(t, tail)) != 0 {
		t.Fatalf("got %v, %v", rows, err)
	}
}

func TestColumns(t *testing.T) {
	cases := map[string][]string{
		"# Force \n# CofR : (0 0 0)\n#\n# Time    \ttotal_x total_y\tpressure_x\n1 2 3 4\n": {"total_x", "total_y", "pressure_x"},
		"# Solver information\n# Time  \tU_solver  \tUx_initial\n":                          {"U_solver", "Ux_initial"},
		"# Time\tareaAverage(L0001) of p\n":                                                 {"areaAverage(L0001) of p"},
	}
	for text, want := range cases {
		path := filepath.Join(t.TempDir(), "m.dat")
		appendText(t, path, text)
		if got, err := foamlog.Columns(path); err != nil || !slices.Equal(got, want) {
			t.Errorf("got %q, %v; want %q", got, err, want)
		}
	}
}

func TestColumnsWithoutACompleteTimeLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.dat")
	if _, err := foamlog.Columns(path); err == nil {
		t.Fatal("want an error for a file that does not exist")
	}
	appendText(t, path, "# Area : 1\n# Time\tp")
	if got, err := foamlog.Columns(path); err == nil {
		t.Fatalf("got %q, want an error", got)
	}
}
