// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix

package casegen_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakePrograms puts a shell script in place of each program of a run. Each one
// adds its command line to the file "trace" and then runs body.
func fakePrograms(t *testing.T, body map[string]string) {
	t.Helper()
	bin := t.TempDir()
	for _, name := range []string{"blockMesh", "snappyHexMesh", "checkMesh", "decomposePar", "mpirun", "reconstructPar"} {
		script := "#!/bin/sh\necho \"" + name + " $*\" >> trace\necho 'Mesh OK.'\n" + body[name] + "\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// plant makes a folder with one file for each name.
func plant(t *testing.T, folder string, names []string) {
	t.Helper()
	for _, name := range names {
		if err := os.MkdirAll(filepath.Join(folder, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, name, "content"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// runAllrun starts the script from a different folder, as a person can.
func runAllrun(t *testing.T, folder string) (trace string, err error) {
	t.Helper()
	command := exec.Command("sh", filepath.Join(folder, "Allrun"))
	command.Dir = t.TempDir()
	output, err := command.CombinedOutput()
	t.Logf("%s", output)
	raw, readErr := os.ReadFile(filepath.Join(folder, "trace"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	return string(raw), err
}

func TestAllrunStartsAtTimeZero(t *testing.T) {
	folder, _ := exported(t, unchanged)
	results := []string{"1", "25", "110", "20000", "0.5", "12.25", "1e-05", "2.5e-05", "1e+06", "processor0", "processor13", "processors4", "postProcessing", "constant/polyMesh"}
	ofAPerson := []string{"0.orig", "2nd-try", "110.backup", "results 2024", "processorNotes", "processor2.bak", "postProcessingOld",
		"constant/polyMeshOld", "VTK", "0.0", "1.2.3", "0.5mm", "3e", "12.25.bak", "1e-05 old", "5\nnotes", "2026-12-25", "e5", ".5"}
	plant(t, folder, append(append([]string{}, results...), ofAPerson...))
	for _, name := range []string{"7", "0.75", "FLOW_STOP", "log.simpleFoam", "log.mine"} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fakePrograms(t, map[string]string{"blockMesh": "for old in 110 0.5 1e-05 processor0 postProcessing FLOW_STOP log.simpleFoam; do [ ! -e $old ] || exit 9; done"})
	if _, err := runAllrun(t, folder); err != nil {
		t.Fatal(err)
	}
	left := tree(t, folder)
	for _, name := range results {
		if _, found := left[name]; found {
			t.Errorf("%s of the earlier run stays", name)
		}
	}
	for _, name := range append(ofAPerson, "7", "0.75", "log.mine", "0", "0/U", "system/controlDict", "constant/triSurface/domain.stl") {
		if _, found := left[name]; !found {
			t.Errorf("%s is removed", name)
		}
	}
}

func TestAllrunStopsAtTheFirstFailure(t *testing.T) {
	cases := map[string]struct{ program, body, last string }{
		"a program that fails": {"snappyHexMesh", "exit 3", "snappyHexMesh -overwrite\n"},
		// The later line is the whole verdict: it replaces the good one in the log.
		"a bad mesh": {"checkMesh", "exec > log.checkMesh; echo 'Failed 1 mesh checks.'", "checkMesh -writeSets vtp\n"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			folder, _ := exported(t, unchanged)
			fakePrograms(t, map[string]string{c.program: c.body})
			trace, err := runAllrun(t, folder)
			if err == nil || !strings.HasSuffix(trace, c.last) {
				t.Fatalf("got %v and %q, want a stop after %q", err, trace, c.last)
			}
		})
	}
}
