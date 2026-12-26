// SPDX-License-Identifier: GPL-3.0-or-later

package release

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"oblikovati.org/flow/tools/build/addin"
	"oblikovati.org/flow/tools/build/platform"
)

// RehearsalOptions are the platforms that this computer can build. AllowDifferences
// permits files that are not in the commit, and workflow files that main does not have yet.
type RehearsalOptions struct {
	Platforms        []platform.Platform
	AllowDifferences bool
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
	source, err := p.Preflight(ctx, Check{Revision: revision, AllowDifferences: options.AllowDifferences})
	if err != nil {
		return "", err
	}
	refused, err := p.differences(ctx, source)
	if err != nil {
		return "", err
	}
	sums, err := p.rehearsePackages(ctx, options.Platforms)
	if err != nil {
		return "", err
	}
	return source.rehearsal(options.Platforms, refused, sums), nil
}

// differences is the text about all that a rehearsal can permit and a release refuses.
func (p Pipeline) differences(ctx context.Context, source Source) (string, error) {
	changed, err := p.changedFiles(ctx)
	workflows, otherErr := p.changedWorkflows(ctx, source)
	var text strings.Builder
	for _, list := range []struct {
		title string
		names []string
	}{{"changed files", changed}, {"workflow files that differ from main", workflows}} {
		if len(list.names) > 0 {
			_, _ = fmt.Fprintf(&text, "   %s, which a release refuses:\n     %s\n", list.title, strings.Join(list.names, "\n     "))
		}
	}
	return text.String(), errors.Join(err, otherErr)
}

func (p Pipeline) rehearsePackages(ctx context.Context, platforms []platform.Platform) (sums string, err error) {
	dist := p.path(filepath.Join("build", "rehearsal"))
	if err := os.RemoveAll(dist); err != nil {
		return "", err
	}
	for _, target := range platforms {
		if err := p.builder().Package(ctx, target, dist); err != nil {
			return "", fmt.Errorf("package of %s: %w", target.Name, err)
		}
	}
	if err := p.checkPackages(ctx, dist, platforms); err != nil {
		return "", err
	}
	return writeSums(dist, platforms)
}

func (s Source) rehearsal(built []platform.Platform, refused, sums string) string {
	var absent []string
	var text strings.Builder
	for _, target := range platform.All() {
		if !slices.Contains(built, target) {
			absent = append(absent, target.Name)
		}
	}
	_, _ = fmt.Fprintf(&text, "Nothing was sent. A release would do these steps.\n\n"+
		"1. Release %s of %s\n   commit: %s\n   title: %s\n   version: %s\n   not built here: %s\n%s",
		s.API.Tag(), s.Repository, s.Revision, s.title(), s.manifest.Version, strings.Join(absent, ", "), refused)
	_, _ = fmt.Fprintf(&text, "\n%s:\n%s\nText of the release:\n%s\n2. Catalogue, only with a token\n", sumsFile, sums, s.notes())
	for _, target := range platform.All() {
		_, _ = fmt.Fprintf(&text, "   %s of %s for %s to %s/publish\n", addin.BundleFile(target), s.manifest.ID, target.Name, DefaultCatalogue)
	}
	return text.String()
}
