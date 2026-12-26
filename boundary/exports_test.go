// SPDX-License-Identifier: GPL-3.0-or-later

package boundary_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// guardCalls run their work in the guard of the library: guarded in export.go, and Do of the
// guard and reply of the add-in in both files.
var guardCalls = []string{"guarded", "Do", "reply"}

// The host calls these functions. A panic in one of them ends the desktop, also when the
// function only copies a text or writes through a pointer of the host.
func TestEachFunctionForTheHostRunsInTheGuard(t *testing.T) {
	for file, want := range map[string]int{"export.go": 9, "browser.go": 6} {
		unguarded, count := hostFunctions(t, filepath.Join("..", file))
		if len(unguarded) != 0 || count != want {
			t.Errorf("%s: got %q outside the guard and %d functions, want none and %d", file, unguarded, count, want)
		}
	}
}

func TestUnguardedFunctionsAreFound(t *testing.T) {
	root := t.TempDir()
	writeSource(t, root, "x.go", `package x

// Good is for the host.
//
//export Good
func Good(call Call) (code C.int) {
	if call == nil {
		return C.ERR
	}
	return guarded("good", func() { *code = work() })
}

// Plain gives a constant.
//
//export Plain
func Plain() *C.char { return text }

// Late writes after the guard.
//
//export Late
func Late(resp **C.char) { guarded("late", func() {}); *resp = nil }

// Early works for an argument of the guard.
//
//export Early
func Early() { guarded(name(), func() {}) }

// inner is not for the host.
func inner() { work() }

func (b browserAddIn) Name() string { return b.name() }

func (b browserAddIn) reply() { work() }
`)
	unguarded, count := hostFunctions(t, filepath.Join(root, "x.go"))
	if want := []string{"Plain", "Late", "Early", "Name"}; !slices.Equal(unguarded, want) || count != 5 {
		t.Errorf("got %q of %d functions, want %q of 5", unguarded, count, want)
	}
}

// hostFunctions gives the functions of one file that work outside the guard, and the number of
// all its functions for the host: the exports of cgo and the public methods of browserAddIn.
func hostFunctions(t *testing.T, file string) (unguarded []string, count int) {
	t.Helper()
	source, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	for _, declared := range source.Decls {
		function, isFunction := declared.(*ast.FuncDecl)
		if !isFunction || !isForTheHost(function) {
			continue
		}
		count++
		if !isGuarded(function.Body) {
			unguarded = append(unguarded, function.Name.Name)
		}
	}
	return unguarded, count
}

func isForTheHost(f *ast.FuncDecl) bool {
	if f.Recv != nil {
		receiver, isName := f.Recv.List[0].Type.(*ast.Ident)
		return isName && receiver.Name == "browserAddIn" && f.Name.IsExported()
	}
	return f.Doc != nil && slices.ContainsFunc(f.Doc.List, func(line *ast.Comment) bool { return strings.HasPrefix(line.Text, "//export ") })
}

// isGuarded wants a guard, and outside it only comparisons and returns of plain values.
func isGuarded(body *ast.BlockStmt) bool {
	guards, works := 0, 0
	var look func(ast.Node) bool
	look = func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.CallExpr:
			if !slices.Contains(guardCalls, calledName(n)) {
				works++
				return false
			}
			guards++
			for _, argument := range n.Args {
				if _, isWork := argument.(*ast.FuncLit); !isWork {
					ast.Inspect(argument, look)
				}
			}
			return false
		case *ast.StarExpr, *ast.IndexExpr, *ast.SliceExpr:
			works++
		}
		return true
	}
	ast.Inspect(body, look)
	return guards > 0 && works == 0
}

func calledName(call *ast.CallExpr) string {
	switch f := call.Fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return f.Sel.Name
	}
	return ""
}
