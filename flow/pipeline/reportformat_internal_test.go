// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReportOfAnOldFormatAsksForANewRun(t *testing.T) {
	for text, named := range map[string]string{
		`{"stages":[{"outcome":"Failed"}]}`:      "format 0",
		`{"format":2,"stages":[{"source":"x"}]}`: "format 2",
	} {
		folder := t.TempDir()
		if err := os.WriteFile(filepath.Join(folder, reportFile), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := readReport(folder)
		if err == nil {
			t.Fatalf("got no error for %s", text)
		}
		for _, want := range []string{named, "expected 1", "run the study again"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("got %q for %s, want %q in it", err, text, want)
			}
		}
	}
}
