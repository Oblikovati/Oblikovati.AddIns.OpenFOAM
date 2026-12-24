// SPDX-License-Identifier: GPL-3.0-or-later

package boundary_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/boundary"
)

func TestModuleImportsOnlyStandardLibraryAndItself(t *testing.T) {
	foreign, err := boundary.ForeignImports("..", []string{"oblikovati.org/flow"})
	if err != nil {
		t.Fatal(err)
	}
	if len(foreign) != 0 {
		t.Fatalf("foreign imports %v: expected only the standard library and oblikovati.org/flow", foreign)
	}
}

func TestForeignImportsFindsAThirdPartyPackage(t *testing.T) {
	root := t.TempDir()
	writeSource(t, root, "x.go", "package x\nimport _ \"github.com/acme/y\"\n")
	foreign, _ := boundary.ForeignImports(root, nil)
	if !slices.Equal(foreign, []string{"x.go: github.com/acme/y"}) {
		t.Fatalf("got %v", foreign)
	}
}

func TestForeignImportsAllowsOnlyWholePathElements(t *testing.T) {
	root := t.TempDir()
	writeSource(t, root, "x.go", `package x

import (
	_ "example.org/flow"
	_ "example.org/flow/sub"
	_ "example.org/flowextra"
	_ "go/ast"
)
`)
	foreign, err := boundary.ForeignImports(root, []string{"example.org/flow"})
	if err != nil || !slices.Equal(foreign, []string{"x.go: example.org/flowextra"}) {
		t.Fatalf("got %v, %v", foreign, err)
	}
}

func TestForeignImportsSortsAndSkipsUnbuiltDirectories(t *testing.T) {
	root := t.TempDir()
	source := "package x\nimport _ \"github.com/acme/y\"\n"
	for _, name := range []string{"b.go", "a/z.go", "flow/build/c.go", "reference/r.go", "build/s.go", ".hidden/h.go", "_old/o.go"} {
		writeSource(t, root, name, source)
	}
	foreign, err := boundary.ForeignImports(root, nil)
	want := []string{"a/z.go: github.com/acme/y", "b.go: github.com/acme/y", "flow/build/c.go: github.com/acme/y"}
	if err != nil || !slices.Equal(foreign, want) {
		t.Fatalf("got %v, %v: expected %v", foreign, err, want)
	}
}

func TestForeignImportsNamesTheFileThatDoesNotParse(t *testing.T) {
	root := t.TempDir()
	writeSource(t, root, "broken.go", "not go")
	_, err := boundary.ForeignImports(root, nil)
	if err == nil || !strings.Contains(err.Error(), "broken.go") {
		t.Fatalf("got %v: expected an error that names broken.go", err)
	}
}

func TestForeignImportsNamesTheRootThatIsMissing(t *testing.T) {
	root := filepath.Join(t.TempDir(), "absent")
	_, err := boundary.ForeignImports(root, nil)
	if err == nil || !strings.Contains(err.Error(), "absent") {
		t.Fatalf("got %v: expected an error that names the root", err)
	}
}

func writeSource(t *testing.T, root, name, source string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
}
