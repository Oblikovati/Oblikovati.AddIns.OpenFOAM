// SPDX-License-Identifier: GPL-3.0-or-later

package quality_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/tools/build/program"
	"oblikovati.org/flow/tools/build/programtest"
	"oblikovati.org/flow/tools/build/quality"
)

// scan answers as jscpd does: it writes its report to the folder after --output.
func scan(t *testing.T, report string) (string, error, *programtest.FakeRunner) {
	t.Helper()
	write := func(command program.Command) (string, error) {
		folder := filepath.Join(command.Folder, command.Argv[slices.Index(command.Argv, "--output")+1])
		return "", errors.Join(os.MkdirAll(folder, 0o700), os.WriteFile(filepath.Join(folder, "jscpd-report.json"), []byte(report), 0o600))
	}
	fake := &programtest.FakeRunner{Answers: map[string]programtest.Answer{"npx": {Work: write}}}
	text, err := quality.Duplication(context.Background(), fake, t.TempDir())
	return text, err, fake
}

func report(percentage float64, files int) string {
	return fmt.Sprintf(`{"statistics":{"total":{"percentage":%g,"sources":%d,"clones":2}}}`, percentage, files)
}

func TestDuplicationBelowTheLimit(t *testing.T) {
	text, err, fake := scan(t, report(2.99, 300))
	if err != nil || !strings.Contains(text, "2.99") || !strings.Contains(text, "300") {
		t.Errorf("got %q, %v, want the share and the number of files", text, err)
	}
	if line := fake.Lines("npx")[0]; !strings.Contains(line, "jscpd@5.4.4") {
		t.Errorf("got %q, want a fixed version", line)
	}
}

func TestDuplicationAtTheLimitFails(t *testing.T) {
	if _, err, _ := scan(t, report(3, 300)); err == nil || !strings.Contains(err.Error(), "3.00 %") || !strings.Contains(err.Error(), "below 3 %") {
		t.Errorf("got the error %v, want one with the share and the limit", err)
	}
}

// A scan that saw no file proves nothing.
func TestAReportWithoutFilesOrNumbersFails(t *testing.T) {
	for name, text := range map[string]string{"no files": report(0, 0), "no numbers": "{}", "no report": "", "text": "a clone"} {
		if _, err, _ := scan(t, text); err == nil {
			t.Errorf("%s: got no error", name)
		}
	}
}

func TestAFailedScanFails(t *testing.T) {
	fake := &programtest.FakeRunner{Answers: map[string]programtest.Answer{"npx": {Err: errors.New("no network")}}}
	if _, err := quality.Duplication(context.Background(), fake, t.TempDir()); err == nil || !strings.Contains(err.Error(), "no network") {
		t.Errorf("got the error %v, want the one of npx", err)
	}
}
