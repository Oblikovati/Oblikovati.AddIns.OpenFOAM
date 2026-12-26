// SPDX-License-Identifier: GPL-3.0-or-later

package release

import (
	"context"
	"errors"
	"fmt"
)

// RequestOptions are what started the run of the workflow. All fields are empty on a computer.
type RequestOptions struct {
	APIRef string // the API version that a person asks for, or "" for the latest
	Event  string // GITHUB_EVENT_NAME
	Commit string // GITHUB_SHA
	Ref    string // GITHUB_REF
}

// Request is the answer to "is a release necessary?". Reason tells why Proceed is false.
type Request struct {
	Proceed bool
	API     APIVersion
	Bump    bool // go.mod must change first
	Reason  string
}

// Outputs are the lines for the file GITHUB_OUTPUT.
//
//	_, err := output.WriteString(request.Outputs()) // "proceed=true\napi=v0.172.0\n..."
func (r Request) Outputs() string {
	return fmt.Sprintf("proceed=%v\napi=%s\ntag=%s\nbump=%v\n", r.Proceed, r.API, r.API.Tag(), r.Bump)
}

const mainRef = "refs/heads/main"

// Request compares the releases of the API with those of Flow. It only reads.
//
// The schedule does not repeat a release that failed: it waits for a new commit on main, for a
// new release of the API, or for a person who starts the workflow.
//
//	request, err := p.Request(ctx, release.RequestOptions{APIRef: "v0.172.0"})
func (p Pipeline) Request(ctx context.Context, options RequestOptions) (Request, error) {
	if options.Ref != "" && options.Ref != mainRef {
		return Request{}, fmt.Errorf("the run is on %q, expected %s: a release comes only from main", options.Ref, mainRef)
	}
	source, err := p.requirement(ctx)
	if err != nil {
		return Request{}, err
	}
	wanted, err := p.wantedAPI(ctx, options.APIRef)
	if err != nil {
		return Request{}, err
	}
	return p.compared(ctx, wanted, source.api, options)
}

func (p Pipeline) compared(ctx context.Context, wanted apiRelease, required APIVersion, options RequestOptions) (request Request, err error) {
	request = Request{API: wanted.version, Bump: required.OlderThan(wanted.version)}
	if wanted.version.OlderThan(required) {
		request.Reason, err = stepBack(wanted.version, required, options)
		return request, err
	}
	request.Reason, err = p.obstacle(ctx, wanted, options)
	request.Proceed = err == nil && request.Reason == ""
	return request, err
}

// stepBack is the reason for the schedule and an error for a person. A correction of an older
// API can be the latest release, and the schedule must not fail each hour because of it.
func stepBack(wanted, required APIVersion, options RequestOptions) (string, error) {
	reason := fmt.Sprintf("the API %s is older than %s in go.mod", wanted, required)
	if options.APIRef != "" {
		return "", errors.New(reason + ", expected this version or a newer one")
	}
	return reason, nil
}

func (p Pipeline) wantedAPI(ctx context.Context, reference string) (apiRelease, error) {
	if reference == "" {
		return p.publishedAPI(ctx, "latest")
	}
	version, err := ParseAPIVersion(reference)
	if err != nil {
		return apiRelease{}, err
	}
	return p.publishedAPI(ctx, "tags/"+version.String())
}

// obstacle tells why no release must start, or "".
func (p Pipeline) obstacle(ctx context.Context, wanted apiRelease, options RequestOptions) (string, error) {
	repository, err := p.repository()
	if err != nil {
		return "", err
	}
	tag := wanted.version.Tag()
	exists, draft, err := p.ownRelease(ctx, repository, tag)
	if err != nil {
		return "", err
	}
	if exists && !draft {
		return "the release " + tag + " exists", nil
	}
	if options.Event != "schedule" {
		return "", nil
	}
	return p.failure(ctx, repository, wanted, options)
}

func (p Pipeline) failure(ctx context.Context, repository string, wanted apiRelease, options RequestOptions) (string, error) {
	failed, err := p.failedRun(ctx, repository, options.Commit, wanted.published)
	if err != nil || failed == "" {
		return "", err
	}
	return fmt.Sprintf("the release %s failed on this commit: %s. The schedule tries again after a new commit on main. "+
		"To try now, start the workflow by hand", wanted.version.Tag(), failed), nil
}
