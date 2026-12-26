// SPDX-License-Identifier: GPL-3.0-or-later

package platform_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/tools/build/platform"
)

func namesOf(platforms []platform.Platform) string {
	var names []string
	for _, p := range platforms {
		names = append(names, p.Name)
	}
	return strings.Join(names, " ")
}

func TestSelectedPlatforms(t *testing.T) {
	for system, want := range map[string]string{
		"all":     "linux-amd64 linux-arm64 darwin-arm64 darwin-amd64 windows-amd64 js-wasm",
		"linux":   "linux-amd64 linux-arm64 js-wasm",
		"darwin":  "darwin-arm64 darwin-amd64",
		"windows": "windows-amd64",
	} {
		if got, err := platform.Selected(system); err != nil || namesOf(got) != want {
			t.Errorf("%s: got %q, %v, want %q", system, namesOf(got), err, want)
		}
	}
	if _, err := platform.Selected("beos"); err == nil || !strings.Contains(err.Error(), "beos") {
		t.Errorf("got the error %v, want one that names beos", err)
	}
}

func TestPlatformsOfThisComputer(t *testing.T) {
	for system, want := range map[string]string{
		"linux amd64":   "linux-amd64 js-wasm",
		"linux arm64":   "linux-arm64 js-wasm",
		"darwin arm64":  "darwin-arm64 darwin-amd64 js-wasm",
		"windows amd64": "windows-amd64 js-wasm",
	} {
		name, chip, _ := strings.Cut(system, " ")
		if got := namesOf(platform.BuiltOn(name, chip)); got != want {
			t.Errorf("%s: got %q, want %q", system, got, want)
		}
	}
}

func TestMatrixHasARunnerForEachPlatform(t *testing.T) {
	text, err := platform.Matrix(platform.All())
	if err != nil {
		t.Fatal(err)
	}
	var matrix struct{ Include []map[string]string }
	if err := json.Unmarshal([]byte(text), &matrix); err != nil || len(matrix.Include) != 6 {
		t.Fatalf("got %s, %v, want 6 entries", text, err)
	}
	runners := map[string]string{}
	for _, entry := range matrix.Include {
		runners[entry["platform"]] = entry["runner"]
	}
	if runners["linux-arm64"] != "ubuntu-24.04-arm" || runners["darwin-amd64"] != runners["darwin-arm64"] || runners["js-wasm"] != runners["linux-amd64"] {
		t.Errorf("got the runners %v", runners)
	}
	if strings.Contains(text, "latest") {
		t.Errorf("got %s, want no runner that changes by itself", text)
	}
}

func TestNamedPlatformAndItsLibrary(t *testing.T) {
	var extensions []string
	for _, name := range []string{"linux-arm64", "darwin-amd64", "windows-amd64", "js-wasm"} {
		p, err := platform.Named(name)
		if err != nil {
			t.Fatal(err)
		}
		extensions = append(extensions, p.LibraryExtension())
	}
	if want := []string{".so", ".dylib", ".dll", ".wasm"}; !slices.Equal(extensions, want) {
		t.Errorf("got %q, want %q", extensions, want)
	}
	if _, err := platform.Named("linux-386"); err == nil || !strings.Contains(err.Error(), "linux-386") || !strings.Contains(err.Error(), "js-wasm") {
		t.Errorf("got the error %v, want one with the wrong and the permitted names", err)
	}
}
