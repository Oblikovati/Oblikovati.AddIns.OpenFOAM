// SPDX-License-Identifier: GPL-3.0-or-later

package addin

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"oblikovati.org/flow/tools/build/platform"
)

// The files of the source that each bundle has. The host reads the manifest and the icon, and
// the GPL needs the license.
const (
	ManifestFile = "manifest.json"
	IconFile     = "icon.svg"
	LicenseFile  = "LICENSE"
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

// part is one file of a bundle.
type part struct {
	name    string
	content []byte
}

// Package builds a platform and writes its bundle, its library, and the manifest to a folder.
// The same source and the same tools give the same bytes.
//
//	err := b.Package(ctx, linux, "dist")
func (b Builder) Package(ctx context.Context, target platform.Platform, dist string) error {
	parts, err := b.sourceParts()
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
	if err := os.MkdirAll(dist, 0o755); err != nil {
		return err
	}
	return errors.Join(
		writeBundle(filepath.Join(dist, BundleFile(target)), append(parts, part{filepath.Base(path), library})),
		os.WriteFile(filepath.Join(dist, LibraryFile(target)), library, 0o644),
		os.WriteFile(filepath.Join(dist, ManifestFile), parts[0].content, 0o644))
}

// sourceParts reads the files that are not built, in the order of the bundle.
func (b Builder) sourceParts() ([]part, error) {
	var parts []part
	var faults []error
	for _, name := range []string{ManifestFile, IconFile, LicenseFile} {
		content, err := os.ReadFile(filepath.Join(b.Root, name))
		if err == nil && len(content) == 0 {
			err = fmt.Errorf("%s has 0 bytes, expected its text", name)
		}
		faults = append(faults, err)
		parts = append(parts, part{name, content})
	}
	return parts, errors.Join(faults...)
}

func writeBundle(path string, parts []part) error {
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

func addPart(bundle *zip.Writer, p part) error {
	header := &zip.FileHeader{Name: p.name, Method: zip.Deflate, Modified: bundleTime}
	header.SetMode(0o644)
	entry, err := bundle.CreateHeader(header)
	if err != nil {
		return err
	}
	_, err = entry.Write(p.content)
	return err
}

// ReadBundle gives the files of a bundle by their names. It refuses a bundle that has other
// files than Package writes for this platform.
//
//	files, err := addin.ReadBundle("dist/oblikovati-flow-linux-amd64.zip", linux)
func ReadBundle(path string, target platform.Platform) (map[string][]byte, error) {
	bundle, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("bundle %s: %w", path, err)
	}
	defer func() { _ = bundle.Close() }()
	var names []string
	files := map[string][]byte{}
	for _, entry := range bundle.File {
		names = append(names, entry.Name)
		if files[entry.Name], err = readPart(entry); err != nil {
			return nil, fmt.Errorf("bundle %s: %s: %w", path, entry.Name, err)
		}
	}
	if want := []string{ManifestFile, IconFile, LicenseFile, LibraryName + target.LibraryExtension()}; !slices.Equal(names, want) {
		return nil, fmt.Errorf("bundle %s has the files %q, expected %q", path, names, want)
	}
	return files, nil
}

func readPart(entry *zip.File) ([]byte, error) {
	source, err := entry.Open()
	if err != nil {
		return nil, err
	}
	content, err := io.ReadAll(source)
	return content, errors.Join(err, source.Close())
}
