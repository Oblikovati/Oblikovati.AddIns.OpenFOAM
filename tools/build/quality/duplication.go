// SPDX-License-Identifier: GPL-3.0-or-later

// Package quality has the checks of the source that need a program from outside.
package quality

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"oblikovati.org/flow/tools/build/program"
)

const (
	duplicationTool = "jscpd@5.4.4"
	// duplicationLimit is the share of duplicated lines, in %, that AGENTS.md does not permit.
	duplicationLimit = 3.0
	// jscpd reads no file that git ignores. A pattern for build/ would also hide tools/build/.
	unread = ".superpowers/**"
)

// scanReport is the part of the report of jscpd that has the result.
type scanReport struct {
	Statistics struct {
		Total struct {
			Percentage float64 `json:"percentage"`
			Sources    int     `json:"sources"`
			Clones     int     `json:"clones"`
		} `json:"total"`
	} `json:"statistics"`
}

// Duplication searches equal lines in all Go files below root, also in the tests, and gives one
// line with the result. A share of 3 % or more is an error.
//
//	text, err := quality.Duplication(ctx, runner, ".")
func Duplication(ctx context.Context, runner program.Runner, root string) (string, error) {
	folder := filepath.Join("build", "duplication")
	if err := os.RemoveAll(filepath.Join(root, folder)); err != nil { // an old report must not count
		return "", err
	}
	_, err := runner.Output(ctx, program.Command{Folder: root, Argv: []string{"npx", "--yes", duplicationTool,
		"--format", "go", "--ignore", unread, "--reporters", "json", "--output", folder, "."}})
	if err != nil {
		return "", err
	}
	return judge(filepath.Join(root, folder, "jscpd-report.json"))
}

func judge(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("report of %s: %w", duplicationTool, err)
	}
	var report scanReport
	if err := json.Unmarshal(raw, &report); err != nil {
		return "", fmt.Errorf("report %s: expected JSON: %w", path, err)
	}
	total := report.Statistics.Total
	if total.Sources == 0 {
		return "", fmt.Errorf("report %s has %d files: expected the Go files of the module", path, total.Sources)
	}
	text := fmt.Sprintf("dup: %.2f %% of the lines of %d Go files are duplicated, in %d places, expected below %g %%",
		total.Percentage, total.Sources, total.Clones, duplicationLimit)
	if total.Percentage >= duplicationLimit {
		return "", fmt.Errorf("%s: %s has the places", text, path)
	}
	return text, nil
}
