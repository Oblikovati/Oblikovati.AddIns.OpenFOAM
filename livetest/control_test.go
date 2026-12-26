// SPDX-License-Identifier: GPL-3.0-or-later

//go:build live && linux

package livetest

import (
	"strings"
	"testing"
	"time"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

const (
	// massFlowSlowKgS gives a mean speed of 2 mm/s in the 10 mm water pipe.
	massFlowSlowKgS = "0.000156797"
	boreLocalLevel  = 2
	wheelUpButton   = MouseButton(4)
)

func TestControlWorkflowEndToEnd(t *testing.T) {
	d := Open(t)
	d.setupMassFlowControlStudy()
	d.editGrowthAndAddLocalSize()
	d.togglePreviewAndCheckInsidePoint()
	d.solveStopAndContinueToComplete()
	d.verifyQueueOrdering()
	d.expectNoContainer()
}

func (d *Desktop) setupMassFlowControlStudy() {
	d.t.Helper()
	entry := d.waterStudy(d.Pipe(10, 16, 100))
	entry.Study.Name = "Control study"
	d.store(entry)
	d.openInView()
	d.setValue("kind:in", "Inlet, mass flow")
	d.setValue("unit:in", "kg/s")
	d.setValue("value:in", massFlowSlowKgS)
	d.WaitFor("saved mass flow inlet and memory estimate", answerLimit, func() bool {
		c := d.book().Entries[0].Study.Conditions[0]
		mem, shown := d.control("estimateMemory")
		return c.Kind == study.ConditionMassFlowInlet && c.Value.Unit == "kg/s" && c.Value.Value > 0 && shown && strings.HasPrefix(mem.Text, "~")
	})
}

func (d *Desktop) editGrowthAndAddLocalSize() {
	d.t.Helper()
	beforeMem, _ := d.control("estimateMemory")
	d.setValue("layerGrowth", "1.15")
	d.WaitFor("the saved layer growth 1.15", answerLimit, func() bool {
		return d.book().Entries[0].Study.Mesh.LayerGrowth == 1.15
	})
	d.addBoreLocalMeshSize()
	d.WaitFor("the updated memory estimate after local refinement", answerLimit, func() bool {
		after, shown := d.control("estimateMemory")
		return shown && strings.HasPrefix(after.Text, "~") && after.Text != beforeMem.Text
	})
	afterMem, _ := d.control("estimateMemory")
	d.t.Logf("memory estimate updated from %q to %q", beforeMem.Text, afterMem.Text)
}

func (d *Desktop) addBoreLocalMeshSize() {
	d.t.Helper()
	d.execute(panels.CommandAddLocalMesh)
	d.look(types.Point{X: -4, Y: 0.1, Z: 0}, types.Point{X: 5, Y: 0.5, Z: 0})
	time.Sleep(viewPause)
	d.Click(720, 450)
	time.Sleep(viewPause)
	d.Mouse(1105, 268, LeftButton) // OK on the 3-row local mesh task panel
	d.WaitFor("the local mesh size in the study", answerLimit, func() bool {
		sizes := d.book().Entries[0].Study.Mesh.LocalSizes
		return len(sizes) == 1 && sizes[0].Level == boreLocalLevel
	})
}

func (d *Desktop) togglePreviewAndCheckInsidePoint() {
	d.t.Helper()
	d.execute(panels.CommandPreviewDomain)
	d.WaitFor("the domain preview graphics and inside point", answerLimit, func() bool {
		x, shown := d.control(panels.ControlInsideX)
		return d.hasGraphics(picture.PreviewClient) && shown && x.Value != ""
	})
	d.execute(panels.CommandHidePreview)
	d.WaitFor("the hidden domain preview", answerLimit, func() bool {
		return !d.hasGraphics(picture.PreviewClient) && d.inspectorHas("previewDomain")
	})
}

func (d *Desktop) solveStopAndContinueToComplete() {
	d.t.Helper()
	d.setValue("iterations", "30")
	d.WaitFor("saved iterations 30", answerLimit, func() bool {
		return d.book().Entries[0].Study.Stop.MaxIterations == 30
	})
	d.press(panels.CommandSolve)
	d.WaitFor("Not converged outcome with Continue button", solveLimit, func() bool {
		return d.badge(panels.StudyRow("SLIVE")) == "Not converged" && d.inspectorHas("continue")
	})
	d.setValue("velocityRelaxation", "0.7")
	d.setValue("iterations", "200")
	d.WaitFor("saved relaxation 0.7 and iterations 200", answerLimit, func() bool {
		stop := d.book().Entries[0].Study.Stop
		return stop.VelocityRelaxation == 0.7 && stop.MaxIterations == 200
	})
	d.clickContinueAndVerify()
}

func (d *Desktop) clickContinueAndVerify() {
	d.t.Helper()
	d.execute(panels.CommandContinue)
	d.waitForPressure("Pressure, Control study")
	d.expectCompleteRun()
	d.expectDrop(solverDropPa)
	d.look(types.Point{X: -3, Y: 9, Z: 21}, types.Point{X: 5.5})
	time.Sleep(viewPause)
	d.Picture("continue-complete")
}

func (d *Desktop) verifyQueueOrdering() {
	d.t.Helper()
	pipe := d.Pipe(10, 16, 100)
	sRun := d.queueStudy(pipe, "SRUN", "Run 1", 100000, 1e-14)
	sWaitA := d.queueStudy(pipe, "SWAITA", "Wait A", 30, 1e-4)
	sWaitB := d.queueStudy(pipe, "SWAITB", "Wait B", 30, 1e-4)
	d.store(sRun, sWaitA, sWaitB)
	d.openFlow()
	d.waitForProgram()
	d.enqueueThreeStudies()
	d.reorderAndCleanQueue()
}

func (d *Desktop) queueStudy(pipe wire.BodyInfo, id, name string, iters int, target float64) studybook.Entry {
	d.t.Helper()
	e := d.waterStudy(pipe)
	e.Study.ID, e.Study.Name = id, name
	e.Study.Stop.MaxIterations, e.Study.Stop.ResidualTarget = iters, target
	return e
}

func (d *Desktop) enqueueThreeStudies() {
	d.t.Helper()
	d.press(panels.CommandSolve)
	d.waitForRows(5)
	d.selectStudyRow("SWAITA")
	d.execute(panels.CommandSolve)
	d.WaitFor("SWAITA waiting in queue", answerLimit, func() bool { return d.badge(panels.StudyRow("SWAITA")) == "Waiting" })
	d.selectStudyRow("SWAITB")
	d.execute(panels.CommandSolve)
	d.WaitFor("SWAITB waiting in queue", answerLimit, func() bool { return d.badge(panels.StudyRow("SWAITB")) == "Waiting" })
	d.waitForMonitorQueue("Waiting: 1. Wait A, 2. Wait B")
}

func (d *Desktop) reorderAndCleanQueue() {
	d.t.Helper()
	d.Mouse(1185, 269, LeftButton) // Move up button for Wait B
	d.waitForMonitorQueue("Waiting: 1. Wait B, 2. Wait A")
	d.WaitFor("Wait B at position 1", answerLimit, func() bool {
		c, shown := d.control("state")
		return shown && strings.Contains(c.Text, "Position 1 of 2")
	})
	d.look(types.Point{X: -3, Y: 9, Z: 21}, types.Point{X: 5.5})
	time.Sleep(viewPause)
	d.Picture("queue-ordered")
	d.cancelQueueAndStopRun()
}

func (d *Desktop) cancelQueueAndStopRun() {
	d.t.Helper()
	d.execute(panels.CommandCancelQueued)
	d.WaitFor("SWAITB removed from queue", answerLimit, func() bool { return d.badge(panels.StudyRow("SWAITB")) == "Ready" })
	d.selectStudyRow("SWAITA")
	d.execute(panels.CommandCancelQueued)
	d.WaitFor("SWAITA removed from queue", answerLimit, func() bool { return d.badge(panels.StudyRow("SWAITA")) == "Ready" })
	d.selectStudyRow("SRUN")
	d.execute(panels.CommandStop)
	d.WaitFor("SRUN stopped", stopLimit, func() bool { return d.badge(panels.StudyRow("SRUN")) == "Stopped" })
	if run := d.book().Entries[0].Run; run == nil || run.Outcome != pipeline.Stopped {
		d.t.Errorf("got SRUN run %+v, want Stopped", run)
	}
}

func (d *Desktop) waitForMonitorQueue(want string) {
	d.t.Helper()
	d.WaitFor("monitor queue text "+want, answerLimit, func() bool {
		for _, w := range d.windows() {
			if c, ok := findControl(w.Controls, "waitingQueue"); w.ID == panels.MonitorWindow && ok {
				return c.Text == want
			}
		}
		return false
	})
}

func (d *Desktop) selectStudyRow(studyID string) {
	d.t.Helper()
	if id, _ := panels.ParseRow(d.selectedRow()); id == studyID {
		return
	}
	d.scrollTree(wheelUpButton, 12)
	for scroll := range 5 {
		if d.clickStudyInTree(studyID) {
			return
		}
		if scroll < 4 {
			d.scrollTree(WheelDown, 6)
		}
	}
	d.t.Fatalf("could not select study %q in tree (last selected %q)", studyID, d.selectedRow())
}

func (d *Desktop) clickStudyInTree(studyID string) bool {
	for y := 220; y <= 575; y += 22 {
		d.Mouse(120, y, LeftButton)
		if id, _ := panels.ParseRow(d.selectedRow()); id == studyID {
			return true
		}
	}
	return false
}

func (d *Desktop) scrollTree(button MouseButton, ticks int) {
	for range ticks {
		d.Mouse(120, 400, button)
	}
}
