// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"strings"
	"testing"
	"time"

	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/picture"
)

const badCheckMeshLog = "Mesh stats\n    cells:            23124\n" +
	"    Mesh non-orthogonality Max: 100.8241387 average: 7.087624667\n" +
	" ***Number of non-orthogonality errors: 1.\n" +
	"    Max skewness = 2.545581599 OK.\n" +
	"Failed 1 mesh checks.\nEnd\n"

func TestMeshHidesTheResult(t *testing.T) {
	solvedPressure(t, func(b solverBench) {
		b.expectResult(true)
		b.press(panels.CommandShowMesh)
		b.expectResult(false)
		if g, shown := b.desk.Graphics(picture.MeshClient); !shown || len(g.Nodes) == 0 {
			t.Fatalf("got mesh graphics %+v (shown=%v), want visible mesh", g, shown)
		}
		b.expectControl("hideMesh", true)
		// Showing results hides the mesh again.
		b.press(panels.CommandShow)
		b.expectResult(true)
		if _, shown := b.desk.Graphics(picture.MeshClient); shown {
			t.Error("flow.mesh stayed visible after Flow.ShowPressure")
		}
		// Hiding mesh removes flow.mesh cleanly.
		b.press(panels.CommandShowMesh)
		b.press(panels.CommandHideMesh)
		if _, shown := b.desk.Graphics(picture.MeshClient); shown {
			t.Error("flow.mesh stayed visible after Flow.HideMesh")
		}
		b.expectQuietLog()
	})
}

func TestRefusedMeshPromptPermitsAndMarksBadMesh(t *testing.T) {
	solving(t, func(b solverBench) {
		b.change("checkMesh", func(s *flowtest.Script) { s.Log = badCheckMeshLog })
		b.press(panels.CommandSolve)
		b.expectOutcome("Failed")
		b.expectResult(false)
		b.expectControl("runRefusedMesh", true)

		// Cancel leaves RefusedMesh empty and starts no solve.
		b.press(panels.CommandRunRefusedMesh)
		id := "flow.refusedMesh/1/S1"
		prompt, open := b.desk.Prompt(id)
		if !open {
			t.Fatalf("expected prompt %q to be open", id)
		}
		if !strings.Contains(prompt.Message, "non-orthogonality errors") {
			t.Errorf("prompt message %q does not include failed checks", prompt.Message)
		}
		b.desk.AnswerPrompt(id, "Cancel")
		b.rest()
		if got := b.book().Entries[0].Study.Mesh.RefusedMesh; got != "" {
			t.Fatalf("Cancel wrote RefusedMesh=%q", got)
		}

		// Yes writes Run.MeshKey into study.Mesh.RefusedMesh, runs, and legend says "bad mesh".
		b.press(panels.CommandRunRefusedMesh)
		if _, open := b.desk.Prompt(id); !open {
			t.Fatalf("expected prompt %q to reopen", id)
		}
		b.desk.AnswerPrompt(id, "Yes")
		b.rest()
		b.expectOutcome("Complete")
		if key := b.book().Entries[0].Study.Mesh.RefusedMesh; key == "" || key != b.savedRun().MeshKey {
			t.Fatalf("got RefusedMesh=%q vs MeshKey=%q", key, b.savedRun().MeshKey)
		}
		b.pause(time.Second)
		b.expectTitle("Pressure, Pipe, bad mesh")
		b.expectQuietLog()
	})
}

func TestMeshViewOnSectionAndErrors(t *testing.T) {
	solving(t, func(b solverBench) {
		b.press(panels.CommandShowMesh)
		b.expectStatus("no mesh yet")
		b.press(panels.CommandRunRefusedMesh)
		b.expectStatus("no refused mesh")

		b.press(panels.CommandSolve)
		b.expectResult(true)
		b.press(panels.CommandAddSection)
		b.press(panels.CommandShowMesh)
		b.expectResult(false)
		if g, shown := b.desk.Graphics(picture.MeshClient); !shown || len(g.Nodes) == 0 {
			t.Fatalf("section mesh view not shown: %+v", g)
		}
		if handles := b.desk.Handles("flow.section"); len(handles) != 0 {
			t.Errorf("section handle %+v stayed visible during ShowMesh", handles)
		}
		b.press(panels.CommandFinish)
		if _, shown := b.desk.Graphics(picture.MeshClient); shown {
			t.Error("flow.mesh stayed visible after Flow.Finish")
		}
		b.expectQuietLog()
	})
}
