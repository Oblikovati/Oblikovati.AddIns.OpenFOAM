// SPDX-License-Identifier: GPL-3.0-or-later

package release_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreflightAcceptsACorrectSource(t *testing.T) {
	s := newStage(t)
	got, err := s.pipeline.Preflight(context.Background(), revision, false)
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
		"no manifest":      {func(s *stage) { s.write(t, "manifest.json", "no JSON") }, []string{"manifest.json"}},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t)
			c.change(s)
			_, err := s.pipeline.Preflight(context.Background(), revision, false)
			expectError(t, err, c.parts...)
		})
	}
}

// This repository has commit IDs of SHA-256, and a repository of SHA-1 has shorter ones. A
// shorter ID could be the start of a different commit, or the name of a branch.
func TestTheRevisionHasTheFormOfTheRepository(t *testing.T) {
	short := strings.Repeat("a1", 20)
	for _, wrong := range []string{"", "main", short, revision[:63], revision + "0", strings.ToUpper(revision), revision[:63] + "\n"} {
		_, err := newStage(t).pipeline.Preflight(context.Background(), wrong, false)
		expectError(t, err, "64")
	}
	s := newStage(t)
	s.answer("git rev-parse --show-object-format", "sha1\n")
	s.answer("git rev-parse HEAD", short+"\n")
	if _, err := s.pipeline.Preflight(context.Background(), short, false); err != nil {
		t.Errorf("got the error %v for a repository of SHA-1", err)
	}
	_, err := s.pipeline.Preflight(context.Background(), revision, false)
	expectError(t, err, "40")
	s.answer("git rev-parse --show-object-format", "sha3\n")
	_, err = s.pipeline.Preflight(context.Background(), revision, false)
	expectError(t, err, "sha3")
}

func TestOnlyARehearsalPermitsChangedFiles(t *testing.T) {
	s := newStage(t)
	s.answer("git status --porcelain", " M main.go\n")
	if _, err := s.pipeline.Preflight(context.Background(), revision, true); err != nil {
		t.Errorf("got the error %v with permitted changes", err)
	}
}

// Two faults need one attempt and not two.
func TestPreflightNamesAllFaultsTogether(t *testing.T) {
	s := newStage(t)
	s.replaced = "oblikovati.org/api"
	s.write(t, "icon.svg", "")
	_, err := s.pipeline.Preflight(context.Background(), revision, false)
	expectError(t, err, "replace", "icon.svg")
}
