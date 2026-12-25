// SPDX-License-Identifier: GPL-3.0-or-later

package addin_test

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"oblikovati.org/flow/tools/build/addin"
)

func packaged(t *testing.T, w *workshop, name string) (dist string) {
	t.Helper()
	for _, file := range []string{"manifest.json", "icon.svg", "LICENSE"} {
		writeFile(t, filepath.Join(w.builder.Root, file), "the text of "+file)
	}
	dist = filepath.Join(t.TempDir(), "dist")
	if err := w.builder.Package(context.Background(), mustPlatform(t, name), dist); err != nil {
		t.Fatal(err)
	}
	return dist
}

func filesOf(t *testing.T, folder string) (names []string) {
	t.Helper()
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestPackageHasTheBundleAndTheLibrary(t *testing.T) {
	w := newWorkshop(t, "windows")
	dist := packaged(t, w, "windows-amd64")
	if got, want := filesOf(t, dist), []string{"manifest.json", "oblikovati-flow-windows-amd64.dll", "oblikovati-flow-windows-amd64.zip"}; !slices.Equal(got, want) {
		t.Fatalf("got the files %q, want %q", got, want)
	}
	bundle, err := zip.OpenReader(filepath.Join(dist, "oblikovati-flow-windows-amd64.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = bundle.Close() }()
	var names []string
	for _, entry := range bundle.File {
		names = append(names, entry.Name)
		source, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(source)
		if strings.HasSuffix(entry.Name, ".dll") && (err != nil || !bytes.Equal(content, w.library)) {
			t.Errorf("got a library of %d bytes, %v, want the built one", len(content), err)
		}
		if year := entry.Modified.Year(); year != 1980 {
			t.Errorf("%s has the year %d, want a fixed time", entry.Name, year)
		}
	}
	if want := []string{"manifest.json", "icon.svg", "LICENSE", "oblikovati-flow.dll"}; !slices.Equal(names, want) {
		t.Errorf("got the bundle %q, want %q", names, want)
	}
}

func TestTwoPackagesAreEqual(t *testing.T) {
	w := newWorkshop(t, "js")
	name := "oblikovati-flow-js-wasm.zip"
	first, err := os.ReadFile(filepath.Join(packaged(t, w, "js-wasm"), name))
	if err != nil {
		t.Fatal(err)
	}
	later := filepath.Join(w.builder.Root, "manifest.json")
	if err := os.Chtimes(later, time.Unix(1e9, 0), time.Unix(1e9, 0)); err != nil {
		t.Fatal(err)
	}
	dist := filepath.Join(t.TempDir(), "dist")
	if err := w.builder.Package(context.Background(), mustPlatform(t, "js-wasm"), dist); err != nil {
		t.Fatal(err)
	}
	if second, err := os.ReadFile(filepath.Join(dist, name)); err != nil || !bytes.Equal(first, second) {
		t.Errorf("two packages of the same source differ (%v)", err)
	}
}

func TestPackageNeedsEachFile(t *testing.T) {
	w := newWorkshop(t, "linux")
	writeFile(t, filepath.Join(w.builder.Root, "manifest.json"), "{}")
	writeFile(t, filepath.Join(w.builder.Root, "icon.svg"), "")
	err := w.builder.Package(context.Background(), mustPlatform(t, "linux-amd64"), t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "icon.svg") || !strings.Contains(err.Error(), "LICENSE") {
		t.Errorf("got the error %v, want one with the empty and the absent file", err)
	}
	if len(w.fake.Lines("go build")) > 0 {
		t.Error("the build started without all files")
	}
}

func TestReadBundleRefusesWhatIsNotComplete(t *testing.T) {
	w := newWorkshop(t, "linux")
	dist := packaged(t, w, "linux-amd64")
	target := mustPlatform(t, "linux-amd64")
	if content, err := addin.ReadBundle(filepath.Join(dist, addin.BundleFile(target)), target); err != nil || string(content["LICENSE"]) != "the text of LICENSE" {
		t.Errorf("got %q, %v", content["LICENSE"], err)
	}
	if _, err := addin.ReadBundle(filepath.Join(dist, addin.BundleFile(target)), mustPlatform(t, "windows-amd64")); err == nil || !strings.Contains(err.Error(), "oblikovati-flow.dll") {
		t.Errorf("got the error %v, want one with the expected library", err)
	}
	if _, err := addin.ReadBundle(filepath.Join(dist, "manifest.json"), target); err == nil {
		t.Error("got no error for a file that is no zip")
	}
}
