// SPDX-License-Identifier: GPL-3.0-or-later

package panels_test

import (
	"strings"
	"testing"

	"oblikovati.org/flow/flow/foamlog"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/studybook"
)

func TestMeshPanelShowsQualityAndOmitsMissingNumbers(t *testing.T) {
	s := solvedPipe(pipeline.Complete)
	s.Entry.Run.Mesh = foamlog.MeshReport{
		OK:                      true,
		Cells:                   23124,
		MaxNonOrthogonalityDeg:  48.9214,
		MeanNonOrthogonalityDeg: 7.0759,
		MaxSkewness:             2.54558,
		Layers:                  []foamlog.LayerRow{{Patch: "F0001", Faces: 3720, Requested: 3, Obtained: 2.9, ThicknessPercent: 95}},
	}
	controls := panels.Inspector(viewOf(s)).Controls
	for id, want := range map[string]string{
		"mesh.cells":        "23 124",
		"mesh.maxNonOrtho":  "48.9°",
		"mesh.meanNonOrtho": "7.08°",
		"mesh.maxSkew":      "2.55",
	} {
		if got := controlOf(t, controls, id).Text; got != want {
			t.Errorf("%s: got %q, want %q", id, got, want)
		}
	}
	if layer := controlOf(t, controls, "mesh.layer.F0001"); !strings.Contains(layer.Text, "2.9") || !strings.Contains(layer.Text, "95%") {
		t.Errorf("layer text = %q, want obtained layers and thickness %%", layer.Text)
	}
	if controlOf(t, controls, "showMesh").Text != "Show mesh" {
		t.Errorf("got button %q, want Show mesh", controlOf(t, controls, "showMesh").Text)
	}

	// Older run without quality numbers omits those rows.
	older := solvedPipe(pipeline.Complete)
	older.Entry.Run.Mesh = foamlog.MeshReport{OK: true, Cells: 1000}
	olderControls := panels.Inspector(viewOf(older)).Controls
	for _, id := range []string{"mesh.maxNonOrtho", "mesh.meanNonOrtho", "mesh.maxSkew", "mesh.severeFaces"} {
		if findControl(olderControls, id) != nil {
			t.Errorf("older run unexpectedly showed %q", id)
		}
	}
}

func TestRefusedMeshPanelShowsBadFacesAndPermitButton(t *testing.T) {
	s := withRun(pipeline.Failed, studybook.Fresh)
	s.Entry.Run.MeshKey = "2606:abcd"
	s.Entry.Run.Mesh = foamlog.MeshReport{
		OK:                     false,
		Cells:                  23124,
		MaxNonOrthogonalityDeg: 100.824,
		SevereFaces:            2,
		FailedChecks:           []string{"***Number of non-orthogonality errors: 1."},
	}
	v := viewOf(s)
	controls := panels.Inspector(v).Controls
	if got := controlOf(t, controls, "showMesh").Text; got != "Show bad faces" {
		t.Errorf("got %q, want Show bad faces", got)
	}
	if got := controlOf(t, controls, "runRefusedMesh").CommandID; got != panels.CommandRunRefusedMesh {
		t.Errorf("got command %q, want %q", got, panels.CommandRunRefusedMesh)
	}
	if got := controlOf(t, controls, "mesh.failedChecks").Text; !strings.Contains(got, "non-orthogonality errors") {
		t.Errorf("failedChecks text = %q", got)
	}

	// When partial mesh is shown, the panel says "part of the mesh" and offers Hide mesh.
	v.Mesh, v.MeshPartial = panels.MeshShown, true
	shownControls := panels.Inspector(v).Controls
	if got := controlOf(t, shownControls, "hideMesh").CommandID; got != panels.CommandHideMesh {
		t.Errorf("got hideMesh command %q, want %q", got, panels.CommandHideMesh)
	}
	if got := controlOf(t, shownControls, "meshPartial").Text; !strings.Contains(got, "part of the mesh") {
		t.Errorf("meshPartial text = %q, want \"part of the mesh\"", got)
	}
}
