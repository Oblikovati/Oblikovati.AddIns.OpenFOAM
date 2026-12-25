// SPDX-License-Identifier: GPL-3.0-or-later

package librarytest_test

import (
	"bytes"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"testing"

	"oblikovati.org/flow/tools/build/librarytest"
)

// The readers of the standard library must accept the small files, else a test of the build
// could pass because of a broken file.
func TestTheLibrariesAreValid(t *testing.T) {
	if file, err := elf.NewFile(bytes.NewReader(librarytest.Of("linux", "One"))); err != nil {
		t.Error(err)
	} else if symbols, err := file.DynamicSymbols(); err != nil || len(symbols) != 2 || symbols[1].Name != "One" {
		t.Errorf("linux: got the symbols %+v, %v, want the imported one and One", symbols, err)
	}
	if file, err := macho.NewFile(bytes.NewReader(librarytest.Of("darwin", "One"))); err != nil || len(file.Symtab.Syms) != 2 || file.Symtab.Syms[1].Name != "_One" {
		t.Errorf("darwin: got %+v, %v, want the imported one and _One", file, err)
	}
	if file, err := pe.NewFile(bytes.NewReader(librarytest.Of("windows", "One"))); err != nil || len(file.Sections) != 1 {
		t.Errorf("windows: got %+v, %v, want one section", file, err)
	}
	if module := librarytest.Of("js"); len(module) != 8 {
		t.Errorf("js: got %q, want the start of a module", module)
	}
}
