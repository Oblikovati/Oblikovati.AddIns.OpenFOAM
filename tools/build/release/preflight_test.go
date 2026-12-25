// SPDX-License-Identifier: GPL-3.0-or-later

package release_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"oblikovati.org/flow/tools/build/programtest"
	"oblikovati.org/flow/tools/build/release"
)

func TestPreflightAcceptsACorrectSource(t *testing.T) {
	s := newStage(t)
	got, err := s.pipeline.Preflight(context.Background(), release.Check{Revision: revision})
	if err != nil || got.Revision != revision || got.API.String() != "v0.172.0" || got.Repository != own {
		t.Errorf("got %+v, %v", got, err)
	}
	if len(s.changes()) > 0 {
		t.Errorf("got the changes %q, want none", s.changes())
	}
}

func TestPreflightNamesEachFault(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*stage)
		parts  []string
	}{
		"different commit": {func(s *stage) { s.answer("git rev-parse HEAD", strings.Repeat("c3", 32)) }, []string{revision, "c3c3"}},
		"changed file":     {func(s *stage) { s.answer("git status --porcelain", " M main.go\n") }, []string{"main.go"}},
		"replace line":     {func(s *stage) { s.replaced = "oblikovati.org/api" }, []string{"replace", "oblikovati.org/api"}},
		"no release":       {func(s *stage) { s.fail(apiPath+"tags/v0.172.0", "HTTP 404") }, []string{"v0.172.0", "HTTP 404"}},
		"pre-release":      {func(s *stage) { s.apiRelease("tags/v0.172.0", "v0.172.0", `,"prerelease":true`) }, []string{"pre-release"}},
		"other API":        {func(s *stage) { s.write(t, "manifest.json", strings.Replace(manifest, "0.172", "0.171", 1)) }, []string{"apiCompat", "0.171", "0.172"}},
		"no ID":            {func(s *stage) { s.write(t, "manifest.json", strings.Replace(manifest, "com.oblikovati.flow", " ", 1)) }, []string{"manifest.json", `"id"`}},
		"no icon":          {func(s *stage) { _ = os.Remove(filepath.Join(s.pipeline.Root, "icon.svg")) }, []string{"icon.svg"}},
		"other icon":       {func(s *stage) { s.write(t, "manifest.json", strings.Replace(manifest, "icon.svg", "logo.svg", 1)) }, []string{"logo.svg", "icon.svg"}},
		"no license":       {func(s *stage) { s.write(t, "LICENSE", "") }, []string{"LICENSE"}},
		"tag in use":       {func(s *stage) { s.tag = strings.Repeat("d4", 32) }, []string{"api-v0.172.0", "d4d4"}},
		"fork":             {func(s *stage) { s.pipeline.Repository = "someone/fork" }, []string{"someone/fork", own}},
		"wrong version":    {func(s *stage) { s.write(t, "manifest.json", strings.Replace(manifest, "0.1.0", "0.1", 1)) }, []string{`version "0.1"`, "MAJOR.MINOR.PATCH"}},
		"used version":     {func(s *stage) { s.released("api-v0.170.0 0.0.9", "api-v0.171.0 0.1.0") }, []string{"0.1.0", "api-v0.171.0", "higher"}},
		"older version":    {func(s *stage) { s.released("api-v0.171.0 0.1.10", "api-v0.170.0 0.1.9") }, []string{"0.1.0", "0.1.10", "api-v0.171.0"}},
		"broken release":   {func(s *stage) { s.answer("gh api graphql", `{"tag":"api-v0.171.0","draft":false,"manifest":null}`) }, []string{"api-v0.171.0", "manifest.json"}},
		"other workflow":   {func(s *stage) { s.workflows("bb") }, []string{`".github/workflows/ci.yml"`, "workflow files on main first"}},
		"new workflow": {func(s *stage) {
			s.answer("git ls-tree", "100644 blob aa\t.github/workflows/ci.yml\n100644 blob cc\t.github/workflows/new.yml\n")
		},
			[]string{`[".github/workflows/new.yml"]`}},
		"lost workflow": {func(s *stage) { s.answer("git ls-tree", "") }, []string{`[".github/workflows/ci.yml"]`}},
		"cut list":      {func(s *stage) { s.answer(ownPath+"/git/trees/main", `{"truncated":true}`) }, []string{"main", "complete"}},
		"draft":         {func(s *stage) { s.answer("gh release list", `[{"tagName":"api-v0.172.0","isDraft":true}]`) }, []string{"draft", "gh release delete api-v0.172.0"}},
		"no manifest":   {func(s *stage) { s.write(t, "manifest.json", "no JSON") }, []string{"manifest.json"}},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t)
			c.change(s)
			_, err := s.pipeline.Preflight(context.Background(), release.Check{Revision: revision})
			expectError(t, err, c.parts...)
		})
	}
}

// This repository has commit IDs of SHA-256, and a repository of SHA-1 has shorter ones. A
// shorter ID could be the start of a different commit, or the name of a branch.
func TestTheRevisionHasTheFormOfTheRepository(t *testing.T) {
	short := strings.Repeat("a1", 20)
	for _, wrong := range []string{"", "main", short, revision[:63], revision + "0", strings.ToUpper(revision), revision[:63] + "\n"} {
		_, err := newStage(t).pipeline.Preflight(context.Background(), release.Check{Revision: wrong})
		expectError(t, err, "64")
	}
	s := newStage(t)
	s.answer("git rev-parse --show-object-format", "sha1\n")
	s.answer("git rev-parse HEAD", short+"\n")
	if _, err := s.pipeline.Preflight(context.Background(), release.Check{Revision: short}); err != nil {
		t.Errorf("got the error %v for a repository of SHA-1", err)
	}
	_, err := s.pipeline.Preflight(context.Background(), release.Check{Revision: revision})
	expectError(t, err, "40")
	s.answer("git rev-parse --show-object-format", "sha3\n")
	_, err = s.pipeline.Preflight(context.Background(), release.Check{Revision: revision})
	expectError(t, err, "sha3")
}

func TestOnlyARehearsalPermitsChangedFiles(t *testing.T) {
	s := newStage(t)
	s.answer("git status --porcelain", " M main.go\n")
	if _, err := s.pipeline.Preflight(context.Background(), release.Check{Revision: revision, AllowDifferences: true}); err != nil {
		t.Errorf("got the error %v with permitted changes", err)
	}
}

// Two faults need one attempt and not two.
func TestPreflightNamesAllFaultsTogether(t *testing.T) {
	s := newStage(t)
	s.replaced = "oblikovati.org/api"
	s.write(t, "icon.svg", "")
	_, err := s.pipeline.Preflight(context.Background(), release.Check{Revision: revision})
	expectError(t, err, "replace", "icon.svg")
}

// The branch of a bump can have a different API than the request, after a change of a person.
func TestPreflightComparesTheRequestedAPI(t *testing.T) {
	s := newStage(t)
	if _, err := s.pipeline.Preflight(context.Background(), release.Check{Revision: revision, API: "v0.172.0"}); err != nil {
		t.Errorf("got the error %v for the requested API", err)
	}
	_, err := s.pipeline.Preflight(context.Background(), release.Check{Revision: revision, API: "v0.173.0"})
	expectError(t, err, "v0.172.0", "v0.173.0")
}

func TestPreflightAcceptsAHigherVersion(t *testing.T) {
	s := newStage(t)
	s.released("api-v0.170.0 0.0.10", "api-v0.171.0 0.0.9")
	if _, err := s.pipeline.Preflight(context.Background(), release.Check{Revision: revision}); err != nil {
		t.Errorf("got the error %v, want that 0.1.0 is higher than 0.0.10", err)
	}
	s.answer("gh api graphql", `{"tag":"api-v0.171.0","draft":true,"manifest":null}`)
	if _, err := s.pipeline.Preflight(context.Background(), release.Check{Revision: revision}); err != nil {
		t.Errorf("got the error %v because of a draft, which has no tag and no version", err)
	}
}

// noManifest is the answer of GitHub, after a page without a fault, about two releases on
// commits without a manifest. gh then fails and gives the answer as it is.
const noManifest = `{"tag":"api-v0.170.0","draft":false,"manifest":"{\"version\":\"0.0.9\"}"}
{"data":{"repository":{"releases":{"nodes":[{"tagName":"good","isDraft":false,"tagCommit":{"file":{"object":{"text":"{}"}}}},
{"tagName":"one","isDraft":false,"tagCommit":{"file":null}},{"tagName":"no-tag","isDraft":true,"tagCommit":null},{"tagName":"two","isDraft":false,"tagCommit":{"file":null}}]}}},
"errors":[{"type":"NOT_FOUND","message":"Could not resolve file"}]}`

func TestAReleaseWithoutAManifestIsNamed(t *testing.T) {
	for name, c := range map[string]struct {
		answer programtest.Answer
		want   []string
	}{
		"no file":       {programtest.Answer{Output: noManifest, Err: errors.New("exit status 1")}, []string{`"one"`, `"two"`}},
		"no tag":        {programtest.Answer{Output: `{"tag":"one","draft":false,"manifest":null}`}, []string{`"one"`}},
		"no JSON":       {programtest.Answer{Output: `{"tag":"one","draft":false,"manifest":"<html>"}`}, []string{`"one"`, "invalid character"}},
		"wrong version": {programtest.Answer{Output: `{"tag":"one","draft":false,"manifest":"{\"version\":\"1\"}"}`}, []string{`"one"`, `version "1"`}},
	} {
		s := newStage(t)
		s.fake.Answers["gh api graphql"] = c.answer
		_, err := s.pipeline.Preflight(context.Background(), release.Check{Revision: revision})
		expectError(t, err, append(c.want, "manifest.json", "gh release delete <tag> --repo "+own)...)
		if strings.Contains(err.Error(), "good") || strings.Contains(err.Error(), "no-tag") {
			t.Errorf("%s: got the error %v, want only the releases with a fault", name, err)
		}
	}
}

// A person must not delete a release because GitHub had a fault of its own.
func TestAFaultOfGitHubDoesNotBlameARelease(t *testing.T) {
	s := newStage(t)
	s.fake.Answers["gh api graphql"] = programtest.Answer{Output: strings.Replace(noManifest, "NOT_FOUND", "SERVICE_UNAVAILABLE", 1), Err: errors.New("GitHub is busy")}
	_, err := s.pipeline.Preflight(context.Background(), release.Check{Revision: revision})
	expectError(t, err, "GitHub is busy")
	if strings.Contains(err.Error(), "gh release delete") {
		t.Errorf("got the error %v, want no advice to delete a release", err)
	}
}
