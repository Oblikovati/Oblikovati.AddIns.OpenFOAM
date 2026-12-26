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
	jobLine      = regexp.MustCompile(`^  [\w-]+:$`)
	stepLine     = regexp.MustCompile(`^(\s*)(?:- )?(run|uses|persist-credentials):\s*(.*)$`)
)

// writeRight finds a right to write in each form of YAML: "contents: write", "write-all",
// "{contents: write}", and a key in quotation marks.
var writeRight = regexp.MustCompile(`([\w-]+)["']?\s*:\s*["']?(write|write-all)\b`)

// workflowTexts gives each workflow by its name. GitHub reads both endings.
func workflowTexts(t *testing.T, folder string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	texts := map[string]string{}
	for _, entry := range entries {
		if !slices.Contains([]string{".yml", ".yaml"}, filepath.Ext(entry.Name())) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(folder, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		texts[entry.Name()] = string(raw)
	}
	return texts
}

// Each person can open a pull request from a fork, so these rules are the border between their
// text and a token that can write.
func TestWorkflowsHoldTheRulesOfSecurity(t *testing.T) {
	texts := workflowTexts(t, "../.github/workflows")
	if len(texts) == 0 {
		t.Fatal("got no workflow, want at least one")
	}
	for name, text := range texts {
		for _, fault := range workflowFaults(text) {
			t.Errorf("%s: %s", name, fault)
		}
	}
}

func TestOnlyThreeJobsOfTheReleaseCanWrite(t *testing.T) {
	var writers []string
	for name, text := range workflowTexts(t, "../.github/workflows") {
		writers = append(writers, writersOf(name, text)...)
	}
	slices.Sort(writers)
	if want := []string{"release.yml bump contents", "release.yml publish contents", "release.yml sync contents"}; !slices.Equal(writers, want) {
		t.Errorf("got the rights to write %q, want %q", writers, want)
	}
}

func TestEachRightToWriteIsFound(t *testing.T) {
	folder := t.TempDir()
	writeSource(t, folder, "a.yaml", "permissions: write-all\n# contents: write\njobs:\n  one:\n    permissions: {contents: read, actions: write}\n")
	writeSource(t, folder, "b.yml", "permissions:\n  contents: 'write' # why\njobs:\n  two:\n    permissions:\n      id-token: write\n")
	writeSource(t, folder, "c.txt", "contents: write\n")
	writeSource(t, folder, "d.yml", "\"permissions\": write-all\njobs:\n  three:\n    permissions:\n      \"contents\": write\n      'packages' : 'write'\n")
	var writers []string
	for name, text := range workflowTexts(t, folder) {
		writers = append(writers, writersOf(name, text)...)
	}
	slices.Sort(writers)
	want := []string{"a.yaml all jobs permissions", "a.yaml one actions", "b.yml all jobs contents", "b.yml two id-token",
		"d.yml all jobs permissions", "d.yml three contents", "d.yml three packages"}
	if !slices.Equal(writers, want) {
		t.Errorf("got the rights to write %q, want %q", writers, want)
	}
}

// writersOf gives "<file> <job> <right>" for each right to write.
func writersOf(name, text string) []string {
	job, inJobs := "all jobs", false
	var writers []string
	for line := range strings.Lines(text) {
		line, _, _ = strings.Cut(strings.TrimRight(line, "\r\n"), "#")
		line = strings.TrimRight(line, " ")
		inJobs = inJobs || line == "jobs:"
		if inJobs && jobLine.MatchString(line) {
			job = strings.Trim(line, " :")
		}
		for _, right := range writeRight.FindAllStringSubmatch(line, -1) {
			writers = append(writers, name+" "+job+" "+right[1])
		}
	}
	return writers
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
	want := []string{"line 2: pull_request_target", "line 6: actions/checkout@v7", "line 8: echo ${{ github.head_ref }}", "line 12: echo ${{ inputs.x }}", "1 checkouts, 0 without a stored token", "no permissions for all jobs"}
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
	if !strings.Contains(text, "\npermissions:") {
		faults = append(faults, "no permissions for all jobs, expected the key permissions: the default of the repository can change")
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
