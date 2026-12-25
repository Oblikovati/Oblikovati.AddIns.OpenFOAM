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

// Preflight checks everything that a release needs and that is known before the long tests. It
// names all faults together, because each attempt costs a person time. It only reads.
//
//	source, err := p.Preflight(ctx, revision, false)
func (p Pipeline) Preflight(ctx context.Context, revision string, allowDirty bool) (Source, error) {
	if err := p.checkRevision(ctx, revision); err != nil {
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
	source := Source{revision, required.api, repository, m}
	faults := []error{repositoryFault, m.fault(), p.commitFault(ctx, revision, allowDirty), p.apiFault(ctx, required, m), p.fileFault()}
	if repositoryFault == nil {
		faults = append(faults, p.placeFault(ctx, source))
	}
	return source, errors.Join(faults...)
}

// commitFault proves that the files are those of the commit.
func (p Pipeline) commitFault(ctx context.Context, revision string, allowDirty bool) error {
	head, err := p.head(ctx)
	if err != nil {
		return err
	}
	if head != revision {
		return fmt.Errorf("the source is at the commit %s, expected %s", head, revision)
	}
	changed, err := p.changedFiles(ctx)
	if err == nil && len(changed) > 0 && !allowDirty {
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
	exists, draft, err := p.ownRelease(ctx, source.Repository, tag)
	if err == nil && exists {
		err = fmt.Errorf("the release %s exists (draft %v), expected none: a release is never changed. Look at a draft, then delete it", tag, draft)
	}
	return err
}
