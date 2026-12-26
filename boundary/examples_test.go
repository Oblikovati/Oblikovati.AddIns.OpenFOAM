// SPDX-License-Identifier: GPL-3.0-or-later

package boundary_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A public function has a comment with its intent and one example of its use. A method of a
// private type is not public: only this module can call it, through an interface.
func TestPublicFunctionsHaveAnExample(t *testing.T) {
	for _, folder := range []string{"boundary", "cmd", "flow", "tools"} {
		if got := withoutExample(t, filepath.Join("..", folder)); len(got) != 0 {
			t.Errorf("%s: got the functions %q without an example in their comment, want none", folder, got)
		}
	}
	if got := exampleGaps(t, "../export.go"); len(got) != 0 {
		t.Errorf("got the functions %q without an example in their comment, want none", got)
	}
}

func TestFunctionsWithoutAnExampleAreFound(t *testing.T) {
	root := t.TempDir()
	writeSource(t, root, "x/x.go", `package x

// Good has one.
//
//	Good()
func Good() {}

// Old has one.
// Example: Old()
func Old() {}

// Plain has none.
func Plain() {}

func (p *Public) Method() {}

func (p private) Method() {}

func inner() {}
`)
	writeSource(t, root, "x/x_test.go", "package x\n\nfunc TestX() {}\n")
	if got, want := withoutExample(t, root), []string{"x.go: Plain", "x.go: Method"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func withoutExample(t *testing.T, root string) []string {
	t.Helper()
	var gaps []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			gaps = append(gaps, exampleGaps(t, path)...)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return gaps
}

func exampleGaps(t *testing.T, path string) []string {
	t.Helper()
	source, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	var gaps []string
	for _, declared := range source.Decls {
		if f, isFunction := declared.(*ast.FuncDecl); isFunction && isPublic(f) && !hasExample(f.Doc) {
			gaps = append(gaps, filepath.Base(path)+": "+f.Name.Name)
		}
	}
	return gaps
}

func isPublic(f *ast.FuncDecl) bool {
	if f.Recv == nil {
		return f.Name.IsExported()
	}
	receiver := f.Recv.List[0].Type
	if pointer, isPointer := receiver.(*ast.StarExpr); isPointer {
		receiver = pointer.X
	}
	name, isName := receiver.(*ast.Ident)
	return f.Name.IsExported() && isName && name.IsExported()
}

// hasExample finds the indented line of a code block, or the word that older comments use.
func hasExample(comment *ast.CommentGroup) bool {
	return comment != nil && slices.ContainsFunc(comment.List, func(line *ast.Comment) bool {
		return strings.HasPrefix(line.Text, "//\t") || strings.HasPrefix(line.Text, "// Example:")
	})
}
