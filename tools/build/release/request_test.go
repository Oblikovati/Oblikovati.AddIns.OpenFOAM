// SPDX-License-Identifier: GPL-3.0-or-later

package release_test

import (
	"context"
	"fmt"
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

// The API of the stage came out at 17:50:39.
const (
	before = "2026-12-25T16:00:00Z"
	after  = "2026-12-25T18:00:00Z"
)

// runs answers for the runs of release.yml with a conclusion: "<number> <time of its end>".
func (s *stage) runs(conclusion string, runs ...string) {
	var lines []string
	for _, run := range runs {
		number, _, _ := strings.Cut(run, " ")
		lines = append(lines, run+" https://github.com/run/"+number)
	}
	s.answer(runsPath+" -f head_sha="+revision+" -f status="+conclusion, strings.Join(lines, "\n"))
}

// jobs answers for the jobs of a run that were not skipped: "<attempt> <time of the start>".
func (s *stage) jobs(run string, jobs ...string) {
	s.answer("gh api --paginate repos/"+own+"/actions/runs/"+run+"/jobs", strings.Join(jobs, "\n"))
}

func TestAFailedRunStopsTheSchedule(t *testing.T) {
	for _, conclusion := range []string{"failure", "timed_out", "cancelled"} {
		s := newStage(t)
		s.runs(conclusion, "7 "+after)
		s.jobs("7", "1 "+after, "1 "+after)
		if got := s.request(t, scheduled()); got.Proceed || !strings.Contains(got.Reason, "https://github.com/run/7") {
			t.Errorf("%s: got %+v, want a stop that names the failed run", conclusion, got)
		}
		options := scheduled()
		options.Event = "workflow_dispatch"
		if got := s.request(t, options); !got.Proceed {
			t.Errorf("%s: got %+v, want that a person can try again", conclusion, got)
		}
	}
}

// Many later failures of the request, or a new attempt that ends in the request, must not hide
// a release that really failed.
func TestAFailedReleaseIsNotHidden(t *testing.T) {
	s := newStage(t)
	var runs []string
	for number := range 30 {
		run := fmt.Sprint(100 + number)
		runs = append(runs, run+" "+after)
		s.jobs(run, "1 "+after)
	}
	s.runs("failure", append(runs, "7 "+after)...)
	s.jobs("7", "1 "+after, "1 "+after, "2 "+after)
	if got := s.request(t, scheduled()); got.Proceed || !strings.Contains(got.Reason, "run/7") {
		t.Errorf("got %+v, want a stop that names the run 7", got)
	}
	if line := s.fake.Lines(runsPath)[0]; !strings.Contains(line, "per_page=100") || strings.Contains(line, "created") {
		t.Errorf("got %q, want all runs of this commit", line)
	}
	if line := s.fake.Lines("gh api --paginate repos/")[0]; !strings.Contains(line, "filter=all") {
		t.Errorf("got %q, want the jobs of all attempts", line)
	}
}

// GitHub cancels a run that waits when a newer one comes, and a request can fail because
// GitHub gives no answer. A run from before the release of the API was for an older one.
func TestARunWithoutThisReleaseDoesNotStopTheSchedule(t *testing.T) {
	for name, c := range map[string]struct {
		run  string
		jobs []string
	}{
		"only waited":          {"7 " + after, nil},
		"request failed":       {"7 " + after, []string{"1 " + after}},
		"request failed twice": {"7 " + after, []string{"1 " + after, "2 " + after}},
		"started before":       {"7 " + after, []string{"1 " + before, "1 " + after}},
		"jobs in no order":     {"7 " + after, []string{"1 " + after, "1 " + before}},
		"ended before":         {"7 " + before, []string{"1 " + before, "1 " + before}},
	} {
		s := newStage(t)
		s.runs("failure", c.run)
		s.jobs("7", c.jobs...)
		if got := s.request(t, scheduled()); !got.Proceed {
			t.Errorf("%s: got %+v, want a start", name, got)
		}
		if asked := len(s.fake.Lines("gh api --paginate repos/")); asked > 0 && name == "ended before" {
			t.Errorf("got %d questions about the jobs of a run that ended before, want none", asked)
		}
	}
	s := newStage(t)
	s.runs("failure", "7 yesterday")
	_, err := s.pipeline.Request(context.Background(), scheduled())
	expectError(t, err, "yesterday")
}

func TestARequestFromAWrongPlaceIsRefused(t *testing.T) {
	s := newStage(t)
	_, err := s.pipeline.Request(context.Background(), release.RequestOptions{Ref: "refs/heads/feat/x"})
	expectError(t, err, "refs/heads/feat/x", "refs/heads/main")
	s.pipeline.Repository = "someone/fork"
	_, err = s.pipeline.Request(context.Background(), release.RequestOptions{})
	expectError(t, err, "someone/fork", own)
}
