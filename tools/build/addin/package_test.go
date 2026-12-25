// SPDX-License-Identifier: GPL-3.0-or-later

package addin_test

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"io/fs"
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
	if want := []string{"manifest.json", "icon.svg", "LICENSE", "LICENSE-oblikovati-api.txt", "LICENSE-go.txt", "oblikovati-flow.dll"}; !slices.Equal(names, want) {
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

// The library has code of the API module and of Go in it, and both licenses ask for their text.
func TestEachBundleHasTheTextsOfTheOtherLicenses(t *testing.T) {
	for _, name := range []string{"linux-amd64", "js-wasm"} {
		w := newWorkshop(t, strings.Split(name, "-")[0])
		writeFile(t, filepath.Join(w.api, "NOTICE"), "Notice")
		files := contentOf(t, filepath.Join(packaged(t, w, name), "oblikovati-flow-"+name+".zip"))
		// The same line ends on each system give the same bytes.
		for file, want := range map[string]string{"LICENSE-oblikovati-api.txt": "Apache\nLicense", "NOTICE-oblikovati-api.txt": "Notice", "LICENSE-go.txt": "BSD"} {
			if files[file] != want {
				t.Errorf("%s: got the text %q of %s, want %q", name, files[file], file, want)
			}
		}
	}
}

func contentOf(t *testing.T, path string) map[string]string {
	t.Helper()
	bundle, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = bundle.Close() }()
	files := map[string]string{}
	for _, entry := range bundle.File {
		content, err := fs.ReadFile(bundle, entry.Name)
		if err != nil {
			t.Fatal(err)
		}
		files[entry.Name] = string(content)
	}
	return files
}

func TestAMissingLicenseTextStopsThePackage(t *testing.T) {
	for _, owner := range []string{"module", "Go"} {
		w := newWorkshop(t, "linux")
		folder := map[string]string{"module": w.api, "Go": w.goRoot}[owner]
		if err := os.Remove(filepath.Join(folder, "LICENSE")); err != nil {
			t.Fatal(err)
		}
		_, err := w.builder.Parts(context.Background())
		if err == nil || !strings.Contains(err.Error(), folder) {
			t.Errorf("%s: got the error %v, want one that names the file", owner, err)
		}
	}
	w := newWorkshop(t, "linux")
	writeFile(t, filepath.Join(w.goRoot, "LICENSE"), "")
	if _, err := w.builder.Parts(context.Background()); err == nil || !strings.Contains(err.Error(), "LICENSE-go.txt has 0 bytes") {
		t.Errorf("got the error %v, want one with the empty text", err)
	}
}

func TestCheckBundleFindsEachDifference(t *testing.T) {
	w := newWorkshop(t, "linux")
	path := filepath.Join(packaged(t, w, "linux-amd64"), addin.BundleFile(mustPlatform(t, "linux-amd64")))
	parts, err := w.builder.Parts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	complete := append(slices.Clone(parts), addin.Part{Name: "oblikovati-flow.so", Content: w.library})
	if err := addin.CheckBundle(path, complete); err != nil {
		t.Errorf("got the error %v for the correct bundle", err)
	}
	if err := addin.CheckBundle(path, parts); err == nil || !strings.Contains(err.Error(), "oblikovati-flow.so") {
		t.Errorf("got the error %v, want one with the additional file", err)
	}
	complete[2].Content = []byte("a different text")
	if err := addin.CheckBundle(path, complete); err == nil || !strings.Contains(err.Error(), "LICENSE") {
		t.Errorf("got the error %v, want one with the different text", err)
	}
	if err := addin.CheckBundle(filepath.Join(filepath.Dir(path), "manifest.json"), complete); err == nil {
		t.Error("got no error for a file that is no zip")
	}
}
