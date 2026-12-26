// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/pipeline"
)

func writeMonitorFile(t *testing.T, caseFolder, monitor, startTime, fileName, content string) string {
	t.Helper()
	full := filepath.Join(caseFolder, filepath.FromSlash(casegen.MonitorPath(monitor, startTime, fileName)))
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return full
}

func TestMonitorRowsJoinsStartTimeFolders(t *testing.T) {
	dir := t.TempDir()
	const monitor = "openingPressure_L0001"
	const file = "surfaceFieldValue.dat"

	// Out-of-lexicographical order: "100" must come after "30", not before.
	f0 := writeMonitorFile(t, dir, monitor, "0", file, "# Time\tvalue\n1\t10\n2\t20\n30\t30\n")
	f30 := writeMonitorFile(t, dir, monitor, "30", file, "# Time\tvalue\n30\t300\n31\t310\n100\t1000\n")
	f100 := writeMonitorFile(t, dir, monitor, "100", file, "# Time\tvalue\n101\t1010\n")
	// Non-numeric folder must be ignored.
	writeMonitorFile(t, dir, monitor, "notes", file, "# Time\tvalue\n999\t9999\n")

	wantFiles := []string{f0, f30, f100}
	if got := pipeline.MonitorFiles(dir, monitor, file); !slices.Equal(got, wantFiles) {
		t.Fatalf("got files %q, want %q", got, wantFiles)
	}
	rows, err := pipeline.MonitorRows(dir, monitor, file)
	if err != nil {
		t.Fatalf("MonitorRows error: %v", err)
	}
	wantTimes := []float64{1, 2, 30, 31, 100, 101}
	wantVals := []float64{10, 20, 300, 310, 1000, 1010} // timestamp 30 takes later run value 300
	if len(rows) != len(wantTimes) {
		t.Fatalf("got %d rows (%+v), want %d", len(rows), rows, len(wantTimes))
	}
	for i := range wantTimes {
		if rows[i].Time != wantTimes[i] || len(rows[i].Values) != 1 || rows[i].Values[0] != wantVals[i] {
			t.Errorf("row %d: got %+v, want time=%g val=%g", i, rows[i], wantTimes[i], wantVals[i])
		}
	}
}
