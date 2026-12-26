// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Without the end of the wait, a run would stay in the monitor and its shutdown would never end.
func TestPanicInTheWaitEndsTheRun(t *testing.T) {
	p := &program{cmd: exec.Command("simpleFoam"), exited: make(chan struct{}), killLimit: time.Second}
	p.watch(func() error { panic("study Secret Pump") })
	select {
	case <-p.exited:
	case <-time.After(10 * time.Second):
		t.Fatal("the wait for the program did not end")
	}
	stoppedBy, err := runner{}.await(context.Background(), p, ProcessSpec{}, StopLadder{})
	if stoppedBy != "" || err != nil || p.exitCode() != -1 {
		t.Errorf("got the stop %q, the error %v, and the code %d, want an end without a success", stoppedBy, err, p.exitCode())
	}
	if fault := p.waitFault(); fault == nil || !strings.Contains(fault.Error(), "panic") || strings.Contains(fault.Error(), "Secret") {
		t.Errorf("got the error %v, want the panic without the text of the user", fault)
	}
}
