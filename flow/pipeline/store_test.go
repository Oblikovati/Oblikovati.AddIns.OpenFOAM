// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
)

func testStore(t *testing.T) Store {
	t.Helper()
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestOpenStoreMakesTheRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "new", "cases")
	if _, err := OpenStore(root); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		t.Fatalf("got %v and the error %v, want a folder", info, err)
	}
}

func TestOpenStoreRefusesARootThatOpenFOAMCannotRead(t *testing.T) {
	for _, root := range []string{"", "cases", filepath.Join(t.TempDir(), "my cases")} {
		if _, err := OpenStore(root); err == nil {
			t.Errorf("got no error for the root %q", root)
		}
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(filepath.Join(file, "cases")); err == nil {
		t.Error("got no error for a root below a file")
	}
}

func TestStoreRefusesAStudyIDThatIsNoFolderName(t *testing.T) {
	store := testStore(t)
	for _, id := range []string{"", "..", "a/b", `a\b`, "a b", "é", "S1.lock"} {
		if folder, err := store.CaseFolder(id); err == nil {
			t.Errorf("got the folder %q for the study ID %q, want an error", folder, id)
		}
	}
	if folder, err := store.CaseFolder("S_1-a"); err != nil || filepath.Base(folder) != "S_1-a" {
		t.Errorf("got %q and the error %v, want a folder with the name S_1-a", folder, err)
	}
	if _, err := (Store{}).CaseFolder("S1"); err == nil {
		t.Error("got no error for a store that was not opened")
	}
}

func TestReplaceCaseKeepsNoFileOfTheOldCase(t *testing.T) {
	store := testStore(t)
	if _, err := store.replaceCase("S1", []casegen.File{{Path: "0/U", Content: []byte("old")}, {Path: "0/k", Content: nil}}); err != nil {
		t.Fatal(err)
	}
	// a generation that a crash stopped
	if err := os.Mkdir(filepath.Join(store.root, "S1.new-123"), 0o700); err != nil {
		t.Fatal(err)
	}
	folder, err := store.replaceCase("S1", []casegen.File{{Path: "0/U", Content: []byte("new")}})
	if err != nil {
		t.Fatal(err)
	}
	if text, err := os.ReadFile(filepath.Join(folder, "0", "U")); err != nil || string(text) != "new" {
		t.Fatalf("got %q and the error %v, want the new file", text, err)
	}
	if _, err := os.Stat(filepath.Join(folder, "0", "k")); err == nil {
		t.Fatal("the file 0/k of the old case is still there")
	}
	if entries, _ := os.ReadDir(store.root); len(entries) != 1 {
		t.Fatalf("the store has %v, want only the case", entries)
	}
}

func TestAGenerationThatFailsKeepsTheOldCase(t *testing.T) {
	store := testStore(t)
	folder, err := store.replaceCase("S1", []casegen.File{{Path: "0/U", Content: []byte("old")}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.replaceCase("S1", []casegen.File{{Path: "0/U"}, {Path: "../outside"}})
	if err == nil || !strings.Contains(err.Error(), "../outside") {
		t.Fatalf("got the error %v, want one that names ../outside", err)
	}
	if text, _ := os.ReadFile(filepath.Join(folder, "0", "U")); string(text) != "old" {
		t.Fatalf("got %q, want the old file", text)
	}
	if entries, _ := os.ReadDir(store.root); len(entries) != 1 {
		t.Fatalf("the store has %v, want only the old case", entries)
	}
}
