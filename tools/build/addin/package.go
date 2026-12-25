// SPDX-License-Identifier: GPL-3.0-or-later

package addin

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"oblikovati.org/flow/tools/build/platform"
)

// The files that each bundle has beside its library. The host reads the manifest and the icon.
// The library has code of Flow, of the API module, and of Go in it, and each of the three
// licenses asks for its text.
const (
	ManifestFile   = "manifest.json"
	IconFile       = "icon.svg"
	LicenseFile    = "LICENSE"
	apiLicenseFile = "LICENSE-oblikovati-api.txt"
	apiNoticeFile  = "NOTICE-oblikovati-api.txt" // only when the module has such a file
	goLicenseFile  = "LICENSE-go.txt"
)

// bundleTime replaces the times of the files, else each build gives a different bundle. It is
// the first day that a zip file can have.
var bundleTime = time.Date(1980, time.January, 1, 0, 0, 0, 0, time.UTC)

// BundleFile is the name of the zip file of a platform.
//
//	name := addin.BundleFile(linux) // oblikovati-flow-linux-amd64.zip
func BundleFile(target platform.Platform) string { return LibraryName + "-" + target.Name + ".zip" }

// LibraryFile is the name of the library of a platform beside the bundles.
//
//	name := addin.LibraryFile(linux) // oblikovati-flow-linux-amd64.so
func LibraryFile(target platform.Platform) string {
	return LibraryName + "-" + target.Name + target.LibraryExtension()
}

// Part is one file of a bundle.
type Part struct {
	Name    string
	Content []byte
}

// Package builds a platform and writes its bundle, its library, and the manifest to a folder.
// The same source and the same tools give the same bytes.
//
//	err := b.Package(ctx, linux, "dist")
func (b Builder) Package(ctx context.Context, target platform.Platform, dist string) error {
	parts, err := b.Parts(ctx)
	if err != nil {
		return err
	}
	path, err := b.Library(ctx, target, filepath.Join("build", "package", target.Name))
	if err != nil {
		return err
	}
	library, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return errors.Join(os.MkdirAll(dist, 0o755),
		writeBundle(filepath.Join(dist, BundleFile(target)), append(parts, Part{filepath.Base(path), library})),
		os.WriteFile(filepath.Join(dist, LibraryFile(target)), library, 0o644),
		os.WriteFile(filepath.Join(dist, ManifestFile), parts[0].Content, 0o644))
}

// Parts reads the files that are not built, in the order of the bundle: the manifest is the
// first one. An absent or an empty file is an error.
//
//	parts, err := b.Parts(ctx)
func (b Builder) Parts(ctx context.Context) ([]Part, error) {
	sources, err := b.licenseSources(ctx)
	if err != nil {
		return nil, err
	}
	own := [][2]string{{ManifestFile, filepath.Join(b.Root, ManifestFile)}, {IconFile, filepath.Join(b.Root, IconFile)}, {LicenseFile, filepath.Join(b.Root, LicenseFile)}}
	var parts []Part
	var faults []error
	for _, source := range append(own, sources...) {
		content, err := textOf(source[0], source[1])
		faults = append(faults, err)
		parts = append(parts, Part{source[0], content})
	}
	return parts, errors.Join(faults...)
}

// licenseSources gives the name in the bundle and the path of each text from outside.
func (b Builder) licenseSources(ctx context.Context) ([][2]string, error) {
	module, err := b.moduleFolder(ctx)
	if err != nil {
		return nil, err
	}
	goRoot, err := b.goAnswer(ctx, "env", "GOROOT")
	if err != nil {
		return nil, err
	}
	sources := [][2]string{{apiLicenseFile, filepath.Join(module, LicenseFile)}}
	entries, err := os.ReadDir(module)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "NOTICE") {
			sources = append(sources, [2]string{apiNoticeFile, filepath.Join(module, entry.Name())})
		}
	}
	return append(sources, [2]string{goLicenseFile, filepath.Join(goRoot, LicenseFile)}), err
}

// textOf gives a text the same line ends on each system, else the bundles would differ.
func textOf(name, path string) ([]byte, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s for the bundle: %w", name, err)
	}
	if len(content) == 0 {
		return nil, fmt.Errorf("%s has 0 bytes, expected the text of %s", name, path)
	}
	return bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n")), nil
}

func writeBundle(path string, parts []Part) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	bundle := zip.NewWriter(file)
	for _, p := range parts {
		err = errors.Join(err, addPart(bundle, p))
	}
	return errors.Join(err, bundle.Close(), file.Close())
}

func addPart(bundle *zip.Writer, p Part) error {
	header := &zip.FileHeader{Name: p.Name, Method: zip.Deflate, Modified: bundleTime}
	header.SetMode(0o644)
	entry, err := bundle.CreateHeader(header)
	if err != nil {
		return err
	}
	_, err = entry.Write(p.Content)
	return err
}

// CheckBundle refuses a bundle that does not have exactly these files with this content.
//
//	err := addin.CheckBundle("dist/oblikovati-flow-linux-amd64.zip", append(parts, library))
func CheckBundle(path string, want []Part) error {
	got, err := readBundle(path)
	if err != nil {
		return fmt.Errorf("bundle %s: %w", path, err)
	}
	if !slices.EqualFunc(got, want, func(a, b Part) bool { return a.Name == b.Name }) {
		return fmt.Errorf("bundle %s has the files %q, expected %q", path, namesOf(got), namesOf(want))
	}
	for i, part := range got {
		if !bytes.Equal(part.Content, want[i].Content) {
			err = errors.Join(err, fmt.Errorf("bundle %s: %s has %d bytes that differ from the %d bytes of the source, expected the same content",
				path, part.Name, len(part.Content), len(want[i].Content)))
		}
	}
	return err
}

func namesOf(parts []Part) []string {
	var names []string
	for _, part := range parts {
		names = append(names, part.Name)
	}
	return names
}

func readBundle(path string) ([]Part, error) {
	bundle, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = bundle.Close() }()
	var parts []Part
	for _, entry := range bundle.File {
		content, err := readPart(entry)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", entry.Name, err)
		}
		parts = append(parts, Part{entry.Name, content})
	}
	return parts, nil
}

func readPart(entry *zip.File) ([]byte, error) {
	source, err := entry.Open()
	if err != nil {
		return nil, err
	}
	content, err := io.ReadAll(source)
	return content, errors.Join(err, source.Close())
}
