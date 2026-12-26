// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"oblikovati.org/flow/tools/build/programtest"
)

// office is the command line with a fake runner and a source folder of its own.
type office struct {
	tool           buildTool
	fake           *programtest.FakeRunner
	stdout, stderr bytes.Buffer
	variables      map[string]string
}

func newOffice(t *testing.T) *office {
	t.Helper()
	o := &office{fake: &programtest.FakeRunner{Answers: map[string]programtest.Answer{}}, variables: map[string]string{}}
	o.tool = buildTool{root: t.TempDir(), runner: o.fake, stdout: &o.stdout, stderr: &o.stderr,
		variable: func(name string) string { return o.variables[name] }, system: "linux", chip: "amd64"}
	return o
}

func (o *office) call(arguments ...string) int {
	o.stdout.Reset()
	o.stderr.Reset()
	return o.tool.execute(context.Background(), arguments)
}

// failedCall gives the message of a call.
func (o *office) failedCall(arguments ...string) string {
	o.call(arguments...)
	return o.stderr.String()
}

func TestMatrixIsTheOnlyTextOnTheStandardOutput(t *testing.T) {
	o := newOffice(t)
	if code := o.call("matrix", "--platform", "windows"); code != 0 {
		t.Fatalf("got the code %d and %s", code, o.stderr.String())
	}
	want := `{"include":[{"platform":"windows-amd64","system":"windows","chip":"amd64","runner":"windows-2025"}]}` + "\n"
	if got := o.stdout.String(); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if o.call("matrix"); !strings.Contains(o.stdout.String(), "js-wasm") {
		t.Errorf("got %s without a platform, want all of them", o.stdout.String())
	}
}

func TestAWrongCallShowsTheTasks(t *testing.T) {
	o := newOffice(t)
	for _, arguments := range [][]string{{}, {"deploy"}, {"matrix", "--system", "x"}, {"matrix", "extra"}, {"native", "extra"}, {"dup", "3"}} {
		if code := o.call(arguments...); code != 2 || !strings.Contains(o.stderr.String(), "usage:") {
			t.Errorf("%q: got the code %d and %q, want 2 and the usage", arguments, code, o.stderr.String())
		}
	}
	if first, _, _ := strings.Cut(o.failedCall("deploy"), "\n"); !strings.Contains(first, `task "deploy"`) || !strings.Contains(first, `expected one of ["dup"`) {
		t.Errorf("got the error %q, want the wrong task and the names of the tasks", first)
	}
	if o.call("help"); !strings.Contains(o.stdout.String(), "native") {
		t.Errorf("got the help %q", o.stdout.String())
	}
}

func TestAFailureIsAnAnnotationOnGitHub(t *testing.T) {
	o := newOffice(t)
	o.fake.Answers["npx"] = programtest.Answer{Err: errors.New("50% done\n::stop")}
	if code := o.call("dup"); code != 1 || strings.Contains(o.stdout.String(), "::error") {
		t.Fatalf("got the code %d and %q, want no annotation on this computer", code, o.stdout.String())
	}
	o.variables["GITHUB_ACTIONS"] = "true"
	o.call("dup")
	if want := "::error title=build dup::50%25 done%0A::stop\n"; o.stdout.String() != want {
		t.Errorf("got %q, want %q", o.stdout.String(), want)
	}
	if !strings.Contains(o.stderr.String(), "50% done") {
		t.Errorf("got the messages %q, want the reason", o.stderr.String())
	}
}

func TestNativeAndLibraryUseThePlatformOfTheComputer(t *testing.T) {
	o := newOffice(t)
	o.tool.system, o.tool.chip = "plan9", "386"
	for _, task := range []string{"native", "library"} {
		if code := o.call(task); code != 1 || !strings.Contains(o.stderr.String(), "plan9-386") {
			t.Errorf("%s: got the code %d and %q, want one that names the platform", task, code, o.stderr.String())
		}
	}
	o.tool.system, o.tool.chip = "linux", "amd64"
	o.fake.Answers["go"] = programtest.Answer{Err: errors.New("the go tool ran")}
	for _, task := range []string{"native", "library", "header"} {
		if code := o.call(task); code != 1 || !strings.Contains(o.stderr.String(), "the go tool ran") {
			t.Errorf("%s: got the code %d and %q, want the start of the go tool", task, code, o.stderr.String())
		}
	}
	if _, err := os.Stat(filepath.Join(o.tool.root, "build")); err != nil {
		t.Errorf("got %v, want the build folder in the source folder", err)
	}
}
