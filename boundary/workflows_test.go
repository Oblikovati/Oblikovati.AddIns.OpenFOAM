// SPDX-License-Identifier: GPL-3.0-or-later

package boundary_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var (
	// The tag of an action can move to other code, and a commit ID cannot.
	pinnedAction = regexp.MustCompile(`^[\w./-]+@[0-9a-f]{40} # v\d+\.\d+\.\d+$`)
	stepLine     = regexp.MustCompile(`^(\s*)(?:- )?(run|uses|persist-credentials):\s*(.*)$`)
)

// Each person can open a pull request from a fork, so these rules are the border between their
// text and a token that can write.
func TestWorkflowsHoldTheRulesOfSecurity(t *testing.T) {
	files, err := filepath.Glob("../.github/workflows/*.yml")
	if err != nil || len(files) == 0 {
		t.Fatalf("got the workflows %q, %v, want at least one", files, err)
	}
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, fault := range workflowFaults(string(raw)) {
			t.Errorf("%s: %s", filepath.Base(path), fault)
		}
	}
}

func TestOnlyThreeJobsOfTheReleaseCanWrite(t *testing.T) {
	raw, err := os.ReadFile("../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	job := ""
	var writers []string
	for line := range strings.Lines(string(raw)) {
		line = strings.TrimRight(line, "\r\n")
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") && strings.HasSuffix(line, ":") {
			job = strings.Trim(line, " :")
		}
		if strings.HasSuffix(line, ": write") {
			writers = append(writers, job+strings.TrimSpace(strings.TrimSuffix(line, "write")))
		}
	}
	if want := []string{"bumpcontents:", "publishcontents:", "synccontents:"}; !slices.Equal(writers, want) {
		t.Errorf("got the rights to write %q, want %q", writers, want)
	}
}

func TestWorkflowFaultsAreFound(t *testing.T) {
	text := `on:
  pull_request_target:
jobs:
  a:
    steps:
      - uses: actions/checkout@v7
      - uses: ./.github/workflows/ci.yml
      - run: echo ${{ github.head_ref }}
      - run: |
          echo one

          echo ${{ inputs.x }}
        env:
          X: ${{ inputs.x }}
`
	want := []string{"line 2: pull_request_target", "line 6: actions/checkout@v7", "line 8: echo ${{ github.head_ref }}", "line 12: echo ${{ inputs.x }}", "1 checkouts, 0 without a stored token"}
	got := workflowFaults(text)
	if len(got) != len(want) {
		t.Fatalf("got the faults %q, want %q", got, want)
	}
	for i := range want {
		if !strings.HasPrefix(got[i], want[i]) {
			t.Errorf("got the fault %q, want %q", got[i], want[i])
		}
	}
}

// workflowReader reads the lines only: the module has no reader for YAML.
type workflowReader struct {
	script                  int // the column of the key "run" while its lines follow, or -1
	checkouts, withoutToken int
}

func workflowFaults(text string) []string {
	var faults []string
	reader := workflowReader{script: -1}
	for number, line := range strings.Split(text, "\n") {
		if fault := reader.fault(line); fault != "" {
			faults = append(faults, fmt.Sprintf("line %d: %s", number+1, fault))
		}
	}
	if reader.checkouts != reader.withoutToken {
		faults = append(faults, fmt.Sprintf("%d checkouts, %d without a stored token, expected the same number", reader.checkouts, reader.withoutToken))
	}
	return faults
}

func (r *workflowReader) fault(line string) string {
	content := strings.TrimSpace(line)
	if content != "" && strings.Index(line, content) <= r.script {
		r.script = -1
	}
	if r.script >= 0 {
		return scriptFault(line)
	}
	if strings.HasPrefix(content, "pull_request_target") {
		return "pull_request_target: a fork gets a token that can write"
	}
	if found := stepLine.FindStringSubmatchIndex(line); found != nil {
		return r.stepFault(line[found[4]:found[5]], line[found[6]:found[7]], found[4])
	}
	return ""
}

func (r *workflowReader) stepFault(key, value string, column int) string {
	switch key {
	case "run":
		r.script = column
		return scriptFault(value)
	case "uses":
		r.checkouts += strings.Count(value, "actions/checkout@")
		return actionFault(value)
	}
	if value == "false" {
		r.withoutToken++
	}
	return ""
}

func scriptFault(line string) string {
	if !strings.Contains(line, "${{") {
		return ""
	}
	return strings.TrimSpace(line) + ": the text becomes a part of the script, expected a variable in env"
}

func actionFault(action string) string {
	if strings.HasPrefix(action, "./") || pinnedAction.MatchString(action) {
		return ""
	}
	return action + ": expected <action>@<40 digits> # vX.Y.Z"
}
