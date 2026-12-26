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

// ask reads one address of the GitHub API. The caller decodes the JSON into its type.
func (p Pipeline) ask(ctx context.Context, address string) ([]byte, error) {
	text, err := p.output(ctx, "gh", "api", address)
	return []byte(text), err
}

// notTheAnswer is for an answer that is not the JSON of its type.
func notTheAnswer(address string, err error) error {
	return fmt.Errorf("answer of gh api %s: expected the JSON of the GitHub API: %w", address, err)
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
	address := "repos/" + apiRepository + "/releases/" + which
	raw, err := p.ask(ctx, address)
	if err != nil {
		return apiRelease{}, fmt.Errorf("release %s of %s: %w", which, apiRepository, err)
	}
	if err := json.Unmarshal(raw, &answer); err != nil {
		return apiRelease{}, notTheAnswer(address, err)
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
		return false, false, fmt.Errorf("releases of %s: expected a JSON list: %w", repository, err)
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
	address := "repos/" + repository + "/git/matching-refs/" + reference
	raw, err := p.ask(ctx, address)
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(raw, &found); err != nil {
		return "", notTheAnswer(address, err)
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
