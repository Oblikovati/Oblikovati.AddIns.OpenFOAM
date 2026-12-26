// SPDX-License-Identifier: GPL-3.0-or-later

// Package boundary checks which packages the source of the module imports. It
// keeps the engine free of dependencies outside the permitted list.
package boundary

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// ForeignImports returns a sorted "file: import" entry for each import below
// root that is not in the standard library and not at or below an allowed path.
// It does not read reference/ or build/ at root, or directories that the go
// tool ignores.
//
// Example: foreign, err := boundary.ForeignImports(".", []string{"oblikovati.org/flow"})
func ForeignImports(root string, allowed []string) ([]string, error) {
	sources, err := goSources(root)
	if err != nil {
		return nil, err
	}
	var foreign []string
	for _, source := range sources {
		found, err := foreignInFile(root, source, allowed)
		if err != nil {
			return nil, err
		}
		foreign = append(foreign, found...)
	}
	slices.Sort(foreign)
	return foreign, nil
}

func goSources(root string) ([]string, error) {
	var sources []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("walk %q: expected a readable directory tree: %w", path, err)
		}
		if entry.IsDir() && isUnbuilt(root, path) {
			return filepath.SkipDir
		}
		if !entry.IsDir() && filepath.Ext(path) == ".go" {
			sources = append(sources, path)
		}
		return nil
	})
	return sources, err
}

// isUnbuilt reports a directory that holds no source of this module.
func isUnbuilt(root, dir string) bool {
	if dir == root {
		return false
	}
	name := filepath.Base(dir)
	if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
		return true
	}
	atRoot := filepath.Dir(dir) == filepath.Clean(root)
	return atRoot && (name == "reference" || name == "build")
}

func foreignInFile(root, path string, allowed []string) ([]string, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
	if err != nil {
		return nil, fmt.Errorf("parse %q: expected a Go source file: %w", path, err)
	}
	name, err := filepath.Rel(root, path)
	if err != nil {
		return nil, fmt.Errorf("relate %q to %q: expected a path below the root: %w", path, root, err)
	}
	var foreign []string
	for _, spec := range file.Imports {
		imported, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, fmt.Errorf("import %s in %q: expected a quoted path: %w", spec.Path.Value, path, err)
		}
		if !isStandard(imported) && !isAllowed(imported, allowed) {
			foreign = append(foreign, filepath.ToSlash(name)+": "+imported)
		}
	}
	return foreign, nil
}

// isStandard relies on the Go rule that only a standard package has no dot in
// its first path element.
func isStandard(imported string) bool {
	first, _, _ := strings.Cut(imported, "/")
	return !strings.Contains(first, ".")
}

func isAllowed(imported string, allowed []string) bool {
	return slices.ContainsFunc(allowed, func(prefix string) bool {
		return imported == prefix || strings.HasPrefix(imported, prefix+"/")
	})
}
