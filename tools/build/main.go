// SPDX-License-Identifier: GPL-3.0-or-later

// Command build has the tasks of the checks and of the release. The workflows of GitHub and the
// Makefile only call it, so each step also runs, and is tested, on the computer of a developer.
//
//	go run ./tools/build help
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/signal"
	"runtime"
	"slices"
	"strings"

	"oblikovati.org/flow/tools/build/program"
)

// The exit codes.
const (
	codeDone = iota
	codeFailed
	codeUsage
)

// errUsage marks the error of a wrong command line, which gets the exit code 2. The error around
// it has the value and what the task expects.
var errUsage = errors.New("wrong command line")

// buildTool is the command line. The fields are what the tests replace.
type buildTool struct {
	root           string
	runner         program.Runner
	stdout, stderr io.Writer
	variable       func(name string) string
	system, chip   string // GOOS and GOARCH of this computer
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	tool := buildTool{root: ".", runner: program.System{Shown: os.Stderr}, stdout: os.Stdout, stderr: os.Stderr,
		variable: os.Getenv, system: runtime.GOOS, chip: runtime.GOARCH}
	os.Exit(tool.execute(ctx, os.Args[1:])) //nolint:gocritic // the end of the process also ends the signals
}

func (b buildTool) execute(ctx context.Context, arguments []string) int {
	name, arguments := taskOf(arguments)
	if name == "help" {
		b.say(b.stdout, usage())
		return codeDone
	}
	run, found := tasks[name]
	if !found {
		return b.refuse(fmt.Errorf("%w: task %q, expected one of %q", errUsage, name, slices.Sorted(maps.Keys(tasks))))
	}
	err := run.work(b, ctx, arguments)
	if errors.Is(err, errUsage) {
		return b.refuse(err)
	}
	if err != nil {
		b.fail(name, err)
		return codeFailed
	}
	return codeDone
}

// taskOf splits the name of a task from its arguments. A step of a release has two words.
func taskOf(arguments []string) (string, []string) {
	words := min(1, len(arguments))
	if words == 1 && arguments[0] == "release" {
		words = min(2, len(arguments))
	}
	return strings.Join(arguments[:words], " "), arguments[words:]
}

func (b buildTool) refuse(err error) int {
	b.say(b.stderr, fmt.Sprintf("build: %v\n%s", err, usage()))
	return codeUsage
}

// fail also shows the error on the page of the run, so that nobody must search it in the log.
func (b buildTool) fail(task string, err error) {
	b.say(b.stderr, fmt.Sprintf("build %s: %v\n", task, err))
	b.annotate("error", task, err.Error())
}

// annotate writes a command of GitHub Actions. The marks for a new line keep a text from outside
// from being a second command.
func (b buildTool) annotate(level, task, text string) {
	if b.variable("GITHUB_ACTIONS") != "true" {
		return
	}
	text = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A").Replace(text)
	b.say(b.stdout, fmt.Sprintf("::%s title=build %s::%s\n", level, task, text))
}

// say has no error: without an output, nobody can read one.
func (b buildTool) say(to io.Writer, text string) { _, _ = io.WriteString(to, text) }
