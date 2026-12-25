// SPDX-License-Identifier: GPL-3.0-or-later

package release

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"oblikovati.org/flow/tools/build/addin"
	"oblikovati.org/flow/tools/build/platform"
)

// RehearsalOptions are the platforms that this computer can build. AllowDirty permits files
// that are not in the commit.
type RehearsalOptions struct {
	Platforms  []platform.Platform
	AllowDirty bool
}

// Rehearse does the steps of a release on this computer. It reads from GitHub, writes only
// below build/rehearsal, and gives a text with all that a release would send.
//
//	text, err := p.Rehearse(ctx, release.RehearsalOptions{Platforms: platform.BuiltOn(runtime.GOOS, runtime.GOARCH)})
func (p Pipeline) Rehearse(ctx context.Context, options RehearsalOptions) (string, error) {
	revision, err := p.head(ctx)
	if err != nil {
		return "", err
	}
	source, err := p.Preflight(ctx, revision, options.AllowDirty)
	if err != nil {
		return "", err
	}
	changed, err := p.changedFiles(ctx)
	if err != nil {
		return "", err
	}
	dist := p.path(filepath.Join("build", "rehearsal"))
	if err := p.rehearsePackages(ctx, options.Platforms, dist); err != nil {
		return "", err
	}
	sums, err := writeSums(dist, options.Platforms)
	if err != nil {
		return "", err
	}
	return source.rehearsal(options.Platforms, changed, sums), nil
}

func (p Pipeline) rehearsePackages(ctx context.Context, platforms []platform.Platform, dist string) error {
	if err := os.RemoveAll(dist); err != nil {
		return err
	}
	builder := addin.Builder{Root: p.Root, Runner: p.Runner}
	for _, target := range platforms {
		if err := builder.Package(ctx, target, dist); err != nil {
			return fmt.Errorf("package of %s: %w", target.Name, err)
		}
	}
	return p.checkPackages(dist, platforms)
}

func (s Source) rehearsal(built []platform.Platform, changed []string, sums string) string {
	var absent []string
	var text strings.Builder
	for _, target := range platform.All() {
		if !slices.Contains(built, target) {
			absent = append(absent, target.Name)
		}
	}
	_, _ = fmt.Fprintf(&text, "Nothing was sent. A release would do these steps.\n\n"+
		"1. Release %s of %s\n   commit: %s\n   title: %s\n   not built here: %s\n",
		s.API.Tag(), s.Repository, s.Revision, s.title(), strings.Join(absent, ", "))
	if len(changed) > 0 {
		_, _ = fmt.Fprintf(&text, "   changed files, which a release refuses:\n     %s\n", strings.Join(changed, "\n     "))
	}
	_, _ = fmt.Fprintf(&text, "\n%s:\n%s\nText of the release:\n%s\n2. Catalogue, only with a token\n", sumsFile, sums, s.notes())
	for _, target := range platform.All() {
		_, _ = fmt.Fprintf(&text, "   %s of %s for %s to %s/publish\n", addin.BundleFile(target), s.manifest.ID, target.Name, DefaultCatalogue)
	}
	return text.String()
}
