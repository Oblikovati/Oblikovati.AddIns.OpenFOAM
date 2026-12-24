// SPDX-License-Identifier: GPL-3.0-or-later

package foamlog

import (
	"io"
	"strconv"
	"strings"
)

// ReadConvergence reads a simpleFoam log. When the solution did not converge,
// iterations is the last iteration that the solver started.
//
//	converged, iterations, err := foamlog.ReadConvergence(logFile)
func ReadConvergence(log io.Reader) (converged bool, iterations int, err error) {
	err = forEachLine(log, func(line string) bool {
		if rest, ok := strings.CutPrefix(line, "SIMPLE solution converged in "); ok {
			count, _, _ := strings.Cut(rest, " ")
			iterations, converged = atoiOrZero(count), true
		}
		if count, ok := iterationOf(line); ok {
			iterations = count
		}
		return !converged
	})
	return converged, iterations, err
}

// iterationOf reads a "Time = N" line. A steady run counts its iterations so.
func iterationOf(line string) (int, bool) {
	rest, ok := strings.CutPrefix(line, "Time = ")
	if !ok {
		return 0, false
	}
	count, err := strconv.Atoi(strings.TrimSuffix(rest, "s"))
	return count, err == nil
}
