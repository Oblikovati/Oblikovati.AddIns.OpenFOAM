// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix && !linux

package foamrun

import (
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// ProcessStart gives the start time of a process as the program ps writes it. The
// standard library has no function for it on macOS and BSD. The error is
// ErrNoProcess for an ID without a process, and also for a process that ended but
// whose parent did not wait for it.
//
// Example: start, err := foamrun.ProcessStart(os.Getpid())
func ProcessStart(process int) (string, error) {
	command := exec.Command("/bin/ps", "-o", "stat=", "-o", "lstart=", "-p", strconv.Itoa(process))
	command.Env = []string{"LC_ALL=C", "TZ=UTC"} // the text must not change with the user or the season
	raw, err := command.Output()
	fields := strings.Fields(string(raw))
	var code *exec.ExitError
	if errors.As(err, &code) && len(fields) == 0 {
		return "", ErrNoProcess
	}
	if err != nil {
		return "", fmt.Errorf("ps for the process %d: %w", process, err)
	}
	if len(fields) < 2 {
		return "", fmt.Errorf("ps wrote %q for the process %d, expected a state and a start time", raw, process)
	}
	if strings.HasPrefix(fields[0], "Z") {
		return "", ErrNoProcess
	}
	return strings.Join(fields[1:], " "), nil
}

// startedBeforeThisBoot is always false: the text of ps does not name the start of the
// computer.
func startedBeforeThisBoot(string) bool { return false }
