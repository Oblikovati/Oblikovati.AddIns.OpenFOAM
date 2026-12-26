// SPDX-License-Identifier: GPL-3.0-or-later

package release

import (
	"context"
	"fmt"
)

// Sync moves main forward to the released commit and removes the branch of the bump. It never
// forces: when main has other commits, a person must decide.
//
//	text, err := p.Sync(ctx, revision)
func (p Pipeline) Sync(ctx context.Context, revision string) (string, error) {
	if err := p.checkRevision(ctx, revision); err != nil {
		return "", err
	}
	repository, err := p.repository()
	if err != nil {
		return "", err
	}
	source, err := p.requirement(ctx)
	if err != nil {
		return "", err
	}
	branch := source.api.Branch()
	text, err := p.moveMain(ctx, repository, revision)
	if err != nil {
		return "", fmt.Errorf("main did not move to %s. The release is complete. Open a pull request from %s to main "+
			"and merge it without a squash (RELEASING.md): %w", revision, branch, err)
	}
	return text, p.removeBranch(ctx, repository, branch, revision)
}

func (p Pipeline) moveMain(ctx context.Context, repository, revision string) (string, error) {
	status, err := p.position(ctx, repository, "main", revision)
	if err != nil {
		return "", err
	}
	switch status {
	case "diverged":
		return "", fmt.Errorf("main is %q from %s, expected \"ahead\", \"behind\", or \"identical\": main has commits that the release does not have", status, revision)
	case "ahead":
		_, err := p.output(ctx, "gh", "api", "--method", "PATCH", "repos/"+repository+"/git/refs/heads/main",
			"-f", "sha="+revision, "-F", "force=false")
		return "main moved forward to " + revision, err
	}
	return "main has the commit " + revision + " already", nil
}

// removeBranch keeps a branch with later commits, because they are nowhere else.
func (p Pipeline) removeBranch(ctx context.Context, repository, branch, revision string) error {
	commit, err := p.commitOf(ctx, repository, "heads/"+branch)
	if err != nil || commit != revision {
		return err
	}
	_, err = p.output(ctx, "gh", "api", "--method", "DELETE", "repos/"+repository+"/git/refs/heads/"+branch)
	return err
}
