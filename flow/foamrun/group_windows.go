// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package foamrun

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"unsafe"
)

var (
	kernel32                  = syscall.NewLazyDLL("kernel32.dll")
	createJobObject           = kernel32.NewProc("CreateJobObjectW")
	assignProcessToJobObject  = kernel32.NewProc("AssignProcessToJobObject")
	terminateJobObject        = kernel32.NewProc("TerminateJobObject")
	queryInformationJobObject = kernel32.NewProc("QueryInformationJobObject")
)

const (
	createNoWindow                = 0x08000000
	jobBasicAccountingInformation = 1
	killedExitCode                = 1
)

// jobAccounting has the layout of JOBOBJECT_BASIC_ACCOUNTING_INFORMATION.
type jobAccounting struct {
	totalUserTime, totalKernelTime, periodUserTime, periodKernelTime      int64
	pageFaults, totalProcesses, activeProcesses, totalTerminatedProcesses uint32
}

// processGroup is a job object with the started program and its children.
type processGroup struct{ job syscall.Handle }

func isolate(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
}

// groupOf puts the program in a new job.
//
// Known limit, to correct in the Windows milestone (M6): the program already runs
// before this call. A child that it starts in this gap is not in the job, and a
// stop does not end that child. os/exec cannot start a program inside a job; the
// correction is a start in the suspended state, or a job list for the new process.
func groupOf(started *os.Process) (processGroup, error) {
	job, _, err := createJobObject.Call(0, 0)
	if job == 0 {
		return processGroup{}, fmt.Errorf("process %d: no job object for it: %w", started.Pid, err)
	}
	group := processGroup{job: syscall.Handle(job)}
	var assigned uintptr
	handleErr := started.WithHandle(func(process uintptr) {
		assigned, _, err = assignProcessToJobObject.Call(job, process)
	})
	if handleErr != nil {
		err = handleErr
	}
	if assigned == 0 {
		group.close()
		return processGroup{}, fmt.Errorf("process %d: not accepted in a job object: %w", started.Pid, err)
	}
	return group, nil
}

// askToEnd does nothing: Windows has no end signal for a program without a
// console window. The kill step follows immediately.
func (g processGroup) askToEnd() (bool, error) { return false, nil }

// kill gives no error, because only isEmpty shows whether it had an effect.
func (g processGroup) kill() {
	_, _, _ = terminateJobObject.Call(uintptr(g.job), killedExitCode)
}

func (g processGroup) isEmpty() bool {
	var accounting jobAccounting
	ok, _, _ := queryInformationJobObject.Call(uintptr(g.job), jobBasicAccountingInformation,
		uintptr(unsafe.Pointer(&accounting)), unsafe.Sizeof(accounting), 0)
	return ok != 0 && accounting.activeProcesses == 0
}

// String names the processes for an error message.
func (g processGroup) String() string { return "in its job object" }

func (g processGroup) close() { _ = syscall.CloseHandle(g.job) }
