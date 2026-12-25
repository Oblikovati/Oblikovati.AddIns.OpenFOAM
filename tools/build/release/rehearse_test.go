// SPDX-License-Identifier: GPL-3.0-or-later

package release_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"oblikovati.org/flow/tools/build/platform"
	"oblikovati.org/flow/tools/build/release"
)

func TestRehearsalShowsTheReleaseAndSendsNothing(t *testing.T) {
	s := newStage(t)
	s.packages(t, platform.BuiltOn("plan9", "none")...) // the fake go tool then builds the browser module
	s.write(t, "build/rehearsal/old.zip", "of an older rehearsal")
	s.answer("git status --porcelain", " M main.go\n")
	s.workflows("bb")
	options := release.RehearsalOptions{Platforms: platform.BuiltOn("plan9", "none"), AllowDifferences: true}
	text, err := s.pipeline.Rehearse(context.Background(), options)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"api-v0.172.0", revision, "oblikovati-flow-js-wasm.zip", "js-wasm to https://addins.oblikovati.org/publish",
		"not built here: linux-amd64, linux-arm64, darwin-arm64, darwin-amd64, windows-amd64", "changed files", "OPENFOAM", "main.go", "version: 0.1.0",
		"workflow files that differ from main", ".github/workflows/ci.yml"} {
		if !strings.Contains(text, part) {
			t.Errorf("got the text %s, want %q in it", text, part)
		}
	}
	if len(s.changes()) > 0 {
		t.Errorf("got the changes %q, want none", s.changes())
	}
	if _, err := os.Stat(filepath.Join(s.pipeline.Root, "build", "rehearsal", "old.zip")); err == nil {
		t.Error("a file of an older rehearsal stays")
	}
}

func TestRehearsalNeedsACleanSource(t *testing.T) {
	s := newStage(t)
	s.answer("git status --porcelain", " M main.go\n")
	_, err := s.pipeline.Rehearse(context.Background(), release.RehearsalOptions{})
	expectError(t, err, "main.go")
}
