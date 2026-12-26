// SPDX-License-Identifier: GPL-3.0-or-later

// Package programtest has a Runner that starts nothing, for the tests of the build.
package programtest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"oblikovati.org/flow/tools/build/program"
)

// Answer is what a FakeRunner does for one command. Work replaces the two other fields: it can
// make the files of the program, and its output can change from call to call.
type Answer struct {
	Output string
	Err    error
	Work   func(program.Command) (output string, err error)
}

// FakeRunner answers a command by the start of its line, and the longest start wins. It
// keeps each command. A command without an answer is an error.
//
//	fake := &programtest.FakeRunner{Answers: map[string]programtest.Answer{"git status": {}}}
type FakeRunner struct {
	Answers  map[string]Answer
	Commands []program.Command
}

// Output implements program.Runner.
//
//	text, err := fake.Output(ctx, program.Command{Argv: []string{"git", "status"}})
func (f *FakeRunner) Output(_ context.Context, command program.Command) (string, error) {
	f.Commands = append(f.Commands, command)
	line := command.String()
	best, found := "", false
	for start := range f.Answers {
		if strings.HasPrefix(line, start) && len(start) >= len(best) {
			best, found = start, true
		}
	}
	if !found {
		return "", fmt.Errorf("the command %q has no answer, expected one of the answers of the test", line)
	}
	answer := f.Answers[best]
	if answer.Work != nil {
		return answer.Work(command)
	}
	return answer.Output, answer.Err
}

// WriteOutput writes the file that a command names after -o, as go build does.
//
//	err := programtest.WriteOutput(command, librarytest.Of("linux"))
func WriteOutput(command program.Command, content []byte) error {
	at := slices.Index(command.Argv, "-o") + 1
	if at == 0 || at == len(command.Argv) {
		return fmt.Errorf("the command %q has no file, expected one after -o", command)
	}
	path := filepath.Join(command.Folder, command.Argv[at])
	return errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, content, 0o600))
}

// Show implements program.Runner.
//
//	err := fake.Show(ctx, program.Command{Argv: []string{"git", "push"}})
func (f *FakeRunner) Show(ctx context.Context, command program.Command) error {
	_, err := f.Output(ctx, command)
	return err
}

// Lines gives the commands that start with a text.
//
//	pushes := fake.Lines("git push")
func (f *FakeRunner) Lines(start string) []string {
	var lines []string
	for _, command := range f.Commands {
		if strings.HasPrefix(command.String(), start) {
			lines = append(lines, command.String())
		}
	}
	return lines
}

// Environment gives the variables of the first command that starts with a text.
//
//	inC := slices.Contains(fake.Environment("go build"), "CGO_ENABLED=1")
func (f *FakeRunner) Environment(start string) []string {
	at := slices.IndexFunc(f.Commands, func(c program.Command) bool { return strings.HasPrefix(c.String(), start) })
	if at < 0 {
		return nil
	}
	return f.Commands[at].Environment
}
