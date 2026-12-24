// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"syscall"
)

// startField is the place of the start time in /proc/<pid>/stat, counted from the
// state, which is the first field after the name of the program.
const startField = 19

// processStart gives a text that is equal only for the same process: the number of
// this start of the computer and the time since then. A process that ended but whose
// parent did not wait for it is no process.
func processStart(process int) (string, error) {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", process))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
		return "", errNoProcess
	}
	if err != nil {
		return "", err
	}
	// The name is in brackets and can have spaces and brackets.
	fields := strings.Fields(string(raw[strings.LastIndexByte(string(raw), ')')+1:]))
	if len(fields) <= startField {
		return "", fmt.Errorf("state of the process %d is %q, expected %d fields or more", process, raw, startField+1)
	}
	if fields[0] == "Z" || fields[0] == "X" {
		return "", errNoProcess
	}
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	return strings.TrimSpace(string(boot)) + "/" + fields[startField], err
}
