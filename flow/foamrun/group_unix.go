// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix

package foamrun

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// processGroup is the session of a started program. A session is necessary,
// because Open MPI puts each rank in a process group of its own, and the ranks go
// on when only mpirun is killed. On systems without /proc (macOS) only the first
// group of the session is known.
type processGroup struct{ id int }

// isolate makes the program the leader of a new session and a new group.
func isolate(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

func groupOf(started *os.Process) (processGroup, error) {
	return processGroup{id: started.Pid}, nil
}

func groupOfLeftover(id int) (processGroup, error) { return processGroup{id: id}, nil }

// askToEnd sends the end signal to the first group and reports whether that is
// possible on this system. mpirun passes the signal to its ranks.
func (g processGroup) askToEnd() (bool, error) {
	if err := syscall.Kill(-g.id, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
		return false, err
	}
	return true, nil
}

// kill gives no error, because only isEmpty shows whether it had an effect.
func (g processGroup) kill() {
	_ = syscall.Kill(-g.id, syscall.SIGKILL)
	for _, pid := range g.members() {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
}

func (g processGroup) isEmpty() bool {
	if _, err := os.Stat("/proc/self/stat"); err != nil {
		return syscall.Kill(-g.id, 0) != nil
	}
	return len(g.members()) == 0
}

func (g processGroup) close() {}

// orphansOf finds the rest of a session whose first process ended. The system does
// not use the ID of a session again while a process is in it.
func orphansOf(id int) (processGroup, bool) {
	group := processGroup{id: id}
	return group, !group.isEmpty()
}

// String names the processes for an error message.
func (g processGroup) String() string {
	return fmt.Sprintf("session %d with the processes %v", g.id, g.members())
}

// members lists the processes of the session that have not ended.
func (g processGroup) members() []int {
	var found []int
	files, _ := filepath.Glob("/proc/[0-9]*/stat")
	for _, file := range files {
		// A process that ended since the listing has no file.
		text, err := os.ReadFile(file)
		if err != nil || !runsInSession(string(text), g.id) {
			continue
		}
		if pid, err := strconv.Atoi(filepath.Base(filepath.Dir(file))); err == nil {
			found = append(found, pid)
		}
	}
	return found
}

// runsInSession reads "pid (name) state parent group session ...", where the name
// can have spaces and parentheses. A zombie has ended: it only waits until its
// parent reads the exit code, and in a container without init that never occurs.
func runsInSession(stat string, session int) bool {
	fields := strings.Fields(stat[strings.LastIndex(stat, ")")+1:])
	return len(fields) > 3 && fields[0] != "Z" && fields[0] != "X" && fields[3] == strconv.Itoa(session)
}
