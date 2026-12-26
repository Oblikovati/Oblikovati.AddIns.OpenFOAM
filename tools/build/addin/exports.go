// SPDX-License-Identifier: GPL-3.0-or-later

package addin

import (
	"bytes"
	"debug/elf"
	"debug/macho"
	"fmt"
	"os"
	"slices"
	"strings"
)

// abi has the functions that the host calls, in the order of export.go.
var abi = []string{"ObkAddInId", "ObkAddInManifest", "ObkAddInApiMajor", "ObkAddInApiMinor", "ObkAddInActivate",
	"ObkAddInDeactivate", "ObkAddInNotify", "ObkAddInAutomation", "ObkFree"}

// ABI gives the functions that each library exports.
//
//	for _, function := range addin.ABI() { fmt.Println(function) }
func ABI() []string { return slices.Clone(abi) }

// CheckExports fails when the library of a system (GOOS) does not export a function of the ABI.
// It reads the file itself, because macOS and Windows have no nm with the options of Linux. The
// browser module ("js") gives its functions while it runs, so only its kind is checked.
//
//	err := addin.CheckExports("build/oblikovati-flow.so", "linux")
func CheckExports(path, system string) error {
	if system == "js" {
		return checkWasm(path)
	}
	exported, err := exportsOf(path, system)
	if err != nil {
		return fmt.Errorf("library %s: expected a library for %s: %w", path, system, err)
	}
	missing := slices.DeleteFunc(ABI(), func(name string) bool { return slices.Contains(exported, name) })
	if len(missing) > 0 {
		return fmt.Errorf("library %s does not export %s: expected each function of the ABI", path, strings.Join(missing, ", "))
	}
	return nil
}

func exportsOf(path, system string) ([]string, error) {
	switch system {
	case "windows":
		return windowsExports(path)
	case "darwin":
		return macExports(path)
	}
	return linuxExports(path)
}

func linuxExports(path string) ([]string, error) {
	file, err := elf.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }() // read only
	symbols, err := file.DynamicSymbols()
	if err != nil {
		return nil, err
	}
	var names []string
	for _, s := range symbols {
		if s.Section != elf.SHN_UNDEF && elf.ST_TYPE(s.Info) == elf.STT_FUNC && elf.ST_BIND(s.Info) == elf.STB_GLOBAL {
			names = append(names, s.Name)
		}
	}
	return names, nil
}

// The kind of a symbol in a Mach-O file, from mach-o/nlist.h.
const (
	macExternal  = 0x01
	macKindMask  = 0x0e
	macInSection = 0x0e
)

func macExports(path string) ([]string, error) {
	file, err := macho.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }() // read only
	if file.Symtab == nil {
		return nil, fmt.Errorf("the file has 0 tables of symbols in %d load commands, expected 1", len(file.Loads))
	}
	var names []string
	for _, s := range file.Symtab.Syms {
		if s.Type&macExternal != 0 && s.Type&macKindMask == macInSection {
			names = append(names, strings.TrimPrefix(s.Name, "_")) // the C compiler puts it there
		}
	}
	return names, nil
}

func checkWasm(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if start := []byte("\x00asm\x01\x00\x00\x00"); !bytes.HasPrefix(raw, start) {
		return fmt.Errorf("module %s starts with %q: expected a WebAssembly module, which starts with %q", path, raw[:min(len(raw), len(start))], start)
	}
	return nil
}
