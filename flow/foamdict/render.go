// SPDX-License-Identifier: GPL-3.0-or-later

package foamdict

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

const indentStep = "    "

// headerKey is the dictionary that Render writes before the entries of root.
const headerKey = "FoamFile"

// emitter collects the text and knows where a value is in the tree.
type emitter struct {
	out   bytes.Buffer
	depth int // number of dictionaries around the current line
	// listDepth is above zero when a list holds the current value. Only there,
	// and as the value of an entry, can a dictionary be written.
	listDepth int
}

// Render gives the text of a dictionary file: the FoamFile header, then the
// entries of root in their order. Equal input gives equal bytes.
//
// Example: text, err := foamdict.Render("dictionary", "controlDict", root)
func Render(class, object string, root Dict) ([]byte, error) {
	header := Dict{}.
		With("version", Word("2.0")). // Scalar(2) would be written as 2
		With("format", Word("ascii")).
		With("class", Word(class)).
		With("object", Word(object))
	w := &emitter{}
	if err := w.entry(Entry{Key: headerKey, Value: header}); err != nil {
		return nil, fmt.Errorf("render header of %q: %w", object, err)
	}
	if err := w.entries(root, map[string]bool{headerKey: true}); err != nil {
		return nil, fmt.Errorf("render %q: %w", object, err)
	}
	return w.out.Bytes(), nil
}

// Comment gives lines for a person who reads the file. OpenFOAM ignores them, also
// before the text of Render.
//
// Example: note, err := foamdict.Comment("Reference pressure: 200000 Pa")
func Comment(lines ...string) ([]byte, error) {
	var out bytes.Buffer
	for _, line := range lines {
		if !utf8.ValidString(line) || !only(line, isTextRune) {
			return nil, fmt.Errorf(`comment %q: expected one line of printable UTF-8 with no ", $, #, or \`, line)
		}
		out.WriteString("// " + line + "\n")
	}
	return out.Bytes(), nil
}

func (w *emitter) write(parts ...string) {
	for _, part := range parts {
		w.out.WriteString(part)
	}
}

func (w *emitter) indent() { w.write(strings.Repeat(indentStep, w.depth)) }

// entries writes the entries of d. A key in seen is refused.
func (w *emitter) entries(d Dict, seen map[string]bool) error {
	for _, e := range d.Entries {
		if seen[e.Key] {
			return fmt.Errorf("duplicate key %q: expected each key one time in a dictionary", e.Key)
		}
		seen[e.Key] = true
		if err := w.entry(e); err != nil {
			return err
		}
	}
	return nil
}

func (w *emitter) entry(e Entry) error {
	if err := checkKey(e.Key); err != nil {
		return err
	}
	w.indent()
	w.write(e.Key)
	if err := w.entryValue(e.Value); err != nil {
		return fmt.Errorf("entry %q: %w", e.Key, err)
	}
	w.write("\n")
	return nil
}

func (w *emitter) entryValue(value Value) error {
	if block, ok := value.(Dict); ok {
		return w.block(block)
	}
	w.write(" ")
	if err := w.value(value); err != nil {
		return err
	}
	w.write(";")
	return nil
}

func (w *emitter) value(value Value) error {
	if value == nil {
		return errors.New("value <nil>: expected a foamdict value")
	}
	return value.emit(w)
}

// plain writes a value that must not be a dictionary, even inside a list.
func (w *emitter) plain(value Value) error {
	outer := w.listDepth
	w.listDepth = 0
	defer func() { w.listDepth = outer }()
	return w.value(value)
}

// spaced writes values on one line. A dictionary starts its own line.
func (w *emitter) spaced(values []Value) error {
	for i, value := range values {
		if _, isDict := value.(Dict); i > 0 && !isDict {
			w.write(" ")
		}
		if err := w.value(value); err != nil {
			return fmt.Errorf("item %d: %w", i, err)
		}
	}
	return nil
}

// block writes the braces of a dictionary below the current line.
func (w *emitter) block(d Dict) error {
	w.write("\n")
	w.indent()
	w.write("{\n")
	outer := w.listDepth
	w.depth, w.listDepth = w.depth+1, 0
	err := w.entries(d, map[string]bool{})
	w.depth, w.listDepth = w.depth-1, outer
	w.indent()
	w.write("}")
	return err
}

func (d Dict) emit(w *emitter) error {
	if w.listDepth == 0 {
		return fmt.Errorf("dictionary with %d entries: expected it as the value of an entry or in a list", len(d.Entries))
	}
	return w.block(d)
}
