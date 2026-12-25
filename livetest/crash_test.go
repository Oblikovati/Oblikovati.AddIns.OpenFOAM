// SPDX-License-Identifier: GPL-3.0-or-later

//go:build live && linux

package livetest

import (
	"os/exec"
	"slices"
	"testing"
	"time"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/panels"
)

// orphanTime is long enough to see that nothing ends the solver of a desktop that crashed.
const orphanTime = 15 * time.Second

// A crash of the desktop leaves the solver, and the next run of the study must end it.
func TestSolveAfterACrash(t *testing.T) {
	d := Open(t)
	left := d.openAfterACrash()
	d.Picture("again")
	if !d.anyRuns(left) {
		t.Fatalf("the containers %q ended before the next run, want the solver that it must end", left)
	}
	solved := time.Now()
	d.press(panels.CommandSolve)
	d.WaitFor("the end of the program from before the crash", stopLimit, func() bool { return !d.anyRuns(left) })
	t.Logf("%v after Solve, no program from before the crash runs", time.Since(solved))
	d.waitForPressure("Pressure, Water at 0.1 l/min")
	d.expectCompleteRun()
	d.expectNoContainer()
	d.Picture("solved")
}

// openAfterACrash ends the desktop during a solve and opens the part in a new one. It gives the
// containers that the crash left.
func (d *Desktop) openAfterACrash() []string {
	d.t.Helper()
	saved := d.savedDuringASolve()
	d.Kill()
	time.Sleep(orphanTime)
	left := d.containers()
	if len(left) == 0 {
		d.t.Fatalf("got no container %v after the kill, want the solver that the next run must end", orphanTime)
	}
	d.t.Logf("%v after the kill, the containers %q run", orphanTime, left)
	d.Start()
	_, err := d.Client().Documents().Open(wire.OpenDocumentArgs{FullDocumentName: saved, Visible: true})
	d.check("open the document", err)
	d.store(d.waterStudy(d.onlyBody())) // the same study with a usual end
	d.openFlow()
	d.waitForProgram()
	return left
}

// savedDuringASolve gives the file of a part whose solver runs now and does not end soon. No
// container stays after the test, also when the test fails between a crash and the next run.
func (d *Desktop) savedDuringASolve() string {
	d.t.Helper()
	d.t.Cleanup(d.removeContainers)
	d.slowPipe()
	saved, err := d.Client().Documents().SaveAs(d.activeDocument(), d.path("pipe.opd"))
	d.check("save the document", err)
	d.press(panels.CommandSolve)
	d.waitForRows(5)
	d.waitForContainer()
	return saved.FullDocumentName
}

// The host deactivates its add-ins when a person closes the window, so the solver ends with it.
func TestClosedWindowLeavesNoSolver(t *testing.T) {
	d := Open(t)
	d.savedDuringASolve() // a changed document would ask before the end
	closed := time.Now()
	d.Mouse(1417, 16, LeftButton) // the button that closes the window
	select {
	case <-d.ended:
	case <-time.After(stopLimit):
		d.Picture("question")
		t.Fatalf("the window did not close in %v", stopLimit)
	}
	t.Logf("the desktop ended %v after the click", time.Since(closed))
	d.Kill() // only the messages of the desktop
	if left := d.containers(); len(left) != 0 {
		t.Errorf("the containers %q run after the end of the desktop, want none", left)
	}
}

func (d *Desktop) anyRuns(before []string) bool {
	now := d.containers()
	return slices.ContainsFunc(before, func(id string) bool { return slices.Contains(now, id) })
}

func (d *Desktop) removeContainers() {
	for _, id := range d.containers() {
		if output, err := exec.Command("docker", "rm", "-f", id).CombinedOutput(); err != nil {
			d.t.Errorf("remove the container %s: %v: %s", id, err, output)
		}
	}
}
