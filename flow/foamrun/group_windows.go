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
	setInformationJobObject   = kernel32.NewProc("SetInformationJobObject")
)

const (
	createNoWindow                = 0x08000000
	processSetQuota               = 0x0100
	jobBasicAccountingInformation = 1
	jobExtendedLimitInformation   = 9
	jobLimitKillOnJobClose        = 0x2000
	killedExitCode                = 1
)

// jobAccounting has the layout of JOBOBJECT_BASIC_ACCOUNTING_INFORMATION.
type jobAccounting struct {
	totalUserTime, totalKernelTime, periodUserTime, periodKernelTime      int64
	pageFaults, totalProcesses, activeProcesses, totalTerminatedProcesses uint32
}

// jobLimits has the layout of JOBOBJECT_EXTENDED_LIMIT_INFORMATION.
type jobLimits struct {
	perProcessUserTime, perJobUserTime int64
	limitFlags                         uint32
	minimumWorkingSet                  uintptr
	maximumWorkingSet                  uintptr
	activeProcessLimit                 uint32
	affinity                           uintptr
	priorityClass, schedulingClass     uint32
	ioCounters                         [6]uint64
	processMemory, jobMemory           uintptr
	peakProcessMemory, peakJobMemory   uintptr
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
func groupOf(started *os.Process) (group processGroup, err error) {
	handleErr := started.WithHandle(func(process uintptr) { group, err = newJob(started.Pid, process) })
	if handleErr != nil {
		return processGroup{}, fmt.Errorf("process %d: %w", started.Pid, handleErr)
	}
	return group, err
}

// groupOfLeftover opens the process itself, because a handle of os.FindProcess has no
// right to put the process in a job.
func groupOfLeftover(id int) (processGroup, error) {
	process, err := syscall.OpenProcess(processSetQuota|syscall.PROCESS_TERMINATE, false, uint32(id))
	if err != nil {
		return processGroup{}, fmt.Errorf("open the process %d: %w", id, err)
	}
	defer func() { _ = syscall.CloseHandle(process) }()
	return newJob(id, uintptr(process))
}

func newJob(id int, process uintptr) (processGroup, error) {
	job, _, err := createJobObject.Call(0, 0)
	if job == 0 {
		return processGroup{}, fmt.Errorf("process %d: no job object for it: %w", id, err)
	}
	group := processGroup{job: syscall.Handle(job)}
	if err := group.endWithStarter(); err != nil {
		group.close()
		return processGroup{}, fmt.Errorf("process %d: %w", id, err)
	}
	if assigned, _, err := assignProcessToJobObject.Call(job, process); assigned == 0 {
		group.close()
		return processGroup{}, fmt.Errorf("process %d: not accepted in a job object: %w", id, err)
	}
	return group, nil
}

// endWithStarter makes the system end all processes of the job when its last handle
// closes, thus also after a crash of this process.
func (g processGroup) endWithStarter() error {
	limits := jobLimits{limitFlags: jobLimitKillOnJobClose}
	ok, _, err := setInformationJobObject.Call(uintptr(g.job), jobExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), unsafe.Sizeof(limits))
	if ok == 0 {
		return fmt.Errorf("limits of its job object: %w", err)
	}
	return nil
}

// orphansOf finds nothing: the system ends the children of a run with its job.
func orphansOf(int) (processGroup, bool) { return processGroup{}, false }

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
