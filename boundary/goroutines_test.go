// SPDX-License-Identifier: GPL-3.0-or-later

package boundary_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// guardedFolders have the code that runs inside the desktop. A panic in a goroutine without
// a guard ends the desktop, and the user loses the work that is not saved.
var guardedFolders = []string{".", "flow/session", "flow/pipeline", "flow/foamrun", "flow/hostlink", "flow/panels", "flow/picture"}

// plainGoroutines only wait for the system and call one function of the standard library.
var plainGoroutines = []string{"flow/pipeline/fields.go: context.AfterFunc", "flow/foamrun/program.go: go"}

func TestGoroutinesStartThroughTheGuard(t *testing.T) {
	var starts []string
	for _, folder := range guardedFolders {
		starts = append(starts, goroutineStarts(t, "..", folder)...)
	}
	if !slices.Equal(starts, plainGoroutines) {
		t.Errorf("got the starts %q, want only %q: use the package flow/guard", starts, plainGoroutines)
	}
}

func TestGoroutineStartsAreFound(t *testing.T) {
	root := t.TempDir()
	writeSource(t, root, "x.go", `package x

func start() {
	go work()
	time.AfterFunc(1, work)
	var group sync.WaitGroup
	keeper.Go("work", work)
}
`)
	writeSource(t, root, "x_test.go", "package x\n\nfunc test() { go work() }\n")
	if got, want := goroutineStarts(t, root, "."), []string{"x.go: go", "x.go: time.AfterFunc", "x.go: sync.WaitGroup"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// goroutineStarts gives a "file: start" entry for each start in the source of one folder. A
// wait group counts also, because its method Go starts a goroutine.
func goroutineStarts(t *testing.T, root, folder string) []string {
	t.Helper()
	files, err := os.ReadDir(filepath.Join(root, folder))
	if err != nil && !os.IsNotExist(err) { // a later plan task makes some of the folders
		t.Fatal(err)
	}
	var starts []string
	for _, file := range files {
		if !strings.HasSuffix(file.Name(), ".go") || strings.HasSuffix(file.Name(), "_test.go") {
			continue
		}
		source, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, folder, file.Name()), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(source, func(node ast.Node) bool {
			if start := startOf(node); start != "" {
				starts = append(starts, path.Join(folder, file.Name())+": "+start)
			}
			return true
		})
	}
	return starts
}

func startOf(node ast.Node) string {
	switch n := node.(type) {
	case *ast.GoStmt:
		return "go"
	case *ast.SelectorExpr:
		name := n.Sel.Name
		if from, isName := n.X.(*ast.Ident); isName && (name == "AfterFunc" || from.Name+"."+name == "sync.WaitGroup") {
			return from.Name + "." + name
		}
	}
	return ""
}
