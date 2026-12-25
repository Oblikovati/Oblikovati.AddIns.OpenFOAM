// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun

import (
	"errors"
	"fmt"
	"strconv"
	"syscall"
)

const (
	queryLimitedInformation = 0x1000
	errorInvalidParameter   = syscall.Errno(87) // the answer for an ID that is not in use
)

// ProcessStart gives the creation time of a process. A process that ended stays
// open while a program has a handle of it, thus the wait is necessary. The error is
// ErrNoProcess for an ID without a process.
//
// Example: start, err := foamrun.ProcessStart(os.Getpid())
func ProcessStart(process int) (string, error) {
	handle, err := syscall.OpenProcess(queryLimitedInformation|syscall.SYNCHRONIZE, false, uint32(process))
	if errors.Is(err, errorInvalidParameter) {
		return "", ErrNoProcess
	}
	if err != nil {
		return "", fmt.Errorf("open the process %d: %w", process, err)
	}
	defer func() { _ = syscall.CloseHandle(handle) }()
	if event, err := syscall.WaitForSingleObject(handle, 0); err == nil && event == syscall.WAIT_OBJECT_0 {
		return "", ErrNoProcess
	}
	var created, ended, kernel, user syscall.Filetime
	if err := syscall.GetProcessTimes(handle, &created, &ended, &kernel, &user); err != nil {
		return "", fmt.Errorf("times of the process %d: %w", process, err)
	}
	return strconv.FormatInt(created.Nanoseconds(), 10), nil
}

// startedBeforeThisBoot is always false, and Windows does not need it: the system ends
// the children of a run with its job.
func startedBeforeThisBoot(string) bool { return false }
