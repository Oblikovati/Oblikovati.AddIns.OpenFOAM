// SPDX-License-Identifier: GPL-3.0-or-later

package release

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// workflowRun is a run of release.yml that has ended.
type workflowRun struct {
	number, address string
	ended           time.Time
}

// failedRun gives the address of a run in which the release for an API failed on a commit, or
// "". The API was published at a time, and an earlier run was thus for an older API.
func (p Pipeline) failedRun(ctx context.Context, repository, commit string, published time.Time) (string, error) {
	for _, status := range []string{"failure", "timed_out", "cancelled"} {
		runs, err := p.endedRuns(ctx, repository, commit, status)
		if err != nil {
			return "", err
		}
		for _, run := range runs {
			if run.ended.Before(published) {
				continue
			}
			if started, err := p.releaseStarted(ctx, repository, run, published); err != nil || started {
				return run.address, err
			}
		}
	}
	return "", nil
}

// endedRuns reads all pages. GitHub can filter by the time when a run was made, but a run can
// wait for hours before it starts.
func (p Pipeline) endedRuns(ctx context.Context, repository, commit, status string) ([]workflowRun, error) {
	text, err := p.output(ctx, "gh", "api", "--paginate", "--method", "GET", "repos/"+repository+"/actions/workflows/release.yml/runs",
		"-f", "head_sha="+commit, "-f", "status="+status, "-f", "per_page=100", "--jq", `.workflow_runs[]|"\(.id) \(.updated_at) \(.html_url)"`)
	if err != nil {
		return nil, err
	}
	var runs []workflowRun
	for line := range strings.Lines(text) {
		var ended string
		var run workflowRun
		if _, err := fmt.Sscan(line, &run.number, &ended, &run.address); err != nil {
			return nil, fmt.Errorf("run %q of release.yml: %w: expected its number, time, and address", line, err)
		}
		if run.ended, err = time.Parse(time.RFC3339, ended); err != nil {
			return nil, fmt.Errorf("run %q of release.yml: %w", line, err)
		}
		runs = append(runs, run)
	}
	return runs, nil
}

// attempt is one try of a run: GitHub keeps the jobs of each of them.
type attempt struct {
	jobs  int
	start time.Time // of its first job
}

// releaseStarted tells if a try of a run did more than its first job, the request, after the
// API was published. A run that GitHub cancelled while it waited, or a request without an answer
// of GitHub, is no failed release.
func (p Pipeline) releaseStarted(ctx context.Context, repository string, run workflowRun, published time.Time) (bool, error) {
	text, err := p.output(ctx, "gh", "api", "--paginate", "repos/"+repository+"/actions/runs/"+run.number+"/jobs?filter=all&per_page=100",
		"--jq", `.jobs[]|select(.conclusion!="skipped" and .started_at!=null)|"\(.run_attempt) \(.started_at)"`)
	if err != nil {
		return false, err
	}
	attempts, err := attemptsOf(text)
	if err != nil {
		return false, fmt.Errorf("jobs of the run %s: %w", run.address, err)
	}
	for _, try := range attempts {
		if try.jobs > 1 && !try.start.Before(published) {
			return true, nil
		}
	}
	return false, nil
}

// attemptsOf reads one line for each job: "<attempt> <time of the start>".
func attemptsOf(text string) (map[string]attempt, error) {
	attempts := map[string]attempt{}
	for line := range strings.Lines(text) {
		number, started, _ := strings.Cut(strings.TrimSpace(line), " ")
		start, err := time.Parse(time.RFC3339, started)
		if err != nil {
			return nil, err
		}
		try := attempts[number]
		if try.jobs == 0 || start.Before(try.start) {
			try.start = start
		}
		try.jobs++
		attempts[number] = try
	}
	return attempts, nil
}
