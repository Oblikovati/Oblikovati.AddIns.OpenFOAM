// SPDX-License-Identifier: GPL-3.0-or-later

package casegen_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/flowtest"
)

// exported writes the usual pipe into a new folder.
func exported(t *testing.T, edit func(*casegen.Input)) (string, map[string]string) {
	t.Helper()
	in := flowtest.PipeInput()
	edit(&in)
	made, err := casegen.Generate(in)
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(t.TempDir(), "out")
	if err := casegen.WriteExport(folder, made, casegen.NotesOf(in, []int{2606, 2612})); err != nil {
		t.Fatal(err)
	}
	return folder, tree(t, folder)
}

// tree gives each entry below folder with its mode and content.
func tree(t *testing.T, folder string) map[string]string {
	t.Helper()
	found := map[string]string{}
	err := filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || path == folder {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		name, _ := filepath.Rel(folder, path)
		content := []byte{}
		if !entry.IsDir() {
			content, err = os.ReadFile(path)
		}
		found[filepath.ToSlash(name)] = info.Mode().String() + " " + string(content)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func unchanged(*casegen.Input) {}

func TestTwoExportsAreEqual(t *testing.T) {
	_, first := exported(t, unchanged)
	_, second := exported(t, unchanged)
	if len(first) < 15 || len(first) != len(second) {
		t.Fatalf("got %d and %d entries", len(first), len(second))
	}
	for name, content := range first {
		if second[name] != content {
			t.Errorf("%s differs between two exports", name)
		}
	}
}

func TestExportHasAllrunForTheRanks(t *testing.T) {
	folder, files := exported(t, unchanged)
	script := files["Allrun"]
	want := "-rwx"
	if runtime.GOOS == "windows" { // it has no mark for a program
		want = "-rw-"
	}
	if !strings.HasPrefix(script, want) {
		t.Fatalf("got the mode %.10s, want %s", script, want)
	}
	expectPrograms(t, script)
	for _, part := range []string{"#!/bin/sh\n", `cd "$(dirname -- "$0")"`, "\nset -e\n", `^Mesh OK`} {
		if !strings.Contains(script, part) {
			t.Errorf("Allrun has no %q", part)
		}
	}
	if strings.Contains(script, "Pipe") || strings.Contains(script, folder) {
		t.Errorf("Allrun has text of the study or a path: %s", script)
	}
}

func expectPrograms(t *testing.T, script string) {
	t.Helper()
	var programs []string
	for _, line := range strings.Split(script, "\n") {
		if command, _, found := strings.Cut(line, " > log."); found {
			programs = append(programs, command)
		}
	}
	want := []string{"blockMesh", "snappyHexMesh -overwrite", "checkMesh -writeSets vtp", "decomposePar -force",
		"mpirun -np 4 simpleFoam -parallel", "reconstructPar -latestTime"}
	if !slices.Equal(programs, want) {
		t.Fatalf("got %q, want %q", programs, want)
	}
}

func TestWriteExportRefusesRanksBelowOne(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "new")
	err := casegen.WriteExport(folder, casegen.Case{}, casegen.ExportNotes{})
	if err == nil || !strings.Contains(err.Error(), "0 ranks") {
		t.Fatalf("got %v, want a refusal that names the ranks", err)
	}
	if _, err := os.Stat(folder); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v, want no folder", err)
	}
}

func TestWriteExportRefusesAParentThatIsNotThere(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{filepath.Join(file+"-absent", "case"), filepath.Join(file, "case"), ""} {
		err := casegen.WriteExport(folder, casegen.Case{Ranks: 1}, casegen.ExportNotes{})
		if !errors.Is(err, casegen.ErrExportFolder) {
			t.Errorf("%q: got %v, want ErrExportFolder", folder, err)
		}
	}
}

func TestExportOfOneRankNeedsNoMPI(t *testing.T) {
	_, files := exported(t, func(in *casegen.Input) { in.Ranks = 1 })
	script := files["Allrun"]
	if strings.Contains(script, "mpirun") || strings.Contains(script, "Par ") || !strings.Contains(script, "\nsimpleFoam > log.simpleFoam") {
		t.Fatalf("got %s", script)
	}
}

func TestExportNotes(t *testing.T) {
	folder, files := exported(t, func(in *casegen.Input) {
		in.Study.Name = "Cool\x1b[31m\nant\u202e loop"
		in.Study.Conditions[1].Value.Value = 250
	})
	readme := files["README.txt"]
	for _, part := range []string{"Cool[31mant loop", "SI units", "v2606, v2612", "kinematic pressure", "250 Pa", "250 + 998.2 * p",
		"time folders other than\n0 (for example 110, 0.5, or 1e-05)"} {
		if !strings.Contains(readme, part) {
			t.Errorf("README.txt has no %q: %s", part, readme)
		}
	}
	if strings.Contains(readme, folder) || strings.ContainsAny(readme, "\x1b\u202e") {
		t.Errorf("README.txt has a path or a control character: %q", readme)
	}
	patches := files["patches.txt"]
	for _, part := range []string{"F0001\t", "\t\"bore\"\n", "L0001\t", "\t\"end-0\"\n", "L0002\t"} {
		if !strings.Contains(patches, part) {
			t.Errorf("patches.txt has no %q: %s", part, patches)
		}
	}
}

func TestWriteExportRefusesAFolderWithFiles(t *testing.T) {
	folder := t.TempDir()
	file := filepath.Join(folder, "mine.txt")
	if err := os.WriteFile(file, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := tree(t, folder)
	for _, target := range []string{folder, file} {
		err := casegen.WriteExport(target, casegen.Case{Ranks: 1}, casegen.ExportNotes{})
		if !errors.Is(err, casegen.ErrExportFolder) || !strings.Contains(err.Error(), strconv.Quote(target)) {
			t.Fatalf("got %v, want a refusal that names %s", err, target)
		}
	}
	if after := tree(t, folder); len(after) != 1 || after["mine.txt"] != before["mine.txt"] {
		t.Fatalf("got %v, want the folder unchanged", after)
	}
}

// A file below a file cannot be written, so the export fails in the middle.
func TestFailedExportLeavesNothing(t *testing.T) {
	broken := casegen.Case{Ranks: 1, Files: []casegen.File{{Path: "system/a"}, {Path: "system/a/b"}}}
	empty, absent := t.TempDir(), filepath.Join(t.TempDir(), "new")
	for _, folder := range []string{empty, absent} {
		if err := casegen.WriteExport(folder, broken, casegen.ExportNotes{}); err == nil {
			t.Fatalf("got no error for %s", folder)
		}
	}
	if got := tree(t, empty); len(got) != 0 {
		t.Fatalf("got %v in the folder that was empty", got)
	}
	if _, err := os.Stat(absent); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v, want no folder", err)
	}
}

func TestExportRefusesAPathOutsideTheFolder(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "new")
	broken := casegen.Case{Ranks: 1, Files: []casegen.File{{Path: "../escape"}}}
	err := casegen.WriteExport(folder, broken, casegen.ExportNotes{})
	if err == nil || !strings.Contains(err.Error(), "../escape") {
		t.Fatalf("got %v", err)
	}
}
