// SPDX-License-Identifier: GPL-3.0-or-later

// Package platform has the systems for which Flow is built, and the runner of GitHub Actions
// for each of them.
package platform

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Platform is one build of the add-in. Name is the key of the add-in catalogue.
type Platform struct {
	Name   string `json:"platform"`
	System string `json:"system"` // GOOS
	Chip   string `json:"chip"`   // GOARCH
	Runner string `json:"runner"` // the label of the runner that builds it
}

// The runners have fixed versions, so that a new image of GitHub changes nothing unseen. The
// oldest image that is supported gives a library that the most systems can load.
const (
	linuxRunner    = "ubuntu-24.04"
	linuxArmRunner = "ubuntu-24.04-arm"
	macRunner      = "macos-15"
	windowsRunner  = "windows-2025"
)

// The library needs a C compiler of its system. That of macOS builds for both chips, so
// darwin-amd64 needs no runner with an Intel processor.
var all = []Platform{
	{"linux-amd64", "linux", "amd64", linuxRunner},
	{"linux-arm64", "linux", "arm64", linuxArmRunner},
	{"darwin-arm64", "darwin", "arm64", macRunner},
	{"darwin-amd64", "darwin", "amd64", macRunner},
	{"windows-amd64", "windows", "amd64", windowsRunner},
	{"js-wasm", "js", "wasm", linuxRunner},
}

// All gives each platform of a release.
//
//	for _, p := range platform.All() { names = append(names, p.Name) }
func All() []Platform { return slices.Clone(all) }

// Named finds a platform by its name.
//
//	p, err := platform.Named("linux-amd64")
func Named(name string) (Platform, error) {
	at := slices.IndexFunc(all, func(p Platform) bool { return p.Name == name })
	if at < 0 {
		return Platform{}, fmt.Errorf("platform %q: expected one of %s", name, strings.Join(names(), ", "))
	}
	return all[at], nil
}

func names() []string {
	var found []string
	for _, p := range all {
		found = append(found, p.Name)
	}
	return found
}

// Selected gives the platforms that the runners of one system build: "linux", "darwin",
// "windows", or "all". The browser build is one of linux.
//
//	platforms, err := platform.Selected("darwin")
func Selected(system string) ([]Platform, error) {
	if system == "all" {
		return All(), nil
	}
	runners := map[string][]string{"linux": {linuxRunner, linuxArmRunner}, "darwin": {macRunner}, "windows": {windowsRunner}}[system]
	if runners == nil {
		return nil, fmt.Errorf("--platform %q: expected all, linux, darwin, or windows", system)
	}
	return slices.DeleteFunc(All(), func(p Platform) bool { return !slices.Contains(runners, p.Runner) }), nil
}

// BuiltOn gives the platforms that a computer can build.
//
//	here := platform.BuiltOn(runtime.GOOS, runtime.GOARCH)
func BuiltOn(system, chip string) []Platform {
	return slices.DeleteFunc(All(), func(p Platform) bool {
		own := p.System == system && (p.Chip == chip || system == "darwin")
		return !own && p.System != "js"
	})
}

// Matrix is the matrix of a job in GitHub Actions.
//
//	text, err := platform.Matrix(platform.All()) // {"include":[{"platform":"linux-amd64",...
func Matrix(platforms []Platform) (string, error) {
	text, err := json.Marshal(struct {
		Include []Platform `json:"include"`
	}{platforms})
	return string(text), err
}

// LibraryExtension is the one by which the host finds the library.
//
//	name := "oblikovati-flow" + p.LibraryExtension() // oblikovati-flow.so
func (p Platform) LibraryExtension() string {
	switch p.System {
	case "windows":
		return ".dll"
	case "darwin":
		return ".dylib"
	case "js":
		return ".wasm"
	}
	return ".so"
}
