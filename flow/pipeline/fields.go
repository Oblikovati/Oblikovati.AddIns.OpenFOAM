// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/guard"
)

// reconstructGrace is the time that a reconstruction still has after a cancel. The
// user who stops a solver wants to keep its result.
const reconstructGrace = 2 * time.Minute

// collectFields makes sure that the last result is in the case folder. A run that was
// stopped can have no result, and it stays Stopped.
func (r *caseRun) collectFields(ctx context.Context, report StageReport) StageReport {
	verdict := r.reconstruct(ctx)
	if verdict.Outcome == Complete {
		verdict = checkFields(r.folder)
	}
	if verdict.Outcome == Complete {
		return report
	}
	if report.Outcome == Stopped {
		report.Reason += "; " + verdict.Reason
		report.addDetail(verdict.Detail)
		return report
	}
	return verdict
}

// reconstruct joins the last result of the ranks.
func (r *caseRun) reconstruct(ctx context.Context) StageReport {
	if r.ranks == 1 {
		return StageReport{Outcome: Complete}
	}
	if ranked := checkFields(filepath.Join(r.folder, "processor0")); ranked.Outcome != Complete {
		return ranked
	}
	longer, cancel := extend(ctx, reconstructGrace)
	defer cancel()
	return r.judge(r.program(longer, casegen.ReconstructPar))
}

// extend gives a context that ends some time after its parent.
func extend(ctx context.Context, grace time.Duration) (context.Context, context.CancelFunc) {
	longer, cancel := context.WithCancel(context.WithoutCancel(ctx))
	wait := guard.Relay(cancel, func() { cancelAfter(ctx, grace, longer, cancel) })
	return longer, func() { cancel(); wait() }
}

// cancelAfter returns when somebody else cancelled the longer context.
func cancelAfter(ctx context.Context, grace time.Duration, longer context.Context, cancel context.CancelFunc) {
	select {
	case <-longer.Done():
		return
	case <-ctx.Done():
	}
	select {
	case <-longer.Done():
	case <-time.After(grace):
		cancel()
	}
}

// checkFields finds the velocity and the pressure of the last iteration.
func checkFields(folder string) StageReport {
	last, err := lastTime(folder)
	if err != nil {
		return faulted("the results cannot be read", err)
	}
	if last == "" {
		return failure("the solver wrote no result, expected a folder with the number of an iteration")
	}
	for _, field := range []string{"U", "p"} {
		info, err := os.Stat(filepath.Join(folder, last, field))
		if err != nil || info.Size() == 0 {
			return noField(last+"/"+field, err)
		}
	}
	return StageReport{Outcome: Complete}
}

// noField is for a result file that is not there, or that is empty.
func noField(name string, err error) StageReport {
	report := failure("the result " + name + " is empty or absent, expected a field")
	if err != nil {
		report.Detail = err.Error()
	}
	return report
}

// lastTime is the folder of the last iteration above 0, or "" without a result.
func lastTime(folder string) (string, error) {
	entries, err := os.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	last, latest := "", 0
	for _, entry := range entries {
		if iteration, err := strconv.Atoi(entry.Name()); err == nil && entry.IsDir() && iteration > latest {
			last, latest = entry.Name(), iteration
		}
	}
	return last, nil
}
