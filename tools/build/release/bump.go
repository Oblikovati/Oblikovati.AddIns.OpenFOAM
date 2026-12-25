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

var compatForm = regexp.MustCompile(`("apiCompat"\s*:\s*)"[^"]*"`)

// bumpedFiles are the only files that a bump can change.
var bumpedFiles = []string{"go.mod", "go.sum", addin.ManifestFile}

// Bump sets the API version in go.mod, go.sum, and the manifest. It never goes back.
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
	text, err := p.manifestWith(api)
	if err != nil {
		return err
	}
	if err := p.takeAPI(ctx, api); err != nil {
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

// manifestWith changes only the value, so that the form of the file stays.
func (p Pipeline) manifestWith(api APIVersion) (string, error) {
	raw, err := os.ReadFile(p.path(addin.ManifestFile))
	if err != nil {
		return "", err
	}
	if found := len(compatForm.FindAll(raw, -1)); found != 1 {
		return "", fmt.Errorf("%s has %d fields apiCompat, expected 1", addin.ManifestFile, found)
	}
	return string(compatForm.ReplaceAll(raw, []byte(`${1}"`+api.Compat()+`"`))), nil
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
