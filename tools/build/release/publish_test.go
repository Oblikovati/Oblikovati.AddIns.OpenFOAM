// SPDX-License-Identifier: GPL-3.0-or-later

package release_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/tools/build/platform"
	"oblikovati.org/flow/tools/build/program"
	"oblikovati.org/flow/tools/build/programtest"
)

// takesRelease makes a fake gh that makes the tag at a commit.
func (s *stage) takesRelease(commit string) {
	s.fake.Answers["gh release create"] = programtest.Answer{Work: func(program.Command) (string, error) {
		s.tag = commit
		return "https://github.com/release\n", nil
	}}
}

func TestPublishMakesOneReleaseOnTheCommit(t *testing.T) {
	s := newStage(t)
	dist := s.packages(t, platform.All()...)
	s.takesRelease(revision)
	if _, err := s.pipeline.Publish(context.Background(), revision, dist); err != nil {
		t.Fatal(err)
	}
	created := s.changes()
	if len(created) != 1 {
		t.Fatalf("got the changes %q, want one release", created)
	}
	for _, part := range []string{"gh release create api-v0.172.0 ", "--repo " + own, "--target " + revision, "SHA256SUMS", "oblikovati-flow-js-wasm.zip", "oblikovati-flow-darwin-amd64.dylib", "manifest.json"} {
		if !strings.Contains(created[0], part) {
			t.Errorf("got %q, want %q in it", created[0], part)
		}
	}
	sums, err := os.ReadFile(filepath.Join(dist, "SHA256SUMS"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(sums)), "\n")
	raw, _ := os.ReadFile(filepath.Join(dist, "manifest.json"))
	if want := fmt.Sprintf("%x  manifest.json", sha256.Sum256(raw)); len(lines) != 13 || lines[0] != want || !slices.IsSortedFunc(lines, func(a, b string) int { return strings.Compare(a[66:], b[66:]) }) {
		t.Errorf("got the sums %q, want 13 lines in the order of the names, the first %q", lines, want)
	}
}

func TestPublishRefusesAWrongSetOfFiles(t *testing.T) {
	for name, c := range map[string]struct {
		change func(dist string) error
		parts  []string
	}{
		"missing platform": {func(dist string) error {
			return errors.Join(os.Remove(filepath.Join(dist, "oblikovati-flow-linux-arm64.so")), os.Remove(filepath.Join(dist, "oblikovati-flow-linux-arm64.zip")))
		}, []string{`missing files ["oblikovati-flow-linux-arm64.so" "oblikovati-flow-linux-arm64.zip"]`}},
		"additional platform": {func(dist string) error {
			return os.WriteFile(filepath.Join(dist, "oblikovati-flow-linux-386.zip"), nil, 0o600)
		}, []string{`additional files ["oblikovati-flow-linux-386.zip"]`}},
		"different library": {func(dist string) error {
			return os.WriteFile(filepath.Join(dist, "oblikovati-flow-linux-amd64.so"), []byte("x"), 0o600)
		}, []string{"oblikovati-flow-linux-amd64.zip", "oblikovati-flow.so"}},
		"different manifest": {func(dist string) error {
			return os.WriteFile(filepath.Join(dist, "manifest.json"), []byte("{}"), 0o600)
		}, []string{"manifest.json"}},
		"no folder": {os.RemoveAll, []string{"dist"}},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t)
			dist := s.packages(t, platform.All()...)
			if err := c.change(dist); err != nil {
				t.Fatal(err)
			}
			_, err := s.pipeline.Publish(context.Background(), revision, dist)
			expectError(t, err, c.parts...)
			if len(s.changes()) > 0 {
				t.Errorf("got the changes %q, want none", s.changes())
			}
		})
	}
}

// The packages come from other computers. Their license texts must be those of the versions
// that this source uses.
func TestPublishComparesTheLicenseTexts(t *testing.T) {
	s := newStage(t)
	dist := s.packages(t, platform.All()...)
	s.answer("go env GOROOT", s.folderWith(t, "a different text"))
	_, err := s.pipeline.Publish(context.Background(), revision, dist)
	expectError(t, err, "LICENSE-go.txt", "oblikovati-flow-js-wasm.zip")
}

func TestPublishDoesNotChangeAReleaseThatExists(t *testing.T) {
	for _, draft := range []string{"false", "true"} {
		s := newStage(t)
		dist := s.packages(t, platform.All()...)
		s.answer("gh release list", `[{"tagName":"api-v0.172.0","isDraft":`+draft+`}]`)
		_, err := s.pipeline.Publish(context.Background(), revision, dist)
		expectError(t, err, "api-v0.172.0")
		if len(s.changes()) > 0 {
			t.Errorf("draft %s: got the changes %q, want none", draft, s.changes())
		}
	}
}

func TestPublishChecksTheCommitOfTheTag(t *testing.T) {
	s := newStage(t)
	dist := s.packages(t, platform.All()...)
	s.takesRelease(strings.Repeat("e5", 32))
	_, err := s.pipeline.Publish(context.Background(), revision, dist)
	expectError(t, err, revision, "e5e5")
}

func TestSyncMovesMainOnlyForward(t *testing.T) {
	for status, c := range map[string]struct {
		moves bool
		parts []string
	}{
		"ahead": {moves: true}, "identical": {}, "behind": {}, "diverged": {parts: []string{`main is "diverged"`, "expected \"ahead\"", "pull request", "automation/api-v0.172.0"}},
	} {
		s := newStage(t)
		s.answer("gh api repos/"+own+"/compare/main..."+revision, status+"\n")
		s.answer("gh api --method PATCH", "{}")
		text, err := s.pipeline.Sync(context.Background(), revision)
		if c.parts != nil {
			expectError(t, err, c.parts...)
		} else if err != nil || text == "" {
			t.Errorf("%s: got %q, %v", status, text, err)
		}
		changes := s.changes()
		if moved := len(changes) == 1; moved != c.moves {
			t.Errorf("%s: got the changes %q", status, changes)
		}
		if c.moves && (!strings.Contains(changes[0], "git/refs/heads/main -f sha="+revision+" -F force=false")) {
			t.Errorf("got %q, want a step without force", changes[0])
		}
	}
}

func TestSyncRemovesTheBranchOfTheRelease(t *testing.T) {
	for sha, removed := range map[string]bool{revision: true, strings.Repeat("f6", 32): false} {
		s := newStage(t)
		s.answer("gh api repos/"+own+"/compare/main...", "behind\n")
		s.answer(headPath, `[{"ref":"refs/heads/automation/api-v0.172.0","object":{"sha":"`+sha+`"}}]`)
		s.answer("gh api --method DELETE", "")
		if _, err := s.pipeline.Sync(context.Background(), revision); err != nil {
			t.Fatal(err)
		}
		if got := len(s.fake.Lines("gh api --method DELETE repos/"+own+"/git/refs/heads/automation/api-v0.172.0")) == 1; got != removed {
			t.Errorf("the branch at %s: removed %v, want %v", sha, got, removed)
		}
	}
}

func TestSyncTellsWhatToDoWhenGitHubRefuses(t *testing.T) {
	s := newStage(t)
	s.answer("gh api repos/"+own+"/compare/main...", "ahead\n")
	s.fail("gh api --method PATCH", "HTTP 422: protected branch")
	_, err := s.pipeline.Sync(context.Background(), revision)
	expectError(t, err, "HTTP 422", "pull request", "RELEASING.md")
	_, err = s.pipeline.Sync(context.Background(), "main")
	expectError(t, err, "64")
}
