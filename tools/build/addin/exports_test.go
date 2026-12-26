// SPDX-License-Identifier: GPL-3.0-or-later

package addin_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/tools/build/addin"
	"oblikovati.org/flow/tools/build/librarytest"
)

func libraryFile(t *testing.T, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "library")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestALibraryWithTheABIIsAccepted(t *testing.T) {
	for _, system := range []string{"linux", "darwin", "windows", "js"} {
		path := libraryFile(t, librarytest.Of(system, append([]string{"another"}, addin.ABI()...)...))
		if err := addin.CheckExports(path, system); err != nil {
			t.Errorf("%s: %v", system, err)
		}
	}
}

// "imported" is in the libraries of Linux and macOS, but it is not defined there.
func TestEachMissingFunctionIsNamed(t *testing.T) {
	for _, system := range []string{"linux", "darwin", "windows"} {
		path := libraryFile(t, librarytest.Of(system, addin.ABI()[2:]...))
		err := addin.CheckExports(path, system)
		if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), strings.Join(addin.ABI()[:2], ", ")) {
			t.Errorf("%s: got the error %v, want one with the library and the functions %q", system, err, addin.ABI()[:2])
		}
	}
}

func TestAFileOfADifferentKindIsRefused(t *testing.T) {
	for _, system := range []string{"linux", "darwin", "windows", "js"} {
		for name, content := range map[string]string{"text": "no library at all, but a long text of some bytes", "empty": "", "cut": string(librarytest.Of(system, "ObkFree"))[:7]} {
			if err := addin.CheckExports(libraryFile(t, []byte(content)), system); err == nil {
				t.Errorf("%s: %s: got no error", system, name)
			}
		}
		if err := addin.CheckExports(filepath.Join(t.TempDir(), "absent"), system); err == nil {
			t.Errorf("%s: got no error for an absent file", system)
		}
	}
}

// A Windows library whose table points out of the file must give an error and no panic.
func TestABrokenExportTableIsRefused(t *testing.T) {
	whole := librarytest.Of("windows", addin.ABI()...)
	for _, size := range []int{0x400, 0x410, 0x430, len(whole) - 60} {
		if err := addin.CheckExports(libraryFile(t, whole[:size]), "windows"); err == nil {
			t.Errorf("got no error for a file that is cut after %d bytes", size)
		}
	}
	huge := slices.Clone(whole)
	copy(huge[0x400+24:], []byte{0xff, 0xff, 0xff, 0xff}) // the number of names
	if err := addin.CheckExports(libraryFile(t, huge), "windows"); err == nil {
		t.Error("got no error for a table of 4 billion names")
	}
}

// The text of an error must tell which value is wrong, and what the build expects.
func TestAFaultOfALibraryNamesItsValue(t *testing.T) {
	mac, windows := librarytest.Of("darwin", "ObkFree"), librarytest.Of("windows", "ObkFree")
	noSymbols, small, lost := slices.Clone(mac), slices.Clone(windows), slices.Clone(windows)
	noSymbols[32] = 0x1b // the kind of the only load command: an ID and no table of symbols
	copy(small[0x44+16:], []byte{0xe0, 0})
	header := make([]byte, 0xe0) // the header of 32 bits, with its kind and the number of its directories
	header[0], header[1], header[92] = 0x0b, 0x01, 16
	small = slices.Concat(small[:0x58], header, windows[0x148:])
	copy(lost[0x58+112:], []byte{0, 0, 0, 0x70}) // the address of the export directory
	for name, c := range map[string]struct {
		system  string
		content []byte
		want    []string
	}{
		"no symbols":            {"darwin", noSymbols, []string{"0 tables of symbols", "1 load command", "expected 1"}},
		"32-bit":                {"windows", small, []string{"OptionalHeader32", "expected a 64-bit library"}},
		"address in no section": {"windows", lost, []string{"0x70000000", "expected an address in one of the 1 sections"}},
	} {
		err := addin.CheckExports(libraryFile(t, c.content), c.system)
		for _, part := range c.want {
			if err == nil || !strings.Contains(err.Error(), part) {
				t.Errorf("%s: got the error %v, want %q in it", name, err, part)
			}
		}
	}
}

// The list of the build must be the list of the source: export.go marks each function.
func TestTheABIIsWhatTheSourceExports(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "..", "export.go"))
	if err != nil {
		t.Fatal(err)
	}
	var marked []string
	for line := range strings.Lines(string(source)) {
		if name, found := strings.CutPrefix(line, "//export "); found {
			marked = append(marked, strings.TrimSpace(name))
		}
	}
	if !slices.Equal(marked, addin.ABI()) {
		t.Errorf("export.go exports %q, want %q", marked, addin.ABI())
	}
}
