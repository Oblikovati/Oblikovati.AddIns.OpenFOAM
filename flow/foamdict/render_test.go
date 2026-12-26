// SPDX-License-Identifier: GPL-3.0-or-later

package foamdict_test

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/foamdict"
)

const header = "FoamFile\n{\n    version 2.0;\n    format ascii;\n    class dictionary;\n    object sample;\n}\n"

// body renders root and returns the text after the FoamFile header.
func body(t *testing.T, root foamdict.Dict) string {
	t.Helper()
	got, err := foamdict.Render("dictionary", "sample", root)
	if err != nil {
		t.Fatal(err)
	}
	text, found := strings.CutPrefix(string(got), header)
	if !found {
		t.Fatalf("no FoamFile header in\n%s", got)
	}
	return text
}

func one(key string, value foamdict.Value) foamdict.Dict {
	return foamdict.Dict{}.With(key, value)
}

func TestRenderWritesNestedEntriesInOrder(t *testing.T) {
	root := foamdict.Dict{}.
		With("dimensions", foamdict.Word("dimless")).
		With("walls", foamdict.Dict{}.With("type", foamdict.Word("noSlip"))).
		With("point", foamdict.Vector{0.1, 0, -2e-7})
	got, err := foamdict.Render("dictionary", "sample", root)
	if err != nil {
		t.Fatal(err)
	}
	want := "FoamFile\n{\n    version 2.0;\n    format ascii;\n    class dictionary;\n    object sample;\n}\n" +
		"dimensions dimless;\nwalls\n{\n    type noSlip;\n}\npoint (0.1 0 -2e-07);\n"
	if string(got) != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestRenderRefusesValuesThatChangeTheStructure(t *testing.T) {
	for _, bad := range []foamdict.Value{
		foamdict.Word("a;b"), foamdict.Word("#calc"), foamdict.Word(""), foamdict.Text("x\"y"),
		foamdict.Text("${HOME}"), foamdict.Scalar(math.NaN()), foamdict.Scalar(math.Inf(1)),
	} {
		if _, err := foamdict.Render("dictionary", "x", foamdict.Dict{}.With("k", bad)); err == nil {
			t.Errorf("value %#v: expected an error", bad)
		}
	}
}

func TestRenderRefusesUnsafeAtoms(t *testing.T) {
	bad := []foamdict.Value{
		foamdict.Scalar(math.Inf(-1)), foamdict.Vector{0, math.NaN(), 0},
		foamdict.Text("a\nb"), foamdict.Text("a\rb"), foamdict.Text("#codeStream"), foamdict.Text(`end\`),
		foamdict.Text("\x00"), foamdict.Text("\xff"),
		foamdict.Sequence{}, foamdict.List{nil}, foamdict.List{foamdict.Word("a}")},
		foamdict.Sequence{foamdict.Word("a b")}, foamdict.Uniform{}, foamdict.Uniform{Value: foamdict.Word("$x")},
		foamdict.Uniform{Value: foamdict.Dict{}}, foamdict.Dimensioned{Value: foamdict.Dict{}}, nil,
	}
	for _, r := range " \t\n\"';{}()[]$#/\\\x00é" {
		bad = append(bad, foamdict.Word("a"+string(r)+"b"))
	}
	for _, value := range bad {
		if _, err := foamdict.Render("dictionary", "x", one("k", value)); err == nil {
			t.Errorf("value %#v: expected an error", value)
		}
	}
}

func TestRenderRefusesUnsafeKeys(t *testing.T) {
	for _, key := range []string{"", "a b", "a;", "#include", "$k", "a{", "a/b", "div(phi", "a)(", "(a)", "1", "\"a\""} {
		if _, err := foamdict.Render("dictionary", "x", one(key, foamdict.Integer(1))); err == nil {
			t.Errorf("key %q: expected an error", key)
		}
	}
}

func TestRenderRefusesABadHeaderName(t *testing.T) {
	for _, names := range [][2]string{{"dictionary;", "x"}, {"dictionary", "x}"}, {"", "x"}} {
		if _, err := foamdict.Render(names[0], names[1], foamdict.Dict{}); err == nil {
			t.Errorf("class %q object %q: expected an error", names[0], names[1])
		}
	}
}

func TestRenderRefusesADuplicateKey(t *testing.T) {
	twice := one("nu", foamdict.Integer(1)).With("nu", foamdict.Integer(2))
	for _, root := range []foamdict.Dict{twice, one("outer", twice), one("FoamFile", foamdict.Dict{})} {
		_, err := foamdict.Render("dictionary", "x", root)
		key := root.Entries[0].Key
		if key == "outer" {
			key = "nu"
		}
		if err == nil || !strings.Contains(err.Error(), "duplicate") || !strings.Contains(err.Error(), key) {
			t.Errorf("key %q: got error %v, want one with the key and \"duplicate\"", key, err)
		}
	}
}

func TestErrorNamesTheEntry(t *testing.T) {
	_, err := foamdict.Render("dictionary", "x", one("walls", one("type", foamdict.Word("a;b"))))
	for _, part := range []string{"walls", "type", "a;b", "expected"} {
		if err == nil || !strings.Contains(err.Error(), part) {
			t.Fatalf("got error %v, want it to contain %q", err, part)
		}
	}
}

func TestUniformVectorField(t *testing.T) {
	got := body(t, one("internalField", foamdict.Uniform{Value: foamdict.Vector{1, 0, 0}}))
	if want := "internalField uniform (1 0 0);\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSchemeEntry(t *testing.T) {
	got := body(t, one("div(phi,U)", foamdict.Scheme("bounded Gauss linearUpwind grad(U)")))
	if want := "div(phi,U) bounded Gauss linearUpwind grad(U);\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	for _, bad := range []foamdict.Scheme{"grad(U", "a;b", "", "  ", ")(", "a\nb", "$a", "#a", "a/b"} {
		if _, err := foamdict.Render("dictionary", "x", one("k", bad)); err == nil {
			t.Errorf("scheme %q: expected an error", bad)
		}
	}
}

func TestDictInAList(t *testing.T) {
	patch := one("type", foamdict.Word("patch"))
	got := body(t, one("boundary", foamdict.List{
		foamdict.Sequence{foamdict.Word("inlet"), patch},
		foamdict.Sequence{foamdict.Word("outlet"), patch},
	}))
	want := "boundary (inlet\n{\n    type patch;\n} outlet\n{\n    type patch;\n});\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestNestedDictInAListIsIndented(t *testing.T) {
	feature := one("file", foamdict.Text("features.obj")).With("level", foamdict.Integer(2))
	got := body(t, one("mesh", one("features", foamdict.List{feature, feature})))
	block := "\n    {\n        file \"features.obj\";\n        level 2;\n    }"
	if want := "mesh\n{\n    features (" + block + block + ");\n}\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestScalarKinds(t *testing.T) {
	root := foamdict.Dict{}.
		With("on", foamdict.Switch(true)).
		With("off", foamdict.Switch(false)).
		With("ranks", foamdict.Integer(-4)).
		With("big", foamdict.Scalar(1e21)).
		With("none", foamdict.List{}).
		With("cells", foamdict.Sequence{foamdict.Word("hex"), foamdict.List{foamdict.Integer(0), foamdict.Integer(1)}})
	want := "on true;\noff false;\nranks -4;\nbig 1e+21;\nnone ();\ncells hex (0 1);\n"
	if got := body(t, root); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestKeyErrorStatesTheRule(t *testing.T) {
	_, err := foamdict.Render("dictionary", "x", one("div(phi,U", foamdict.Integer(1)))
	want := `render "x": key "div(phi,U": expected a letter or '_', then printable ASCII with balanced ( ) ` +
		`and no space or any of "';{}[]$#/\`
	if err == nil || err.Error() != want {
		t.Fatalf("got error %q, want %q", err, want)
	}
}

func TestDimensionedWithoutAValueIsRefused(t *testing.T) {
	_, err := foamdict.Render("dictionary", "x", one("nu", foamdict.Dimensioned{}))
	for _, part := range []string{`entry "nu"`, "<nil>", "expected"} {
		if err == nil || !strings.Contains(err.Error(), part) {
			t.Fatalf("got error %v, want it to contain %q", err, part)
		}
	}
}

func TestDimensionSetAlone(t *testing.T) {
	got := body(t, one("dimensions", foamdict.Dimensions{0, 2, -1}))
	if want := "dimensions [0 2 -1 0 0 0 0];\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestDimensionedValue(t *testing.T) {
	viscosity := foamdict.Dimensions{0, 2, -1}
	got := body(t, one("nu", foamdict.Dimensioned{Dimensions: viscosity, Value: foamdict.Scalar(1e-6)}))
	if want := "nu [0 2 -1 0 0 0 0] 1e-06;\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestWithDoesNotChangeTheReceiver(t *testing.T) {
	base := foamdict.Dict{Entries: make([]foamdict.Entry, 0, 4)}.With("a", foamdict.Integer(1))
	first := base.With("b", foamdict.Integer(2))
	base.With("c", foamdict.Integer(3))
	if len(base.Entries) != 1 || first.Entries[1].Key != "b" {
		t.Fatalf("got base %v and copy %v", base, first)
	}
}

func TestEqualTreesGiveEqualBytes(t *testing.T) {
	root := one("point", foamdict.Vector{1.0 / 3, 2e-9, -5})
	first, err := foamdict.Render("dictionary", "x", root)
	if err != nil {
		t.Fatal(err)
	}
	second, _ := foamdict.Render("dictionary", "x", root)
	if !bytes.Equal(first, second) {
		t.Fatalf("got\n%s\nand\n%s", first, second)
	}
}
