// SPDX-License-Identifier: GPL-3.0-or-later

package foamrun

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestStopReportsAProcessThatStays uses a session that does not exist, so that
// the kill has no effect, as for a process that waits for a broken disk.
func TestStopReportsAProcessThatStays(t *testing.T) {
	t.Setenv("FLOW_CHILD", "obey")
	p, err := startProgram(exec.Command(os.Args[0], t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	session := p.group
	p.group, p.killLimit = processGroup{id: 1 << 30}, 100*time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	exit, err := runner{}.supervise(ctx, p, ProcessSpec{}, StopLadder{})
	if exit != (Exit{Code: -1, StoppedBy: "kill"}) || !errors.Is(err, ErrStillRuns) || !strings.Contains(err.Error(), strconv.Itoa(session.id)) {
		t.Errorf("got %+v, %v, want ErrStillRuns with the process %d", exit, err, session.id)
	}
	p.group, p.killLimit = session, leftoverLimit
	if err := p.end(); err != nil {
		t.Fatal(err)
	}
}
