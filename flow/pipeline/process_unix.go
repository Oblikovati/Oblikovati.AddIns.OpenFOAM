// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix && !linux

package pipeline

import (
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// processStart gives the start time of a process as the program ps writes it. The
// standard library has no function for it on macOS and BSD. A process that ended but
// whose parent did not wait for it is no process.
func processStart(process int) (string, error) {
	command := exec.Command("/bin/ps", "-o", "stat=", "-o", "lstart=", "-p", strconv.Itoa(process))
	command.Env = []string{"LC_ALL=C", "TZ=UTC"} // the text must not change with the user or the season
	raw, err := command.Output()
	fields := strings.Fields(string(raw))
	var code *exec.ExitError
	if errors.As(err, &code) && len(fields) == 0 {
		return "", errNoProcess
	}
	if err != nil {
		return "", fmt.Errorf("ps for the process %d: %w", process, err)
	}
	if len(fields) < 2 {
		return "", fmt.Errorf("ps wrote %q for the process %d, expected a state and a start time", raw, process)
	}
	if strings.HasPrefix(fields[0], "Z") {
		return "", errNoProcess
	}
	return strings.Join(fields[1:], " "), nil
}
