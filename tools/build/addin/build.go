// SPDX-License-Identifier: GPL-3.0-or-later

// Package addin builds and checks the library of the desktop and the module of the browser.
package addin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"oblikovati.org/flow/tools/build/platform"
	"oblikovati.org/flow/tools/build/program"
)

// APIModule is the only module that the add-in links.
const APIModule = "oblikovati.org/api"

// LibraryName is the name of each library without its extension.
const LibraryName = "oblikovati-flow"

const headerName = "oblikovati_addin.h"

// Builder builds the source below Root with the go tool.
//
//	b := addin.Builder{Root: ".", Runner: program.System{Shown: os.Stderr}}
type Builder struct {
	Root   string
	Runner program.Runner
}

// GoVariables keep the settings of a person out of the build: a go.work of a folder above does
// not list this module, and flags or a different go tool give other bytes.
//
//	command.Environment = addin.GoVariables("CGO_ENABLED=0")
func GoVariables(more ...string) []string {
	return append([]string{"GOWORK=off", "GOFLAGS=", "GOTOOLCHAIN=" + runtime.Version()}, more...)
}

// sameBytes are the flags that keep the folder of the source out of a library. The build ID of
// a package with C comes also from this folder.
var sameBytes = []string{"-trimpath", "-ldflags=-buildid="}

// Header copies the C header of the ABI from the API module to include/. It does so before each
// build, so an old copy cannot stay after a change of go.mod.
//
//	err := b.Header(ctx)
func (b Builder) Header(ctx context.Context) error {
	folder, err := b.moduleFolder(ctx)
	if err != nil {
		return err
	}
	text, err := os.ReadFile(filepath.Join(folder, "include", headerName))
	if err != nil {
		return fmt.Errorf("C header of %s: %w", APIModule, err)
	}
	include := filepath.Join(b.Root, "include")
	return errors.Join(os.MkdirAll(include, 0o755), os.WriteFile(filepath.Join(include, headerName), text, 0o644))
}

// moduleFolder is the folder of the API module in the version of go.mod.
func (b Builder) moduleFolder(ctx context.Context) (string, error) {
	download := program.Command{Folder: b.Root, Environment: GoVariables(), Argv: []string{"go", "mod", "download", APIModule}}
	if err := b.Runner.Show(ctx, download); err != nil {
		return "", err
	}
	return b.goAnswer(ctx, "list", "-m", "-f", "{{.Dir}}", APIModule)
}

func (b Builder) goAnswer(ctx context.Context, arguments ...string) (string, error) {
	text, err := b.Runner.Output(ctx, program.Command{Folder: b.Root, Environment: GoVariables(), Argv: append([]string{"go"}, arguments...)})
	return strings.TrimSpace(text), err
}

// Library builds the library of a platform into a folder below Root, checks its exports, and
// gives its path. The library has the commit of its source, but nothing of this computer.
//
//	path, err := b.Library(ctx, linux, "build") // build/oblikovati-flow.so
func (b Builder) Library(ctx context.Context, target platform.Platform, folder string) (string, error) {
	name := filepath.Join(folder, LibraryName+target.LibraryExtension())
	variables := GoVariables("GOOS="+target.System, "GOARCH="+target.Chip, "CGO_ENABLED=1")
	argv := append([]string{"go", "build"}, append(sameBytes, "-buildmode=c-shared", "-o", name, ".")...)
	if target.System == "js" {
		variables = GoVariables("GOOS="+target.System, "GOARCH="+target.Chip, "CGO_ENABLED=0")
		argv = append([]string{"go", "build"}, append(sameBytes, "-o", name, ".")...)
	} else if err := b.Header(ctx); err != nil {
		return "", err
	}
	path := filepath.Join(b.Root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := b.Runner.Show(ctx, program.Command{Folder: b.Root, Environment: variables, Argv: argv}); err != nil {
		return "", err
	}
	return path, CheckExports(path, target.System)
}

// Native proves the source on this computer: the unit tests without C, then the library with C.
// It needs no make, which macOS and Windows do not have.
//
//	err := b.Native(ctx, here)
func (b Builder) Native(ctx context.Context, here platform.Platform) error {
	// OpenFOAM refuses a path with a space or a "~", and the usual temporary folder of Windows
	// has them, for example C:\Users\RUNNER~1. The go tool does not look into a folder with a dot.
	temporary, err := filepath.Abs(filepath.Join(b.Root, "build", ".tmp"))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(temporary, 0o755); err != nil {
		return err
	}
	tests := program.Command{Folder: b.Root, Argv: []string{"go", "test", "-count=1", "./..."},
		Environment: GoVariables("CGO_ENABLED=0", "TMP="+temporary, "TEMP="+temporary, "TMPDIR="+temporary)}
	if err := b.Runner.Show(ctx, tests); err != nil {
		return err
	}
	_, err = b.Library(ctx, here, "build")
	return err
}
