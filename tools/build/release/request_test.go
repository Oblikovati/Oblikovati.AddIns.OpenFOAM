// SPDX-License-Identifier: GPL-3.0-or-later

package release_test

import (
	"context"
	"strings"
	"testing"

	"oblikovati.org/flow/tools/build/release"
)

func (s *stage) request(t *testing.T, options release.RequestOptions) release.Request {
	t.Helper()
	got, err := s.pipeline.Request(context.Background(), options)
	if err != nil {
		t.Fatal(err)
	}
	if changed := s.changes(); len(changed) > 0 {
		t.Errorf("a request changed GitHub: %q", changed)
	}
	return got
}

func TestAnAPIWithoutAReleaseOfFlowProceeds(t *testing.T) {
	s := newStage(t)
	want := "proceed=true\napi=v0.172.0\ntag=api-v0.172.0\nbump=false\n"
	if got := s.request(t, release.RequestOptions{}); got.Outputs() != want {
		t.Errorf("got the outputs %q, want %q", got.Outputs(), want)
	}
	s.apiRelease("latest", "v0.173.0", "")
	if got := s.request(t, release.RequestOptions{}); !got.Proceed || !got.Bump || got.API.Tag() != "api-v0.173.0" {
		t.Errorf("got %+v for a newer API, want a bump", got)
	}
}

func TestAReleaseThatExistsStopsTheRequest(t *testing.T) {
	s := newStage(t)
	s.answer("gh release list", `[{"tagName":"api-v0.172.0","isDraft":false}]`)
	got := s.request(t, release.RequestOptions{Event: "workflow_dispatch"})
	if got.Proceed || !strings.Contains(got.Reason, "api-v0.172.0") {
		t.Errorf("got %+v, want a stop that names the release", got)
	}
	s.answer("gh release list", `[{"tagName":"api-v0.172.0","isDraft":true},{"tagName":"api-v0.172.01"}]`)
	if got := s.request(t, release.RequestOptions{}); !got.Proceed {
		t.Errorf("got %+v for a draft of a release that failed, want a new attempt", got)
	}
}

func TestOnlyAPublishedStableAPIIsAccepted(t *testing.T) {
	for more, part := range map[string]string{`,"prerelease":true`: "pre-release", `,"draft":true`: "draft"} {
		s := newStage(t)
		s.apiRelease("tags/v0.173.0", "v0.173.0", more)
		_, err := s.pipeline.Request(context.Background(), release.RequestOptions{APIRef: "v0.173.0"})
		expectError(t, err, "v0.173.0", part)
	}
	for _, form := range []string{"0.173.0", "v0.173", "v0.173.0-rc1", "main", "v01.2.3", "v0.173.0\nproceed=true", "v0.173.99999999999999999999"} {
		s := newStage(t)
		_, err := s.pipeline.Request(context.Background(), release.RequestOptions{APIRef: form})
		expectError(t, err, "vMAJOR.MINOR.PATCH")
		if len(s.fake.Lines("gh")) > 0 {
			t.Errorf("%q: got the commands %q, want none with a wrong form", form, s.fake.Lines("gh"))
		}
	}
	s := newStage(t)
	s.fail(apiPath+"latest", "HTTP 502")
	_, err := s.pipeline.Request(context.Background(), release.RequestOptions{})
	expectError(t, err, "HTTP 502")
}

// A correction of an older API can become the latest release. The schedule must then not fail
// each hour, but a person who asks for it gets the reason.
func TestAnOlderAPIIsNeverUsed(t *testing.T) {
	s := newStage(t)
	s.required = "v0.173.0"
	if got := s.request(t, release.RequestOptions{}); got.Proceed || !strings.Contains(got.Reason, "v0.173.0") {
		t.Errorf("got %+v, want a stop that names the API of go.mod", got)
	}
	_, err := s.pipeline.Request(context.Background(), release.RequestOptions{APIRef: "v0.172.0"})
	expectError(t, err, "v0.172.0", "v0.173.0", "older")
}

func scheduled() release.RequestOptions {
	return release.RequestOptions{Event: "schedule", Commit: revision, Ref: "refs/heads/main"}
}

// run answers for one run of release.yml with a conclusion, and for the ends of its jobs.
func (s *stage) run(conclusion string, jobs ...string) {
	s.answer(runsPath+" -f head_sha="+revision+" -f status="+conclusion, `{"workflow_runs":[{"id":7,"html_url":"https://github.com/run/7"}]}`)
	var list []string
	for _, end := range jobs {
		list = append(list, `{"conclusion":"`+end+`"}`)
	}
	s.answer(ownPath+"/actions/runs/7/jobs", `{"jobs":[`+strings.Join(list, ",")+`]}`)
}

func TestAFailedRunStopsTheSchedule(t *testing.T) {
	for _, conclusion := range []string{"failure", "timed_out", "cancelled"} {
		s := newStage(t)
		s.run(conclusion, "success", conclusion, "skipped")
		if got := s.request(t, scheduled()); got.Proceed || !strings.Contains(got.Reason, "https://github.com/run/7") {
			t.Errorf("%s: got %+v, want a stop that names the failed run", conclusion, got)
		}
		line := s.fake.Lines(runsPath)[0]
		if !strings.Contains(line, "created=>=2026-12-25T17:50:39Z") {
			t.Errorf("got %q, want only the runs after the release of the API", line)
		}
		options := scheduled()
		options.Event = "workflow_dispatch"
		if got := s.request(t, options); !got.Proceed {
			t.Errorf("%s: got %+v, want that a person can try again", conclusion, got)
		}
	}
}

// GitHub cancels a run that waits when a newer one comes, and a request can fail because
// GitHub gives no answer. Such a run must not stop the releases.
func TestARunWithoutAReleaseDoesNotStopTheSchedule(t *testing.T) {
	for conclusion, jobs := range map[string][]string{"cancelled": nil, "failure": {"failure", "skipped", "skipped"}} {
		s := newStage(t)
		s.run(conclusion, jobs...)
		if got := s.request(t, scheduled()); !got.Proceed {
			t.Errorf("%s with the jobs %q: got %+v, want a start", conclusion, jobs, got)
		}
	}
}

func TestARequestFromAWrongPlaceIsRefused(t *testing.T) {
	s := newStage(t)
	_, err := s.pipeline.Request(context.Background(), release.RequestOptions{Ref: "refs/heads/feat/x"})
	expectError(t, err, "refs/heads/feat/x", "refs/heads/main")
	s.pipeline.Repository = "someone/fork"
	_, err = s.pipeline.Request(context.Background(), release.RequestOptions{})
	expectError(t, err, "someone/fork", own)
}
