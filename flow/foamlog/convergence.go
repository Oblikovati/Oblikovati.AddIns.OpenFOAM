// SPDX-License-Identifier: GPL-3.0-or-later

package foamlog

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

// ReadConvergence reads a simpleFoam log. When the solution did not converge,
// iterations is the last iteration that the solver started. A log line with an
// iteration number that cannot be read is an error.
//
//	converged, iterations, err := foamlog.ReadConvergence(logFile)
func ReadConvergence(log io.Reader) (converged bool, iterations int, err error) {
	var bad error
	err = forEachLine(log, func(line string) bool {
		count, done, ok, unreadable := iterationOf(line)
		if ok {
			iterations, converged = count, done
		}
		bad = unreadable
		return !converged && bad == nil
	})
	if err == nil {
		err = bad
	}
	return converged, iterations, err
}

const (
	solvedPrefix = "SIMPLE solution converged in "
	timePrefix   = "Time = " // a steady run counts its iterations so
)

// iterationOf reads the iteration number of a line. ok is false for a line that
// has none, and done is true for the line of a converged solution.
func iterationOf(line string) (count int, done, ok bool, err error) {
	rest, done := strings.CutPrefix(line, solvedPrefix)
	if done {
		rest, _, _ = strings.Cut(rest, " ")
	} else if rest, ok = strings.CutPrefix(line, timePrefix); ok {
		rest = strings.TrimSuffix(rest, "s")
	} else {
		return 0, false, false, nil
	}
	count, convErr := strconv.Atoi(rest)
	if convErr != nil {
		return 0, false, false, fmt.Errorf("log line %q: expected a whole number of iterations", line)
	}
	return count, done, true, nil
}
