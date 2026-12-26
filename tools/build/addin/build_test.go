// SPDX-License-Identifier: GPL-3.0-or-later

package addin_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/tools/build/addin"
	"oblikovati.org/flow/tools/build/librarytest"
	"oblikovati.org/flow/tools/build/platform"
	"oblikovati.org/flow/tools/build/program"
	"oblikovati.org/flow/tools/build/programtest"
)

// workshop is a source folder with a fake go tool.
type workshop struct {
	builder addin.Builder
	fake    *programtest.FakeRunner
	library []byte // what the fake go build writes

	api, goRoot string // the folders of the API module and of Go
}

func newWorkshop(t *testing.T, system string) *workshop {
	t.Helper()
	w := &workshop{library: librarytest.Of(system, addin.ABI()...)}
	module := t.TempDir()
	writeFile(t, filepath.Join(module, "include", "oblikovati_addin.h"), "/* the ABI */")
	writeFile(t, filepath.Join(module, "LICENSE"), "Apache\r\nLicense")
	w.api, w.goRoot = module, t.TempDir()
	writeFile(t, filepath.Join(w.goRoot, "LICENSE"), "BSD")
	w.fake = &programtest.FakeRunner{Answers: map[string]programtest.Answer{
		"go mod download": {},
		"go list -m":      {Output: module + "\n"},
		"go env GOROOT":   {Output: w.goRoot + "\n"},
		"go test":         {},
		"go build":        {Work: w.build},
	}}
	w.builder = addin.Builder{Root: t.TempDir(), Runner: w.fake}
	return w
}

func (w *workshop) build(command program.Command) (string, error) {
	return "", programtest.WriteOutput(command, w.library)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(content), 0o600)); err != nil {
		t.Fatal(err)
	}
}

func mustPlatform(t *testing.T, name string) platform.Platform {
	t.Helper()
	p, err := platform.Named(name)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestHeaderComesFromTheAPIModule(t *testing.T) {
	w := newWorkshop(t, "linux")
	if err := w.builder.Header(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(w.builder.Root, "include", "oblikovati_addin.h"))
	if err != nil || string(got) != "/* the ABI */" {
		t.Errorf("got the header %q, %v", got, err)
	}
	if !slices.Contains(w.fake.Environment("go list"), "GOWORK=off") {
		t.Error("the go tool reads a go.work of a folder above, want GOWORK=off")
	}
}

func TestLibraryIsBuiltWithCAndChecked(t *testing.T) {
	w := newWorkshop(t, "windows")
	path, err := w.builder.Library(context.Background(), mustPlatform(t, "windows-amd64"), "build")
	if err != nil || path != filepath.Join(w.builder.Root, "build", "oblikovati-flow.dll") {
		t.Fatalf("got the library %q, %v", path, err)
	}
	for _, want := range []string{"CGO_ENABLED=1", "GOOS=windows", "GOARCH=amd64", "GOFLAGS="} {
		if got := w.fake.Environment("go build"); !slices.Contains(got, want) {
			t.Errorf("got the variables %q, want %s", got, want)
		}
	}
	// Without the two last flags, a build in a different folder gives different bytes.
	for _, want := range []string{"-buildmode=c-shared", "-trimpath", "-ldflags=-buildid="} {
		if line := w.fake.Lines("go build")[0]; !strings.Contains(line, want) {
			t.Errorf("got %q, want %s", line, want)
		}
	}
	w.library = librarytest.Of("windows", "ObkFree")
	if _, err := w.builder.Library(context.Background(), mustPlatform(t, "windows-amd64"), "build"); err == nil || !strings.Contains(err.Error(), "ObkAddInId") {
		t.Errorf("got the error %v, want the missing functions", err)
	}
}

func TestBrowserModuleIsBuiltWithoutC(t *testing.T) {
	w := newWorkshop(t, "js")
	path, err := w.builder.Library(context.Background(), mustPlatform(t, "js-wasm"), "build")
	if err != nil || filepath.Base(path) != "oblikovati-flow.wasm" {
		t.Fatalf("got the module %q, %v", path, err)
	}
	if line := w.fake.Lines("go build")[0]; strings.Contains(line, "c-shared") || !slices.Contains(w.fake.Environment("go build"), "CGO_ENABLED=0") {
		t.Errorf("got %q with %q, want a usual build without C", line, w.fake.Environment("go build"))
	}
	if len(w.fake.Lines("go mod download")) > 0 {
		t.Error("the browser build needs no header of C")
	}
}

func TestNativeRunsTheTestsBeforeTheBuild(t *testing.T) {
	w := newWorkshop(t, "darwin")
	if err := w.builder.Native(context.Background(), mustPlatform(t, "darwin-arm64")); err != nil {
		t.Fatal(err)
	}
	var steps []string
	for _, line := range w.fake.Lines("go ") {
		steps = append(steps, strings.Join(strings.Fields(line)[:2], " "))
	}
	if at := slices.Index(steps, "go test"); at < 0 || at > slices.Index(steps, "go build") {
		t.Fatalf("got the steps %q, want the tests before the build", steps)
	}
	environment := w.fake.Environment("go test")
	temporary := filepath.Join(w.builder.Root, "build", ".tmp")
	for _, want := range []string{"CGO_ENABLED=0", "TMP=" + temporary, "TEMP=" + temporary, "TMPDIR=" + temporary} {
		if !slices.Contains(environment, want) {
			t.Errorf("got the variables %q, want %s", environment, want)
		}
	}
	if info, err := os.Stat(temporary); err != nil || !info.IsDir() {
		t.Errorf("got %v, want the temporary folder before the tests", err)
	}
}

func TestAFailedTestStopsTheNativeCheck(t *testing.T) {
	w := newWorkshop(t, "linux")
	w.fake.Answers["go test"] = programtest.Answer{Err: errors.New("one test failed")}
	err := w.builder.Native(context.Background(), mustPlatform(t, "linux-amd64"))
	if err == nil || !strings.Contains(err.Error(), "one test failed") || len(w.fake.Lines("go build")) > 0 {
		t.Errorf("got the error %v and the builds %q, want no build", err, w.fake.Lines("go build"))
	}
}
