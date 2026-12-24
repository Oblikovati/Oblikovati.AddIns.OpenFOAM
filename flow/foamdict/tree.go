// SPDX-License-Identifier: GPL-3.0-or-later

// Package foamdict builds OpenFOAM dictionary text from a syntax tree. Each
// atom is checked, so that a value cannot change the structure of the file or
// make OpenFOAM run code.
package foamdict

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Value is a node of the tree. Only this package can implement it.
type Value interface{ emit(w *emitter) error }

// Word is one unquoted token, for example noSlip.
type Word string

// Text is a string that is written with quotes, for example "F.*".
type Text string

// Scalar is a finite number.
type Scalar float64

// Integer is a whole number.
type Integer int

// Switch is written as true or false.
type Switch bool

// Vector is written as (x y z).
type Vector [3]float64

// List is written with parentheses around its values.
type List []Value

// Sequence is values with spaces between them: hex (0 1 2 3) simpleGrading (1 1 1).
type Sequence []Value

// Scheme is a discretisation scheme, for example "bounded Gauss linearUpwind grad(U)".
type Scheme string

// Dimensions is a dimension set alone: [0 2 -1 0 0 0 0], as in the
// "dimensions" entry of a field file.
type Dimensions [7]int

// Dimensioned is a dimension set before a value: [0 2 -1 0 0 0 0] 1e-06.
type Dimensioned struct {
	Dimensions Dimensions
	Value      Value
}

// Uniform is a field that has one value everywhere: uniform (1 0 0).
type Uniform struct{ Value Value }

// Entry is one keyword and its value.
type Entry struct {
	Key   string
	Value Value
}

// Dict is an ordered set of entries with keys that are all different.
type Dict struct{ Entries []Entry }

// With returns a copy of d with one more entry at the end.
//
// Example: walls := foamdict.Dict{}.With("type", foamdict.Word("noSlip"))
func (d Dict) With(key string, value Value) Dict {
	return Dict{Entries: append(slices.Clip(d.Entries), Entry{Key: key, Value: value})}
}

// wordBreakers end a token, quote it, or start a directive, variable or comment.
const wordBreakers = "\"';{}()[]$#/\\"

// keyBreakers are the wordBreakers that a key cannot have. A key can have
// balanced parentheses.
var keyBreakers = strings.NewReplacer("(", "", ")", "").Replace(wordBreakers)

// schemeMarks are the characters of a scheme that are not letters or digits.
const schemeMarks = " .,_-()"

func isWordRune(r rune) bool {
	return r > ' ' && r <= '~' && !strings.ContainsRune(wordBreakers, r)
}

func isKeyRune(r rune) bool { return isWordRune(r) || r == '(' || r == ')' }

func isLetter(r rune) bool { return r < utf8.RuneSelf && unicode.IsLetter(r) }

func isSchemeRune(r rune) bool {
	return isLetter(r) || (r >= '0' && r <= '9') || strings.ContainsRune(schemeMarks, r)
}

func isTextRune(r rune) bool { return unicode.IsPrint(r) && !strings.ContainsRune(`"$#\`, r) }

func only(s string, permitted func(rune) bool) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return !permitted(r) })
}

func isBalanced(s string) bool {
	depth := 0
	for _, r := range s {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth < 0 {
			return false
		}
	}
	return depth == 0
}

// checkKey wants a first letter or '_', because OpenFOAM does not accept a
// number or a list as a keyword.
func checkKey(key string) error {
	first, _ := utf8.DecodeRuneInString(key)
	if (isLetter(first) || first == '_') && only(key, isKeyRune) && isBalanced(key) {
		return nil
	}
	return fmt.Errorf("key %q: expected a letter or '_', then printable ASCII with balanced ( ) "+
		"and no space or any of %s", key, keyBreakers)
}

func (v Word) emit(w *emitter) error {
	if v == "" || !only(string(v), isWordRune) {
		return fmt.Errorf("word %q: expected printable ASCII with no space or any of %s", string(v), wordBreakers)
	}
	w.write(string(v))
	return nil
}

func (v Text) emit(w *emitter) error {
	if !utf8.ValidString(string(v)) || !only(string(v), isTextRune) {
		return fmt.Errorf(`text %q: expected printable UTF-8 with no ", $, #, or \`, string(v))
	}
	w.write(`"`, string(v), `"`)
	return nil
}

func (v Scheme) emit(w *emitter) error {
	s := string(v)
	if strings.TrimSpace(s) == "" || !only(s, isSchemeRune) || !isBalanced(s) {
		return fmt.Errorf("scheme %q: expected letters, digits, spaces, and . , _ - with balanced ( )", s)
	}
	w.write(s)
	return nil
}

func (v Scalar) emit(w *emitter) error {
	f := float64(v)
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return fmt.Errorf("scalar %g: expected a finite number", f)
	}
	w.write(strconv.FormatFloat(f, 'g', -1, 64))
	return nil
}

func (v Integer) emit(w *emitter) error { //nolint:unparam // Value needs the result
	w.write(strconv.Itoa(int(v)))
	return nil
}

func (v Switch) emit(w *emitter) error { //nolint:unparam // Value needs the result
	w.write(strconv.FormatBool(bool(v)))
	return nil
}

func (v Vector) emit(w *emitter) error {
	return List{Scalar(v[0]), Scalar(v[1]), Scalar(v[2])}.emit(w)
}

func (v List) emit(w *emitter) error {
	w.write("(")
	w.listDepth++
	err := w.spaced(v)
	w.listDepth--
	w.write(")")
	return err
}

func (v Sequence) emit(w *emitter) error {
	if len(v) == 0 {
		return fmt.Errorf("sequence %v: expected one value or more", []Value(v))
	}
	return w.spaced(v)
}

func (v Dimensions) emit(w *emitter) error { //nolint:unparam // Value needs the result
	w.write(fmt.Sprintf("[%d %d %d %d %d %d %d]", v[0], v[1], v[2], v[3], v[4], v[5], v[6]))
	return nil
}

func (v Dimensioned) emit(w *emitter) error {
	if err := v.Dimensions.emit(w); err != nil {
		return err
	}
	w.write(" ")
	return w.plain(v.Value)
}

func (v Uniform) emit(w *emitter) error {
	w.write("uniform ")
	return w.plain(v.Value)
}
