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

func TestCaseSize(t *testing.T) {
	store := testStore(t)
	if size, found, err := CaseSize(filepath.Join(store.root, "gone"), "S1"); err != nil || found || size != 0 {
		t.Errorf("got %d bytes, found: %v, and the error %v without a store, want nothing", size, found, err)
	}
	smallCase(t, store, "S1")
	if size, found, err := CaseSize(store.root, "S1"); err != nil || !found || size != 8 {
		t.Errorf("got %d bytes, found: %v, and the error %v, want 8 bytes", size, found, err)
	}
	if _, _, err := CaseSize(store.root, "a/b"); err == nil {
		t.Error("got no error for an ID that is no folder name")
	}
}

// smallCase has two files with 8 bytes.
func smallCase(t *testing.T, store Store, id string) {
	t.Helper()
	if _, err := store.replaceCase(id, []casegen.File{{Path: "system/controlDict", Content: []byte("12345")}, {Path: "log", Content: []byte("123")}}); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveCaseKeepsTheOtherStudies(t *testing.T) {
	store := testStore(t)
	smallCase(t, store, "S1")
	smallCase(t, store, "S10")
	if err := os.Mkdir(filepath.Join(store.root, "S1"+newCaseMark+"7"), 0o700); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second time there is nothing to remove
		if err := store.RemoveCase("S1"); err != nil {
			t.Fatal(err)
		}
	}
	left, err := filepath.Glob(filepath.Join(store.root, "*"))
	if err != nil || len(left) != 1 || filepath.Base(left[0]) != "S10" {
		t.Errorf("got the files %q and the error %v, want only the case of the other study", left, err)
	}
	if store.RemoveCase("a/b") == nil {
		t.Error("got no error for an ID that is no folder name")
	}
}
