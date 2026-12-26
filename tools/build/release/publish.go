// SPDX-License-Identifier: GPL-3.0-or-later

package release

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"oblikovati.org/flow/tools/build/addin"
	"oblikovati.org/flow/tools/build/platform"
)

const sumsFile = "SHA256SUMS"

// Publish makes the release on exactly this commit, with the packages of all platforms. It
// refuses a release that exists.
//
//	address, err := p.Publish(ctx, revision, "dist")
func (p Pipeline) Publish(ctx context.Context, revision, dist string) (string, error) {
	source, err := p.Preflight(ctx, Check{Revision: revision})
	if err != nil {
		return "", err
	}
	if err := p.checkPackages(ctx, dist, platform.All()); err != nil {
		return "", err
	}
	if _, err := writeSums(dist, platform.All()); err != nil {
		return "", err
	}
	address, err := p.create(ctx, source, dist)
	if err != nil {
		return "", err
	}
	return address, p.checkTag(ctx, source)
}

func (p Pipeline) create(ctx context.Context, source Source, dist string) (string, error) {
	dist, err := filepath.Abs(dist) // gh starts in the source folder
	if err != nil {
		return "", err
	}
	argv := []string{"gh", "release", "create", source.API.Tag()}
	for _, name := range append(releaseFiles(platform.All()), sumsFile) {
		argv = append(argv, filepath.Join(dist, name))
	}
	return p.output(ctx, append(argv, "--repo", source.Repository, "--target", source.Revision, "--title", source.title(), "--notes", source.notes())...)
}

// checkTag reads the result, because gh does not tell on which commit it made the tag.
func (p Pipeline) checkTag(ctx context.Context, source Source) error {
	tag := source.API.Tag()
	commit, err := p.commitOf(ctx, source.Repository, "tags/"+tag)
	if err == nil && commit != source.Revision {
		err = fmt.Errorf("the new tag %s is at the commit %q, expected %s: delete the release and the tag", tag, commit, source.Revision)
	}
	return err
}

func (s Source) title() string { return "Oblikovati Flow for the API " + s.API.String() }

func (s Source) notes() string {
	return fmt.Sprintf(`Oblikovati Flow for the Oblikovati desktop with the API %s or a later one.

- Source: https://github.com/%s/tree/%s
- Version of Flow: %s
- License: %s. Each bundle has its text, and the texts of the API module and of Go.
- The zip file of a platform has all files of the add-in. %s has the checksums.
- The library for macOS has no signature of a known developer.
- Flow starts an installation of OpenFOAM. The files here do not have it.

OPENFOAM® is a registered trademark of OpenCFD Limited, producer and distributor of the OpenFOAM software via www.openfoam.com. This offering is not approved or endorsed by OpenCFD Limited.
`, s.API, s.Repository, s.Revision, s.manifest.Version, s.manifest.License, sumsFile)
}

// releaseFiles are the files of the platforms and the manifest, in the order of their names.
func releaseFiles(platforms []platform.Platform) []string {
	names := []string{addin.ManifestFile}
	for _, target := range platforms {
		names = append(names, addin.BundleFile(target), addin.LibraryFile(target))
	}
	slices.Sort(names)
	return names
}

// checkPackages refuses a folder with a missing or an additional file, or with a bundle that
// does not agree with the source.
func (p Pipeline) checkPackages(ctx context.Context, dist string, platforms []platform.Platform) error {
	entries, err := os.ReadDir(dist)
	if err != nil {
		return err
	}
	var found []string
	for _, entry := range entries {
		found = append(found, entry.Name())
	}
	want := releaseFiles(platforms)
	missing := without(want, found)
	additional := without(found, append(want, sumsFile))
	if len(missing)+len(additional) > 0 {
		return fmt.Errorf("%s: missing files %q, additional files %q, expected exactly %q", dist, missing, additional, want)
	}
	return p.checkContents(ctx, dist, platforms)
}

func without(names, others []string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool { return slices.Contains(others, name) })
}

// checkContents compares each bundle with this source and with the library beside it. The
// packages come from other computers.
func (p Pipeline) checkContents(ctx context.Context, dist string, platforms []platform.Platform) error {
	parts, err := p.builder().Parts(ctx)
	if err != nil {
		return err
	}
	manifest, err := os.ReadFile(filepath.Join(dist, addin.ManifestFile))
	if err == nil && !bytes.Equal(manifest, parts[0].Content) {
		err = fmt.Errorf("%s in %s has %d bytes that differ from the source, expected the same content", addin.ManifestFile, dist, len(manifest))
	}
	for _, target := range platforms {
		library, readErr := os.ReadFile(filepath.Join(dist, addin.LibraryFile(target)))
		want := append(slices.Clone(parts), addin.Part{Name: addin.LibraryName + target.LibraryExtension(), Content: library})
		err = errors.Join(err, readErr, addin.CheckBundle(filepath.Join(dist, addin.BundleFile(target)), want))
	}
	return err
}

func (p Pipeline) builder() addin.Builder { return addin.Builder{Root: p.Root, Runner: p.Runner} }

// writeSums writes the file that "sha256sum --check" reads.
func writeSums(dist string, platforms []platform.Platform) (string, error) {
	var text strings.Builder
	for _, name := range releaseFiles(platforms) {
		content, err := os.ReadFile(filepath.Join(dist, name))
		if err != nil {
			return "", err
		}
		_, _ = fmt.Fprintf(&text, "%x  %s\n", sha256.Sum256(content), name)
	}
	return text.String(), os.WriteFile(filepath.Join(dist, sumsFile), []byte(text.String()), 0o644)
}
