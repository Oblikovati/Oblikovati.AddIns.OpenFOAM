// SPDX-License-Identifier: GPL-3.0-or-later

package release_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/tools/build/program"
	"oblikovati.org/flow/tools/build/programtest"
	"oblikovati.org/flow/tools/build/release"
)

func api(t *testing.T, text string) release.APIVersion {
	t.Helper()
	version, err := release.ParseAPIVersion(text)
	if err != nil {
		t.Fatal(err)
	}
	return version
}

// takesNewAPI makes a fake go tool that changes go.mod and go.sum as the real one does.
func (s *stage) takesNewAPI(t *testing.T, version string) {
	s.fake.Answers["go get"] = programtest.Answer{Work: func(program.Command) (string, error) {
		s.required = version
		return "", os.WriteFile(filepath.Join(s.pipeline.Root, "go.sum"), []byte("new"), 0o600)
	}}
	s.answer("go mod tidy", "")
	s.answer("git -c user.name", "")
	s.answer("git -c credential.helper=", "")
}

func TestBumpChangesOnlyTheVersion(t *testing.T) {
	s := newStage(t)
	s.takesNewAPI(t, "v0.173.1")
	if err := s.pipeline.Bump(context.Background(), api(t, "v0.173.1")); err != nil {
		t.Fatal(err)
	}
	if want := strings.NewReplacer("0.172", "0.173", "0.1.0", "0.1.1").Replace(manifest); s.read(t, "manifest.json") != want {
		t.Errorf("got the manifest %s, want only a new apiCompat and a new version", s.read(t, "manifest.json"))
	}
	if got := s.fake.Lines("go get"); !slices.Equal(got, []string{"go get oblikovati.org/api@v0.173.1"}) {
		t.Errorf("got %q", got)
	}
	if !slices.Contains(s.fake.Environment("go get"), "GOWORK=off") {
		t.Error("the go tool can read a go.work of a folder above")
	}
}

func TestBumpNeverGoesBack(t *testing.T) {
	s := newStage(t)
	expectError(t, s.pipeline.Bump(context.Background(), api(t, "v0.171.9")), "v0.171.9", "v0.172.0", "older")
	if len(s.fake.Lines("go get")) > 0 || s.read(t, "manifest.json") != manifest {
		t.Error("a refused bump changed the source")
	}
}

func TestBumpFailsWhenTheGoToolTakesADifferentVersion(t *testing.T) {
	s := newStage(t)
	s.takesNewAPI(t, "v0.174.0")
	expectError(t, s.pipeline.Bump(context.Background(), api(t, "v0.173.0")), "v0.174.0", "v0.173.0")
}

func TestBumpNeedsOneCompatibilityInTheManifest(t *testing.T) {
	for _, text := range []string{`{"version": "0.1.0"}`, `{"version": "0.1.0", "apiCompat": "0.172", "x": {"apiCompat": "0.172"}}`} {
		s := newStage(t)
		s.takesNewAPI(t, "v0.173.0")
		s.write(t, "manifest.json", strings.Replace(text, "{", `{"sourceRepo": "https://github.com/`+own+`", `, 1))
		expectError(t, s.pipeline.Bump(context.Background(), api(t, "v0.173.0")), "manifest.json", "apiCompat")
	}
}

// main can be behind the releases when the last step of a release was refused. The next number
// must then not be one that a release has.
func TestBumpTakesAFreeVersion(t *testing.T) {
	s := newStage(t)
	s.takesNewAPI(t, "v0.174.0")
	s.released("api-v0.171.0 0.1.9", "api-v0.173.0 0.1.10", "api-v0.172.0 0.1.2")
	if err := s.pipeline.Bump(context.Background(), api(t, "v0.174.0")); err != nil {
		t.Fatal(err)
	}
	if got := s.read(t, "manifest.json"); !strings.Contains(got, `"version": "0.1.11"`) {
		t.Errorf("got the manifest %s, want the version 0.1.11", got)
	}
}

func TestASecondBumpToTheSameAPIChangesNothing(t *testing.T) {
	s := newStage(t)
	if err := s.pipeline.Bump(context.Background(), api(t, "v0.172.0")); err != nil {
		t.Fatal(err)
	}
	if got := s.read(t, "manifest.json"); got != manifest {
		t.Errorf("got the manifest %s, want no change", got)
	}
	// A person can change go.mod alone. The bump then completes the manifest.
	s.takesNewAPI(t, "v0.172.0")
	s.write(t, "manifest.json", strings.Replace(manifest, "0.172", "0.171", 1))
	err := s.pipeline.Bump(context.Background(), api(t, "v0.172.0"))
	if got := s.read(t, "manifest.json"); err != nil || !strings.Contains(got, `"0.172"`) || !strings.Contains(got, `"0.1.1"`) {
		t.Errorf("got the manifest %s, %v, want the API 0.172 and the version 0.1.1", got, err)
	}
}

// A person can change go.mod by hand to a new patch version of the API. apiCompat then has the
// correct value already, but the version of Flow can be a used one.
func TestBumpToTheSameAPIRaisesAUsedVersion(t *testing.T) {
	for used, want := range map[string]string{"0.0.9": "0.1.0", "0.1.0": "0.1.1", "0.1.4": "0.1.5"} {
		s := newStage(t)
		s.takesNewAPI(t, "v0.172.0")
		s.released("api-v0.171.0 " + used)
		for range 2 { // the second bump finds a free version and changes nothing
			if err := s.pipeline.Bump(context.Background(), api(t, "v0.172.0")); err != nil {
				t.Fatal(err)
			}
			if got := s.read(t, "manifest.json"); got != strings.Replace(manifest, "0.1.0", want, 1) {
				t.Errorf("%s is used: got the manifest %s, want only the version %s", used, got, want)
			}
		}
	}
}

// Only a token that can write sees a draft, and the job of the branch has one. It runs before
// the long tests.
func TestBranchFindsADraftBeforeTheTests(t *testing.T) {
	for _, wanted := range []string{"v0.172.0", "v0.173.0"} {
		s := newStage(t)
		s.takesNewAPI(t, wanted)
		s.answer("gh release list", `[{"tagName":"api-`+wanted+`","isDraft":true}]`)
		_, err := s.pipeline.Branch(context.Background(), api(t, wanted))
		expectError(t, err, "draft", "gh release delete api-"+wanted+" --repo "+own)
		if len(s.changes()) > 0 {
			t.Errorf("%s: got the changes %q, want none", wanted, s.changes())
		}
	}
}

func TestVersionsHaveAnOrder(t *testing.T) {
	ordered := []string{"v0.9.10", "v0.10.0", "v0.10.2", "v1.0.0"}
	for i, text := range ordered {
		for j, other := range ordered {
			if got := api(t, text).OlderThan(api(t, other)); got != (i < j) {
				t.Errorf("%s older than %s: got %v", text, other, got)
			}
		}
	}
	version := api(t, "v0.172.3")
	if version.Compat() != "0.172" || version.String() != "v0.172.3" || version.Branch() != "automation/api-v0.172.3" {
		t.Errorf("got %q, %q, %q", version.Compat(), version, version.Branch())
	}
}

func TestBranchWithoutABumpIsTheCommitOfTheRun(t *testing.T) {
	s := newStage(t)
	got, err := s.pipeline.Branch(context.Background(), api(t, "v0.172.0"))
	if err != nil || got != revision || len(s.changes()) > 0 {
		t.Errorf("got %q, %v and the changes %q, want the commit of the run and no change", got, err, s.changes())
	}
}

func TestBranchHasOneCommitWithTheBump(t *testing.T) {
	s := newStage(t)
	s.takesNewAPI(t, "v0.173.0")
	s.statuses("", " M go.mod\n M go.sum\n M manifest.json\n")
	if _, err := s.pipeline.Branch(context.Background(), api(t, "v0.173.0")); err != nil {
		t.Fatal(err)
	}
	changes := s.changes()
	if len(changes) != 2 || !strings.Contains(changes[0], "commit --all") || !strings.Contains(changes[0], "v0.173.0") {
		t.Fatalf("got the changes %q, want one commit and one push", changes)
	}
	push := changes[1]
	if !strings.HasSuffix(push, "push https://github.com/"+own+".git HEAD:refs/heads/automation/api-v0.173.0") || strings.Contains(push, "force") {
		t.Errorf("got %q, want a new branch and no force", push)
	}
}

func TestBranchRefusesAFileThatABumpMustNotChange(t *testing.T) {
	s := newStage(t)
	s.takesNewAPI(t, "v0.173.0")
	s.statuses("", " M go.mod\n M flow/study/study.go\n")
	_, err := s.pipeline.Branch(context.Background(), api(t, "v0.173.0"))
	expectError(t, err, "flow/study/study.go")
	if len(s.changes()) > 0 {
		t.Errorf("got the changes %q, want none", s.changes())
	}
}

// A second attempt uses the branch of the first one, also with a correction of a person on it.
func TestBranchThatExists(t *testing.T) {
	corrected := strings.Repeat("b2", 32)
	for status, parts := range map[string][]string{
		"ahead": nil, "diverged": {"automation/api-v0.173.0", "diverged", "delete"}, "behind": {"automation/api-v0.173.0", "behind"}, "identical": {"identical"},
	} {
		s := newStage(t)
		s.answer(headPath, `[{"ref":"refs/heads/automation/api-v0.173.01","object":{"sha":"ff"}},{"ref":"refs/heads/automation/api-v0.173.0","object":{"sha":"`+corrected+`"}}]`)
		s.answer("gh api repos/"+own+"/compare/"+revision+"..."+corrected, status+"\n")
		got, err := s.pipeline.Branch(context.Background(), api(t, "v0.173.0"))
		if parts == nil && (err != nil || got != corrected) {
			t.Errorf("%s: got %q, %v, want the commit of the branch", status, got, err)
		}
		if parts != nil {
			expectError(t, err, parts...)
		}
		if len(s.changes()) > 0 {
			t.Errorf("%s: got the changes %q, want none", status, s.changes())
		}
	}
}
