// SPDX-License-Identifier: GPL-3.0-or-later

package release

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

const apiRepository = "Oblikovati/Oblikovati.API"

// ask reads one address of the GitHub API as JSON.
func (p Pipeline) ask(ctx context.Context, answer any, arguments ...string) error { //nolint:forbidigo // json.Unmarshal takes each type
	text, err := p.output(ctx, append([]string{"gh", "api"}, arguments...)...)
	if err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(text), answer); err != nil {
		return fmt.Errorf("answer of gh api %s: %w", arguments, err)
	}
	return nil
}

// apiRelease is a published stable release of the API.
type apiRelease struct {
	version   APIVersion
	published time.Time
}

// publishedAPI reads one release of the API: "latest" or "tags/v0.172.0".
func (p Pipeline) publishedAPI(ctx context.Context, which string) (apiRelease, error) {
	var answer struct {
		TagName     string    `json:"tag_name"`
		Draft       bool      `json:"draft"`
		Prerelease  bool      `json:"prerelease"`
		PublishedAt time.Time `json:"published_at"`
	}
	if err := p.ask(ctx, &answer, "repos/"+apiRepository+"/releases/"+which); err != nil {
		return apiRelease{}, fmt.Errorf("release %s of %s: %w", which, apiRepository, err)
	}
	if answer.Draft || answer.Prerelease {
		return apiRelease{}, fmt.Errorf("release %s of %s: draft %v, pre-release %v, expected a published stable release",
			answer.TagName, apiRepository, answer.Draft, answer.Prerelease)
	}
	version, err := ParseAPIVersion(answer.TagName)
	return apiRelease{version, answer.PublishedAt}, err
}

// ownRelease finds the release of Flow with a tag. GitHub shows a draft only to a token that
// can write.
func (p Pipeline) ownRelease(ctx context.Context, repository, tag string) (exists, draft bool, err error) {
	text, err := p.output(ctx, "gh", "release", "list", "--repo", repository, "--limit", "1000", "--json", "tagName,isDraft")
	if err != nil {
		return false, false, err
	}
	var releases []struct {
		TagName string
		IsDraft bool
	}
	if err := json.Unmarshal([]byte(text), &releases); err != nil {
		return false, false, fmt.Errorf("releases of %s: %w", repository, err)
	}
	for _, r := range releases {
		if r.TagName == tag {
			return true, r.IsDraft, nil
		}
	}
	return false, false, nil
}

// commitOf gives the commit of "heads/<branch>" or "tags/<tag>", or "" when it does not exist.
// GitHub answers with each reference that starts with the name.
func (p Pipeline) commitOf(ctx context.Context, repository, reference string) (string, error) {
	var found []struct {
		Ref    string
		Object struct{ SHA string }
	}
	if err := p.ask(ctx, &found, "repos/"+repository+"/git/matching-refs/"+reference); err != nil {
		return "", err
	}
	for _, r := range found {
		if r.Ref == "refs/"+reference {
			return r.Object.SHA, nil
		}
	}
	return "", nil
}

// position tells where a commit is, seen from a base: ahead, behind, identical, or diverged.
func (p Pipeline) position(ctx context.Context, repository, base, commit string) (string, error) {
	status, err := p.output(ctx, "gh", "api", "repos/"+repository+"/compare/"+base+"..."+commit, "--jq", ".status")
	if err == nil && !slices.Contains([]string{"ahead", "behind", "identical", "diverged"}, status) {
		err = fmt.Errorf("commit %s seen from %s is %q, expected ahead, behind, identical, or diverged", commit, base, status)
	}
	return status, err
}

type workflowRun struct {
	ID      int64  `json:"id"`
	HTMLURL string `json:"html_url"`
}

// failedRun gives the address of a release run that failed on a commit after a time, or "".
func (p Pipeline) failedRun(ctx context.Context, repository, commit string, since time.Time) (string, error) {
	for _, status := range []string{"failure", "timed_out", "cancelled"} {
		var answer struct {
			Runs []workflowRun `json:"workflow_runs"`
		}
		err := p.ask(ctx, &answer, "--method", "GET", "repos/"+repository+"/actions/workflows/release.yml/runs",
			"-f", "head_sha="+commit, "-f", "status="+status, "-f", "created=>="+since.UTC().Format(time.RFC3339), "-f", "per_page=10")
		if err != nil {
			return "", err
		}
		for _, run := range answer.Runs {
			if started, err := p.releaseStarted(ctx, repository, run); err != nil || started {
				return run.HTMLURL, err
			}
		}
	}
	return "", nil
}

// releaseStarted tells if a run did more than its first job, the request. A run that GitHub
// cancelled while it waited, or a request without an answer of GitHub, is no failed release.
func (p Pipeline) releaseStarted(ctx context.Context, repository string, run workflowRun) (bool, error) {
	var answer struct {
		Jobs []struct {
			Conclusion string `json:"conclusion"`
		} `json:"jobs"`
	}
	if err := p.ask(ctx, &answer, fmt.Sprintf("repos/%s/actions/runs/%d/jobs", repository, run.ID)); err != nil {
		return false, err
	}
	ran := 0
	for _, job := range answer.Jobs {
		if job.Conclusion != "skipped" {
			ran++
		}
	}
	return ran > 1, nil
}
