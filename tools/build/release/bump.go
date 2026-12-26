// SPDX-License-Identifier: GPL-3.0-or-later

package release

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"oblikovati.org/flow/tools/build/addin"
)

// bumpedFiles are the only files that a bump can change.
var bumpedFiles = []string{"go.mod", "go.sum", addin.ManifestFile}

// Bump sets the API version in go.mod, go.sum, and the manifest, and gives Flow the next free
// version. It never goes back. A source that has this API and a free version stays as it is.
//
//	err := p.Bump(ctx, api)
func (p Pipeline) Bump(ctx context.Context, api APIVersion) error {
	before, err := p.requirement(ctx)
	if err != nil {
		return err
	}
	if api.OlderThan(before.api) {
		return fmt.Errorf("the API %s is older than %s in go.mod, expected this version or a newer one", api, before.api)
	}
	m, err := p.manifest()
	if err != nil {
		return err
	}
	complete := before.api == api && m.APICompat == api.Compat()
	version, err := p.freeVersion(ctx, m, complete)
	if err != nil || complete && version.String() == m.Version {
		return err
	}
	return p.raise(ctx, version, api)
}

// raise writes the manifest as the last step, because the go tool can refuse the API.
func (p Pipeline) raise(ctx context.Context, version flowVersion, api APIVersion) error {
	text, err := p.bumpedManifest(version, api)
	if err == nil {
		err = p.takeAPI(ctx, api)
	}
	if err != nil {
		return err
	}
	return os.WriteFile(p.path(addin.ManifestFile), []byte(text), 0o644)
}

// takeAPI changes go.mod and go.sum, and proves that the go tool took exactly this version.
func (p Pipeline) takeAPI(ctx context.Context, api APIVersion) error {
	for _, step := range [][]string{{"get", addin.APIModule + "@" + api.String()}, {"mod", "tidy"}} {
		if _, err := p.goTool(ctx, step...); err != nil {
			return err
		}
	}
	after, err := p.requirement(ctx)
	if err == nil && after.api != api {
		err = fmt.Errorf("go.mod requires the API %s after the bump, expected %s", after.api, api)
	}
	return err
}

// bumpedManifest changes only two values, so that the form of the file stays.
func (p Pipeline) bumpedManifest(version flowVersion, api APIVersion) (string, error) {
	raw, err := os.ReadFile(p.path(addin.ManifestFile))
	if err != nil {
		return "", err
	}
	text, err := withField(string(raw), "apiCompat", api.Compat())
	if err != nil {
		return "", err
	}
	return withField(text, "version", version.String())
}

// freeVersion is the next one after the manifest and after each release. main can be behind the
// releases when its last step was refused. With keep, the version of the manifest is sufficient
// when it is higher than that of each release.
func (p Pipeline) freeVersion(ctx context.Context, m manifest, keep bool) (flowVersion, error) {
	version, err := parseFlowVersion(m.Version)
	if err != nil {
		return flowVersion{}, err
	}
	repository, err := p.repository()
	if err != nil {
		return flowVersion{}, err
	}
	newest, err := p.newestRelease(ctx, repository)
	if err != nil || keep && newest.permits(version) {
		return version, err
	}
	if version.olderThan(newest.version) {
		version = newest.version
	}
	return version.next(), nil
}

func withField(text, name, value string) (string, error) {
	form := regexp.MustCompile(`("` + regexp.QuoteMeta(name) + `"\s*:\s*)"[^"]*"`)
	if found := len(form.FindAllString(text, -1)); found != 1 {
		return "", fmt.Errorf("%s has %d fields %s, expected 1", addin.ManifestFile, found, name)
	}
	return form.ReplaceAllString(text, `${1}"`+value+`"`), nil
}

// Branch gives the commit for a release with an API version. When go.mod is older, this is a
// commit with the bump on a branch of its own, which main gets only after the release.
//
//	revision, err := p.Branch(ctx, api)
func (p Pipeline) Branch(ctx context.Context, api APIVersion) (string, error) {
	source, err := p.requirement(ctx)
	repository, otherErr := p.repository()
	if err := errors.Join(err, otherErr); err != nil {
		return "", err
	}
	// Only a token that can write sees a draft, and this is the first job that has one.
	if err := p.releaseFault(ctx, repository, api.Tag()); err != nil {
		return "", err
	}
	if source.api == api {
		return p.head(ctx)
	}
	return p.bumpedCommit(ctx, repository, api)
}

func (p Pipeline) bumpedCommit(ctx context.Context, repository string, api APIVersion) (string, error) {
	existing, err := p.commitOf(ctx, repository, "heads/"+api.Branch())
	if err != nil {
		return "", err
	}
	if existing != "" {
		return existing, p.checkBranch(ctx, repository, api.Branch(), existing)
	}
	return p.pushBump(ctx, repository, api)
}

// checkBranch accepts the branch of an earlier attempt, also with corrections of a person, but
// only with all of main in it. Else main could not go forward to the released commit.
func (p Pipeline) checkBranch(ctx context.Context, repository, branch, commit string) error {
	base, err := p.head(ctx)
	if err != nil {
		return err
	}
	status, err := p.position(ctx, repository, base, commit)
	if err != nil || status == "ahead" {
		return err
	}
	return fmt.Errorf("the branch %s is %s to %s of main, expected ahead: merge main into it, or delete it and start again", branch, status, base)
}

func (p Pipeline) pushBump(ctx context.Context, repository string, api APIVersion) (string, error) {
	if changed, err := p.changedFiles(ctx); err != nil || len(changed) > 0 {
		return "", errors.Join(err, fmt.Errorf("the source has the changed files %q before the bump, expected none", changed))
	}
	if err := p.Bump(ctx, api); err != nil {
		return "", err
	}
	if err := p.commitBump(ctx, api); err != nil {
		return "", err
	}
	// The checkout keeps no token, so only this command gets one: gh gives it to git.
	if _, err := p.output(ctx, "git", "-c", "credential.helper=", "-c", "credential.helper=!gh auth git-credential",
		"push", "https://github.com/"+repository+".git", "HEAD:refs/heads/"+api.Branch()); err != nil {
		return "", err
	}
	return p.head(ctx)
}

func (p Pipeline) commitBump(ctx context.Context, api APIVersion) error {
	if err := p.onlyBumpedFiles(ctx); err != nil {
		return err
	}
	message := fmt.Sprintf("build: use the API %s\n\nThe release of Flow for this API needs it in go.mod and in the manifest.\nThe release pipeline made this commit.", api)
	_, err := p.output(ctx, "git", "-c", "user.name=github-actions[bot]",
		"-c", "user.email=41898282+github-actions[bot]@users.noreply.github.com", "commit", "--all", "--message", message)
	return err
}

func (p Pipeline) onlyBumpedFiles(ctx context.Context) error {
	changed, err := p.changedFiles(ctx)
	if err != nil {
		return err
	}
	for _, line := range changed {
		if name := strings.TrimSpace(line[min(2, len(line)):]); !slices.Contains(bumpedFiles, name) {
			return fmt.Errorf("the bump changed %q, expected only %q", name, bumpedFiles)
		}
	}
	return nil
}
