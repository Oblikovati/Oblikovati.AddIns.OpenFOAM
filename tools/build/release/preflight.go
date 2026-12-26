// SPDX-License-Identifier: GPL-3.0-or-later

package release

import (
	"context"
	"errors"
	"fmt"
	"os"

	"oblikovati.org/flow/tools/build/addin"
)

// Source is a commit that can be released.
type Source struct {
	Revision   string
	API        APIVersion
	Repository string
	manifest   manifest
}

// Check is what a person or a run wants to release.
type Check struct {
	Revision string
	API      string // the API of the request, or "" for that of go.mod
	// AllowDifferences permits changed files and other workflow files than main has. Only a
	// rehearsal can use it.
	AllowDifferences bool
}

// Preflight checks everything that a release needs and that is known before the long tests. It
// names all faults together, because each attempt costs a person time. It only reads.
//
//	source, err := p.Preflight(ctx, release.Check{Revision: revision, API: "v0.172.0"})
func (p Pipeline) Preflight(ctx context.Context, check Check) (Source, error) {
	if err := p.checkRevision(ctx, check.Revision); err != nil {
		return Source{}, err
	}
	repository, repositoryFault := p.repository()
	m, manifestFault := p.manifest()
	if manifestFault != nil {
		return Source{}, manifestFault
	}
	required, err := p.requirement(ctx)
	if err != nil {
		return Source{}, errors.Join(repositoryFault, err)
	}
	source := Source{check.Revision, required.api, repository, m}
	if repositoryFault == nil {
		repositoryFault = p.remoteFault(ctx, source, check)
	}
	return source, errors.Join(repositoryFault, m.fault(), p.commitFault(ctx, check), p.apiFault(ctx, required, m), check.apiFault(required.api), p.fileFault())
}

// remoteFault compares the source with what the repository has on GitHub.
func (p Pipeline) remoteFault(ctx context.Context, source Source, check Check) error {
	faults := []error{p.placeFault(ctx, source), p.versionFault(ctx, source)}
	if !check.AllowDifferences {
		faults = append(faults, p.workflowFault(ctx, source))
	}
	return errors.Join(faults...)
}

// apiFault finds a branch of a bump on which a person changed the API. Its release would have
// the tag of a different API than the request.
func (c Check) apiFault(required APIVersion) error {
	if c.API == "" || c.API == required.String() {
		return nil
	}
	return fmt.Errorf("go.mod of the commit has the API %s, expected %q of the request", required, c.API)
}

// commitFault proves that the files are those of the commit.
func (p Pipeline) commitFault(ctx context.Context, check Check) error {
	head, err := p.head(ctx)
	if err != nil {
		return err
	}
	if head != check.Revision {
		return fmt.Errorf("the source is at the commit %s, expected %s", head, check.Revision)
	}
	changed, err := p.changedFiles(ctx)
	if err == nil && len(changed) > 0 && !check.AllowDifferences {
		err = fmt.Errorf("the source has the changed files %q, expected none", changed)
	}
	return err
}

func (p Pipeline) apiFault(ctx context.Context, required requirement, m manifest) error {
	var faults []error
	if len(required.replaced) > 0 {
		faults = append(faults, fmt.Errorf("go.mod has a replace line for %q, expected none in a release", required.replaced))
	}
	if m.APICompat != required.api.Compat() {
		faults = append(faults, fmt.Errorf("%s: apiCompat is %q, expected %q for the API %s of go.mod",
			addin.ManifestFile, m.APICompat, required.api.Compat(), required.api))
	}
	_, err := p.publishedAPI(ctx, "tags/"+required.api.String())
	return errors.Join(append(faults, err)...)
}

func (p Pipeline) fileFault() error {
	var faults []error
	for _, name := range []string{addin.IconFile, addin.LicenseFile} {
		info, err := os.Stat(p.path(name))
		if err == nil && info.Size() == 0 {
			err = fmt.Errorf("%s has 0 bytes, expected its text", name)
		}
		faults = append(faults, err)
	}
	return errors.Join(faults...)
}

// placeFault proves that the tag and the release do not exist. With a tag that exists, gh would
// ignore the commit of the release.
func (p Pipeline) placeFault(ctx context.Context, source Source) error {
	tag := source.API.Tag()
	commit, err := p.commitOf(ctx, source.Repository, "tags/"+tag)
	if err != nil {
		return err
	}
	if commit != "" {
		return fmt.Errorf("the tag %s exists at the commit %s, expected no tag with this name", tag, commit)
	}
	return p.releaseFault(ctx, source.Repository, tag)
}

// releaseFault finds a release with a tag, and the draft that stays when GitHub stops a job
// during its upload.
func (p Pipeline) releaseFault(ctx context.Context, repository, tag string) error {
	exists, draft, err := p.ownRelease(ctx, repository, tag)
	if err != nil || !exists {
		return err
	}
	if draft {
		return fmt.Errorf("a draft of the release %s exists, expected none. It stays from an upload that was stopped. "+
			"Look at it, delete it with \"gh release delete %s --repo %s\", then start the release again", tag, tag, repository)
	}
	return fmt.Errorf("the release %s exists, expected none: a release is never changed", tag)
}
