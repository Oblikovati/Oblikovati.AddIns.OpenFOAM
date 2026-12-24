// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux

package foamrun_test

import (
	"os/exec"
	"syscall"
	"testing"
	"time"

	"oblikovati.org/flow/flow/foamrun"
)

func init() {
	childModes["scatter"] = func(folder string) {
		startGrandchild(folder, func(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} })
		ignoreChild(folder)
	}
}

// Open MPI puts each rank in a group of its own, and the ranks go on when mpirun
// is killed (measured with Open MPI of the image opencfd/openfoam-default:latest).
func TestStopEndsAGrandchildInAnotherGroup(t *testing.T) {
	folder := t.TempDir()
	spec := foamrun.ProcessSpec{Argv: childCommand(t, "scatter", folder), Dir: folder}
	exit, _, err := runAndCancel(t, folder, spec, foamrun.StopLadder{KillAfter: 50 * time.Millisecond})
	if err != nil || exit.StoppedBy != "kill" {
		t.Fatalf("got %+v, %v, want a kill", exit, err)
	}
	if id := grandchildID(t, folder); processExists(id) {
		t.Fatalf("the grandchild %d runs after the stop", id)
	}
}
