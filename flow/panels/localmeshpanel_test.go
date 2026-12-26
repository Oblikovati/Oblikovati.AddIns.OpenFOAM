// SPDX-License-Identifier: GPL-3.0-or-later

package panels_test

import (
	"strings"
	"testing"

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
)

func TestLayerGrowthEditInPanel(t *testing.T) {
	s := readyStudy()
	s.EstimatedMemoryBytes = 480_000_000
	s.BackgroundCellM = 0.010 / 6
	s.Entry.Study.Mesh.LocalSizes = []study.LocalMeshSize{
		{ID: "M1", Name: "Local size 1", Patches: []study.PatchID{"F0001"}, Level: 2},
	}
	if !panels.IsTyped("layerGrowth") {
		t.Fatal("layerGrowth is not marked as typed")
	}
	changed := applied(t, s.Entry, "layerGrowth", "1.35")
	if changed.Study.Mesh.LayerGrowth != 1.35 {
		t.Fatalf("got LayerGrowth = %g, want 1.35", changed.Study.Mesh.LayerGrowth)
	}
	if _, err := panels.Apply(panels.Edit{Control: "layerGrowth", Text: "1,3"}, s.Entry, twoBodies); err == nil {
		t.Error("expected comma decimal to be rejected for layerGrowth")
	}
	// Editing local mesh level via inspector dropdown.
	leveled := applied(t, s.Entry, panels.LocalMeshLevelControl("M1"), "3")
	if leveled.Study.Mesh.LocalSizes[0].Level != 3 {
		t.Fatalf("got local level = %d, want 3", leveled.Study.Mesh.LocalSizes[0].Level)
	}
	// Inspector renders layerGrowth, Memory readout, local size cell size in mm, and Add local size button.
	v := viewOf(s)
	v.Row = panels.MeshSizeRow(s.Entry.Study.ID, "M1")
	controls := panels.Inspector(v).Controls
	if got := controlOf(t, controls, "layerGrowth").Value; got != "1.2" {
		t.Errorf("layerGrowth value = %q, want \"1.2\"", got)
	}
	if got := controlOf(t, controls, "estimateMemory").Text; got != "~480 MB" {
		t.Errorf("estimateMemory = %q, want \"~480 MB\"", got)
	}
	if got := controlOf(t, controls, "localMesh.size.M1").Text; !strings.Contains(got, "0.417 mm") {
		t.Errorf("localMesh.size.M1 = %q, want \"0.417 mm\"", got)
	}
	if got := controlOf(t, controls, "addLocalMesh").CommandID; got != panels.CommandAddLocalMesh {
		t.Errorf("addLocalMesh command = %q, want %q", got, panels.CommandAddLocalMesh)
	}
	if got := controlOf(t, controls, "removeLocalMesh.M1").CommandID; got != panels.CommandRemoveLocalMesh {
		t.Errorf("removeLocalMesh.M1 command = %q, want %q", got, panels.CommandRemoveLocalMesh)
	}
	// Task panel shows live resulting cell size in mm.
	draft := panels.NewLocalMeshDraft(1, 0.010/6)
	draft.Faces = []string{"face 1"}
	draft = panels.EditLocalMeshDraft(draft, panels.ControlLocalMeshLevel, "3")
	draft.Problem = panels.LocalMeshProblem(draft)
	panel := panels.LocalMeshPanel(draft)
	if panel.OKDisabled {
		t.Errorf("expected OK enabled for valid draft, problem=%q", draft.Problem)
	}
	if got := controlOf(t, panel.Controls, "cellSize").Text; !strings.Contains(got, "0.208 mm") {
		t.Errorf("task panel cellSize = %q, want \"0.208 mm\"", got)
	}
}
