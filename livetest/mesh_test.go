// SPDX-License-Identifier: GPL-3.0-or-later

//go:build live && linux

package livetest

import (
	"testing"
	"time"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
)

func hasControl(controls []wire.PanelControlSpec, id string) bool {
	for _, c := range controls {
		if c.ID == id || hasControl(c.Children, id) {
			return true
		}
	}
	return false
}

func (d *Desktop) inspectorHas(id string) bool {
	for _, w := range d.windows() {
		if w.ID == panels.InspectorWindow {
			return hasControl(w.Controls, id)
		}
	}
	return false
}

func TestShowTheMesh(t *testing.T) {
	d := Open(t)
	entry := d.waterStudy(d.Pipe(10, 16, 100))
	entry.Study.Name = "Water at 2 mm/s"
	entry.Study.Conditions[0].Value = study.Quantity{Value: 0.00942478, Unit: "l/min"}
	d.store(entry)
	d.solveInView("Pressure, Water at 2 mm/s")

	saved := d.book().Entries[0].Run
	if saved == nil || saved.Mesh.Cells == 0 || !saved.Mesh.OK {
		t.Fatalf("expected mesh report in saved run, got %+v", saved)
	}
	t.Logf("mesh report: cells=%d maxNonOrtho=%.2f meanNonOrtho=%.2f maxSkew=%.2f layers=%d",
		saved.Mesh.Cells, saved.Mesh.MaxNonOrthogonalityDeg, saved.Mesh.MeanNonOrthogonalityDeg,
		saved.Mesh.MaxSkewness, len(saved.Mesh.Layers))
	if !d.inspectorHas("mesh.cells") || !d.inspectorHas("mesh.maxNonOrtho") {
		t.Errorf("inspector missing mesh quality controls")
	}

	// Show the mesh: hides the result legend and draws the mesh edges.
	d.execute(panels.CommandShowMesh)
	d.waitForNoPressure()
	d.WaitFor("the mesh view in the desktop", solveLimit, func() bool {
		return d.inspectorHas("hideMesh") && !d.inspectorHas("meshComes")
	})
	d.look(types.Point{X: 2, Y: 4, Z: 14}, types.Point{X: 5, Y: 0, Z: 0})
	time.Sleep(viewPause)
	d.Picture("mesh")

	// Hide the mesh and confirm clean state.
	d.execute(panels.CommandHideMesh)
	d.WaitFor("the hidden mesh", answerLimit, func() bool {
		return d.inspectorHas("showMesh")
	})
	d.expectNoContainer()
}
