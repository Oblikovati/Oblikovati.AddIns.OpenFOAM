// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
)

func (b bench) expectLocalMeshPick() {
	b.Helper()
	pick, active := b.desk.Picking()
	if !active || pick.PickID != panels.LocalMeshTaskPanel || !pick.Multi || !slices.Equal(pick.Accepts, []string{"face"}) {
		b.Fatalf("got pick %+v (active=%v), want multi face pick for %q", pick, active, panels.LocalMeshTaskPanel)
	}
}

func (b bench) expectLocalMeshPanelReady() {
	b.Helper()
	panel, open := b.desk.TaskPanel(panels.LocalMeshTaskPanel)
	if !open || panel.OKDisabled {
		b.Fatalf("got panel %+v (open=%v), want open and OK enabled", panel, open)
	}
	if cellCtrl, ok := findControl(panel.Controls, "cellSize"); !ok || !strings.Contains(cellCtrl.Text, "mm") {
		b.Fatalf("got cellSize control %+v (ok=%v), want mm readout", cellCtrl, ok)
	}
}

func TestAddAndRemoveLocalMeshInSession(t *testing.T) {
	marked(t, func(b bench) {
		b.command(panels.CommandAddLocalMesh)
		b.expectLocalMeshPick()
		b.click(bore)
		b.desk.TypeInTaskPanel(panels.LocalMeshTaskPanel, panels.ControlLocalMeshLevel, "3")
		b.flow.Settle()
		b.expectLocalMeshPanelReady()

		b.desk.EndTaskPanel(panels.LocalMeshTaskPanel, true)
		b.flow.Settle()
		ls := b.onlyLocalSize()
		if ls.Level != 3 || !slices.Equal(ls.Patches, []study.PatchID{"F0001"}) {
			t.Fatalf("got local size %+v, want level 3 on F0001", ls)
		}
		rowID := panels.MeshSizeRow("S1", ls.ID)
		if row, ok := b.row(rowID); !ok || !row.Selected {
			t.Fatalf("got row %+v (ok=%v), want selected local mesh row", row, ok)
		}
		b.expectOutline("face:" + bore)

		// Remove via tree menu.
		b.desk.ChooseNodeMenu(panels.TreePane, rowID, panels.MenuRemove)
		b.flow.Settle()
		if got := len(b.onlyStudy().Mesh.LocalSizes); got != 0 {
			t.Fatalf("after remove, got %d local sizes, want 0", got)
		}
	})
}

func (b bench) onlyLocalSize() study.LocalMeshSize {
	b.Helper()
	sizes := b.onlyStudy().Mesh.LocalSizes
	if len(sizes) != 1 {
		b.Fatalf("got %d local sizes, want 1", len(sizes))
	}
	return sizes[0]
}

func TestLocalMeshCancelAndRemoveCommand(t *testing.T) {
	marked(t, func(b bench) {
		b.command(panels.CommandRemoveLocalMesh)
		if !strings.Contains(b.desk.StatusText(), "local mesh size") {
			t.Errorf("got status %q, want message to select a local mesh size", b.desk.StatusText())
		}
		// Cancel leaves study unchanged.
		b.command(panels.CommandAddLocalMesh)
		b.click(bore)
		b.desk.EndTaskPanel(panels.LocalMeshTaskPanel, false)
		b.flow.Settle()
		if len(b.onlyStudy().Mesh.LocalSizes) != 0 {
			t.Fatal("cancel should not save a local mesh size")
		}
		// Add and remove via CommandRemoveLocalMesh.
		b.command(panels.CommandAddLocalMesh)
		b.click(bore)
		b.desk.EndTaskPanel(panels.LocalMeshTaskPanel, true)
		b.flow.Settle()
		b.command(panels.CommandRemoveLocalMesh)
		if len(b.onlyStudy().Mesh.LocalSizes) != 0 {
			t.Fatal("CommandRemoveLocalMesh did not remove selected local size")
		}
	})
}

func TestHighMemoryAsksConfirmationBeforeSolve(t *testing.T) {
	solving(t, func(b solverBench) {
		b.computer.availMem = 100 << 20 // 100 MiB, smaller than the ~300 MB pipe estimate
		b.press(panels.CommandSolve)
		b.expectStarts(0)

		id := "flow.highMemory/1/S1"
		prompt, open := b.desk.Prompt(id)
		if !open {
			t.Fatalf("expected high-memory prompt %q to be open", id)
		}
		if !strings.Contains(prompt.Message, "memory") || !strings.Contains(prompt.Message, "Start anyway") {
			t.Errorf("unexpected prompt message %q", prompt.Message)
		}
		// Cancel does not start a run.
		b.desk.AnswerPrompt(id, "Cancel")
		b.rest()
		b.expectStarts(0)

		// Start enqueues and completes the run.
		b.press(panels.CommandSolve)
		if _, open := b.desk.Prompt(id); !open {
			t.Fatalf("expected high-memory prompt %q to reopen", id)
		}
		b.desk.AnswerPrompt(id, "Start")
		b.rest()
		b.expectOutcome("Complete")
		b.pause(time.Second)
		b.expectQuietLog()
	})
}
