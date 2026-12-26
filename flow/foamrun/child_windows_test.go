// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun_test

import "syscall"

// processExists opens the process, because Windows has no signal 0. A process
// that has ended stays open while another process has a handle of it.
func processExists(id int) bool {
	const stillRuns = syscall.WAIT_TIMEOUT
	process, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(id))
	if err != nil {
		return err == syscall.ERROR_ACCESS_DENIED
	}
	defer func() { _ = syscall.CloseHandle(process) }()
	event, err := syscall.WaitForSingleObject(process, 0)
	return err == nil && event == stillRuns
}
