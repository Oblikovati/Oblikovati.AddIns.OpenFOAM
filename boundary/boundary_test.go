// SPDX-License-Identifier: GPL-3.0-or-later

package boundary_test

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/boundary"
)

const hostAPI = "oblikovati.org/api"

// hostPackages are the folders that can import the API of the host. The engine is not in
// the list, so it works without a host. "." is the root package.
var hostPackages = []string{".", "flow/hostlink", "flow/hosttest", "flow/panels", "flow/picture", "flow/session", "livetest"}

func TestModuleImportsOnlyStandardLibraryAndItself(t *testing.T) {
	foreign, err := boundary.ForeignImports("..", []string{"oblikovati.org/flow"})
	if err != nil {
		t.Fatal(err)
	}
	foreign = slices.DeleteFunc(foreign, isHostImport)
	if len(foreign) != 0 {
		t.Fatalf("foreign imports %v: expected only the standard library and oblikovati.org/flow, and %s only in %v", foreign, hostAPI, hostPackages)
	}
}

// The build tool must work in a source with a fault in the product, and no package of the
// product may need the tool.
func TestTheBuildToolIsApartFromTheProduct(t *testing.T) {
	foreign, err := boundary.ForeignImports("../tools", []string{"oblikovati.org/flow/tools/build"})
	if err != nil || len(foreign) > 0 {
		t.Errorf("got the imports %q, %v of tools/, want only the standard library and tools/build", foreign, err)
	}
	engine, err := boundary.ForeignImports("..", []string{"oblikovati.org/flow/flow", hostAPI})
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range engine {
		if strings.Contains(entry, ": oblikovati.org/flow/tools/") && !strings.HasPrefix(entry, "tools/") {
			t.Errorf("%s: want no import of the build tool", entry)
		}
	}
}

// isHostImport tells if a "file: import" entry is an import of the host API in one of the
// hostPackages.
func isHostImport(entry string) bool {
	file, imported, _ := strings.Cut(entry, ": ")
	return slices.Contains(hostPackages, path.Dir(file)) && (imported == hostAPI || strings.HasPrefix(imported, hostAPI+"/"))
}

func TestOnlyHostPackagesImportTheHostAPI(t *testing.T) {
	for entry, want := range map[string]bool{
		"export.go: oblikovati.org/api/client":              true,
		"flow/hostlink/link.go: oblikovati.org/api/wire":    true,
		"flow/hosttest/desk.go: oblikovati.org/api":         true,
		"flow/domain/facets.go: oblikovati.org/api/types":   false,
		"flow/hostlink/deep/x.go: oblikovati.org/api/types": false,
		"cmd/flowcase/main.go: oblikovati.org/api/client":   false,
		"flow/hostlink/link.go: oblikovati.org/apiextra":    false,
		"flow/session/x.go: github.com/acme/y":              false,
	} {
		if got := isHostImport(entry); got != want {
			t.Errorf("%s: got %v, want %v", entry, got, want)
		}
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
