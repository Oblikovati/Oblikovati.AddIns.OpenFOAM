// SPDX-License-Identifier: GPL-3.0-or-later

//go:build live && linux

package livetest

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"oblikovati.org/api/types"

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/studybook"
)

const (
	searchLimit = 2 * time.Minute // each container image needs its own look
	solveLimit  = 5 * time.Minute
	stopLimit   = time.Minute
)

// slowPipe has a target that the solver never gets to, so its run goes on until a stop.
func (d *Desktop) slowPipe() {
	d.t.Helper()
	entry := d.waterStudy(d.Pipe(10, 16, 100))
	entry.Study.Stop.MaxIterations, entry.Study.Stop.ResidualTarget = 100000, 1e-14
	d.store(entry)
	d.openFlow()
	d.waitForProgram()
}

// waitForProgram ends when the study is ready, which needs the sizes of the part and OpenFOAM.
// It then selects the installation of FLOW_RUNTIME.
func (d *Desktop) waitForProgram() {
	d.t.Helper()
	label := os.Getenv("FLOW_RUNTIME")
	if label == "" {
		d.t.Fatal("FLOW_RUNTIME is empty, expected the label of an installation, for example docker 2606 opencfd/openfoam-run:2606")
	}
	d.WaitFor("a study that is ready", searchLimit, func() bool {
		state, shown := d.control("state")
		return shown && state.Title == "Ready" && d.badge("runtime") == "Ready"
	})
	d.setValue(panels.ControlRuntime, label)
	d.waitForValue(panels.ControlRuntime, label)
}

// press clicks the second button in the header of the inspector, which is Solve or Stop.
func (d *Desktop) press(command string) {
	d.t.Helper()
	d.WaitFor("the button of "+command, answerLimit, func() bool {
		for _, w := range d.windows() {
			if w.ID == panels.InspectorWindow {
				return slices.Contains(w.HeaderCommandIDs, command)
			}
		}
		return false
	})
	time.Sleep(inputPause) // the window draws the button in its next frame
	d.Mouse(1253, 189, LeftButton)
}

// waitForRows waits for a curve with some points in the monitor.
func (d *Desktop) waitForRows(points int) {
	d.t.Helper()
	d.WaitFor("the residuals in the monitor", solveLimit, func() bool {
		for _, w := range d.windows() {
			plot, shown := findControl(w.Controls, "residuals")
			if w.ID == panels.MonitorWindow && shown && plot.Plot != nil && len(plot.Plot.Series) != 0 {
				return len(plot.Plot.Series[0].X) >= points
			}
		}
		return false
	})
}

func (d *Desktop) lastRun() studybook.RunSummary {
	d.t.Helper()
	run := d.book().Entries[0].Run
	if run == nil {
		d.t.Fatal("the study in the document has no run, expected its result")
	}
	return *run
}

// containers gives the containers that use a folder of this desktop. Other programs on the
// computer have containers of their own.
func (d *Desktop) containers() []string {
	d.t.Helper()
	output, err := exec.Command("docker", "ps", "--all", "--quiet", "--no-trunc").Output()
	d.check("list the containers", err)
	return slices.DeleteFunc(strings.Fields(string(output)), func(id string) bool {
		mounts, err := exec.Command("docker", "inspect", "--format", "{{json .Mounts}}", id).Output()
		return err != nil || !strings.Contains(string(mounts), d.folder) // an error: it ended a moment ago
	})
}

func (d *Desktop) waitForContainer() {
	d.t.Helper()
	d.WaitFor("a container of the run", solveLimit, func() bool { return len(d.containers()) != 0 })
}

func (d *Desktop) expectNoContainer() {
	d.t.Helper()
	if left := d.containers(); len(left) != 0 {
		d.t.Errorf("the containers %q stay, want none", left)
	}
}

func TestSolveAPipe(t *testing.T) {
	d := Open(t)
	d.pipeWithWater()
	d.waitForProgram()
	d.Picture("ready")
	d.press(panels.CommandSolve)
	d.waitForRows(10)
	d.Picture("running")
	d.WaitFor("the end of the run", solveLimit, func() bool { return d.badge(panels.StudyRow("SLIVE")) == "Complete" })
	time.Sleep(time.Second) // the window draws the result
	d.Picture("result")
	values, shown := d.control("values")
	if !shown || values.TableRows[0].Cells[0] != "Pressure drop" || !strings.HasSuffix(values.TableRows[0].Cells[1], " Pa") {
		t.Errorf("got the values %+v, want the pressure drop first", values.TableRows)
	}
	if outcome, _ := d.control("outcome"); outcome.CalloutSeverity != types.CalloutSuccess {
		t.Errorf("got the outcome %+v, want a success", outcome)
	}
	// The document has only the start of the label, because the name of an image can be private.
	if run := d.lastRun(); run.Outcome != pipeline.Complete || !strings.HasPrefix(os.Getenv("FLOW_RUNTIME"), run.RuntimeLabel) {
		t.Errorf("got the run %+v in the document, want a complete one of FLOW_RUNTIME", run)
	}
	d.expectNoContainer()
}

func TestStopARun(t *testing.T) {
	d := Open(t)
	d.slowPipe()
	d.press(panels.CommandSolve)
	d.waitForRows(20)
	d.waitForContainer()
	d.press(panels.CommandStop)
	d.Picture("stopping")
	d.WaitFor("the stopped run", stopLimit, func() bool { return d.badge(panels.StudyRow("SLIVE")) == "Stopped" })
	time.Sleep(time.Second)
	d.Picture("stopped")
	if run := d.lastRun(); run.Outcome != pipeline.Stopped || len(run.Values) == 0 {
		t.Errorf("got the run %+v, want a stopped one with its last values", run)
	}
	d.expectNoContainer()
}

// A document that was never saved cannot come back, so only the study that waits can stop its run.
func TestStopTheRunOfAClosedDocument(t *testing.T) {
	d := Open(t)
	d.slowPipe()
	first := d.activeDocument()
	d.press(panels.CommandSolve)
	d.waitForRows(5)
	next := d.waterStudy(d.Pipe(10, 16, 100))
	next.Study.ID = "SNEXT"
	d.store(next)
	d.WaitFor("the second study", solveLimit, func() bool {
		state, shown := d.control("state")
		return shown && state.Title == "Ready" && d.badge(panels.StudyRow("SNEXT")) != ""
	})
	d.press(panels.CommandSolve)
	d.WaitFor("the waiting study", answerLimit, func() bool { return d.badge(panels.StudyRow("SNEXT")) == "Waiting" })
	if _, shown := d.control("stopOther"); shown {
		t.Error("got the button while the first document is open")
	}
	_, err := d.Client().Documents().Close(first, true)
	d.check("close the first document without a save", err)
	d.WaitFor("the button that stops the other run", answerLimit, func() bool { _, shown := d.control("stopOther"); return shown })
	time.Sleep(inputPause)
	d.Picture("waiting")
	d.Mouse(1210, 270, LeftButton) // the button below the state
	d.WaitFor("the run of the second study", stopLimit, func() bool { return d.badge(panels.StudyRow("SNEXT")) == "Solving" })
	d.Picture("next")
}

func TestDeactivationDuringARun(t *testing.T) {
	d := Open(t)
	d.slowPipe()
	d.press(panels.CommandSolve)
	d.waitForRows(5)
	d.waitForContainer()
	_, err := d.Client().AddIns().Deactivate(addInID)
	d.check("deactivate Flow", err)
	d.expectNoContainer()
	if left := d.surfaces(); len(left) != 0 {
		t.Errorf("%q stay after the deactivation, want nothing", left)
	}
	d.Picture("deactivated")
	_, err = d.Client().AddIns().Activate(addInID)
	d.check("activate Flow again", err)
	d.openFlow()
	d.waitForProgram()
	d.press(panels.CommandSolve)
	d.waitForRows(5)
	d.Picture("second")
}
