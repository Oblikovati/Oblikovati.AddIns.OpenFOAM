// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun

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

// ProcessStart gives a text that is equal only for the same process: the number of
// this start of the computer and the time since then. The process ID alone is no
// identity, because the system uses it again. The error is ErrNoProcess for an ID
// without a process, and also for a process that ended but whose parent did not wait
// for it.
//
// Example: start, err := foamrun.ProcessStart(os.Getpid())
func ProcessStart(process int) (string, error) {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", process))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
		return "", ErrNoProcess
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
		return "", ErrNoProcess
	}
	boot, err := bootID()
	return boot + "/" + fields[startField], err
}

// bootID is different after each start of the computer.
func bootID() (string, error) {
	raw, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	return strings.TrimSpace(string(raw)), err
}

// startedBeforeThisBoot is true only when a text of ProcessStart proves that the
// computer started again after it.
func startedBeforeThisBoot(start string) bool {
	then, _, isStart := strings.Cut(start, "/")
	now, err := bootID()
	return isStart && err == nil && then != now
}
