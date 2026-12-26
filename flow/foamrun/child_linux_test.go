// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun_test

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// processExists does not count a zombie: it has ended and only waits for a parent
// that reads its exit code. Process 1 of a container frequently never does that.
func processExists(id int) bool {
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", id))
	if err != nil {
		return false
	}
	state := strings.Fields(string(stat[strings.LastIndex(string(stat), ")")+1:]))[0]
	return state != "Z" && state != "X"
}

func TestProcessExistsIsFalseForAZombie(t *testing.T) {
	folder := t.TempDir()
	argv := childCommand(t, "obey", folder)
	command := exec.Command(argv[0], argv[1:]...)
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	awaitMark(folder, "ready")
	if !processExists(command.Process.Pid) {
		t.Error("the child runs, but the result is false")
	}
	mark(folder, "stop", "")
	for end := time.Now().Add(childLife); processExists(command.Process.Pid); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the child ended, but the result is true")
		}
	}
	if err := command.Wait(); err != nil {
		t.Fatal(err)
	}
}
