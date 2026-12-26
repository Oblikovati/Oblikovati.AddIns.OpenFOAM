// SPDX-License-Identifier: GPL-3.0-or-later

package programtest_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"oblikovati.org/flow/tools/build/program"
	"oblikovati.org/flow/tools/build/programtest"
)

func TestTheLongestStartAnswers(t *testing.T) {
	broken := errors.New("broken")
	fake := &programtest.FakeRunner{Answers: map[string]programtest.Answer{
		"git":        {Output: "short"},
		"git status": {Output: "long"},
		"go build":   {Work: func(program.Command) (string, error) { return "", broken }},
	}}
	run := func(environment []string, argv ...string) (string, error) {
		return fake.Output(context.Background(), program.Command{Argv: argv, Environment: environment})
	}
	if got, err := run(nil, "git", "status", "--porcelain"); err != nil || got != "long" {
		t.Errorf("got %q, %v, want the answer of the longest start", got, err)
	}
	if _, err := run([]string{"A=1"}, "go", "build"); !errors.Is(err, broken) {
		t.Errorf("got the error %v, want the one of the work", err)
	}
	if _, err := run(nil, "npx"); err == nil {
		t.Error("got no error for a command without an answer")
	}
	folder := t.TempDir()
	build := program.Command{Folder: folder, Argv: []string{"go", "build", "-o", "out/library"}}
	if err := programtest.WriteOutput(build, []byte("content")); err != nil {
		t.Error(err)
	}
	if raw, err := os.ReadFile(filepath.Join(folder, "out", "library")); err != nil || string(raw) != "content" {
		t.Errorf("got the file %q, %v", raw, err)
	}
	if err := programtest.WriteOutput(program.Command{Argv: []string{"go", "build", "-o"}}, nil); err == nil {
		t.Error("got no error for a command without a file")
	}
	if got := fake.Lines("git"); !slices.Equal(got, []string{"git status --porcelain"}) {
		t.Errorf("got the lines %q", got)
	}
	if got := fake.Environment("go build"); !slices.Equal(got, []string{"A=1"}) || fake.Environment("none") != nil {
		t.Errorf("got the variables %q", got)
	}
}
