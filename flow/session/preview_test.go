// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"math"
	"testing"
	"time"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/picture"
)

func TestDragInsidePointUpdatesStudy(t *testing.T) {
	solving(t, func(b solverBench) {
		b.press(panels.CommandPreviewDomain)
		expectPreviewActive(t, b)

		// Drag handle to (5, 0.1, 0) cm = (50, 1, 0) mm inside the bore.
		b.desk.DragHandle("flow.insidePoint", "inside", domain.Point{5, 0.1, 0})
		b.rest()
		expectInsidePoint(t, b, [3]float64{0.05, 0.001, 0})
		expectHandleAt(t, b, 5, 0.1)
		if x := b.control(panels.ControlInsideX).Value; x != "50" {
			t.Errorf("got Inside X control %q, want \"50\"", x)
		}
		b.expectControl("resetInsidePoint", true)

		// Edit X via inspector panel to 60 mm.
		b.key(panels.ControlInsideX, "60")
		b.pause(time.Second)
		expectInsidePoint(t, b, [3]float64{0.06, 0.001, 0})

		// Reset restores automatic inside point (InsidePointM == nil).
		b.press(panels.CommandResetInsidePoint)
		if got := b.book().Entries[0].Study.InsidePointM; got != nil {
			t.Errorf("got InsidePointM=%v after reset, want nil", got)
		}
		b.expectControl("resetInsidePoint", false)
		b.expectQuietLog()
	})
}

func expectPreviewActive(t *testing.T, b solverBench) {
	t.Helper()
	g, shown := b.desk.Graphics(picture.PreviewClient)
	if !shown || len(g.Nodes) != 3 {
		t.Fatalf("got preview graphics %+v (shown=%v), want walls, lids, and inside", g, shown)
	}
	b.expectControl("hidePreview", true)
	handles := b.desk.Handles("flow.insidePoint")
	if len(handles) != 1 || handles[0].ID != "inside" || handles[0].Direction != nil {
		t.Fatalf("got handles %+v, want free 3D handle \"inside\"", handles)
	}
}

func expectInsidePoint(t *testing.T, b solverBench, want [3]float64) {
	t.Helper()
	got := b.book().Entries[0].Study.InsidePointM
	if got == nil {
		t.Fatal("InsidePointM is nil")
	}
	expectNear(t, *got, want, 1e-6)
}

func expectHandleAt(t *testing.T, b solverBench, wantX, wantY float64) {
	t.Helper()
	h := b.desk.Handles("flow.insidePoint")
	if len(h) != 1 || math.Abs(h[0].Position.X-wantX) > 1e-4 || math.Abs(h[0].Position.Y-wantY) > 1e-4 {
		t.Errorf("got handle %+v, want (%g, %g, 0) cm", h, wantX, wantY)
	}
}

func TestDragInsidePointIntoSolidReverts(t *testing.T) {
	solving(t, func(b solverBench) {
		b.press(panels.CommandPreviewDomain)
		beforeHandle := b.desk.Handles("flow.insidePoint")
		if len(beforeHandle) != 1 {
			t.Fatalf("expected inside handle, got %+v", beforeHandle)
		}

		// Drag into the solid pipe wall (r = 6 mm = 0.6 cm).
		b.desk.DragHandle("flow.insidePoint", "inside", domain.Point{5, 0.6, 0})
		b.rest()
		if got := b.book().Entries[0].Study.InsidePointM; got != nil {
			t.Errorf("drag into solid saved InsidePointM=%v, want nil", got)
		}
		after := b.desk.Handles("flow.insidePoint")
		if len(after) != 1 || math.Abs(after[0].Position.X-beforeHandle[0].Position.X) > 1e-4 || math.Abs(after[0].Position.Y-beforeHandle[0].Position.Y) > 1e-4 {
			t.Errorf("handle did not revert after solid drag: got %+v, want %+v", after, beforeHandle)
		}
		b.expectStatus("winding")

		// Drag outside the bounding box (y = 5 cm = 50 mm).
		b.desk.DragHandle("flow.insidePoint", "inside", domain.Point{5, 5, 0})
		b.rest()
		if got := b.book().Entries[0].Study.InsidePointM; got != nil {
			t.Errorf("drag outside box saved InsidePointM=%v, want nil", got)
		}
		b.expectStatus("outside")
		b.expectQuietLog()
	})
}

func TestPreviewClearsOnFinishAndDocumentSwitch(t *testing.T) {
	solvedPressure(t, func(b solverBench) {
		// Showing preview hides results; showing results hides preview.
		b.expectResult(true)
		b.press(panels.CommandPreviewDomain)
		b.expectResult(false)
		if _, shown := b.desk.Graphics(picture.PreviewClient); !shown {
			t.Fatal("expected flow.preview after Flow.PreviewDomain")
		}
		if len(b.desk.Handles("flow.insidePoint")) != 1 {
			t.Fatal("expected flow.insidePoint handle during preview")
		}

		// Showing mesh hides preview.
		b.press(panels.CommandShowMesh)
		if _, shown := b.desk.Graphics(picture.PreviewClient); shown {
			t.Error("flow.preview stayed visible after Flow.ShowMesh")
		}
		if len(b.desk.Handles("flow.insidePoint")) != 0 {
			t.Error("flow.insidePoint handle stayed visible after Flow.ShowMesh")
		}

		// HidePreview hides preview cleanly.
		b.press(panels.CommandPreviewDomain)
		b.press(panels.CommandHidePreview)
		if _, shown := b.desk.Graphics(picture.PreviewClient); shown {
			t.Error("flow.preview stayed visible after Flow.HidePreview")
		}
		if len(b.desk.Handles("flow.insidePoint")) != 0 {
			t.Error("flow.insidePoint handle stayed visible after Flow.HidePreview")
		}

		// Document switch clears preview and handle.
		b.press(panels.CommandPreviewDomain)
		b.desk.AddPart("Other", widerPipe())
		b.rest()
		if _, shown := b.desk.Graphics(picture.PreviewClient); shown {
			t.Error("flow.preview present on switched document")
		}
		if len(b.desk.Handles("flow.insidePoint")) != 0 {
			t.Error("flow.insidePoint handle present on switched document")
		}

		// Return to document 1, show preview, then Finish Flow clears preview and handle.
		b.desk.Activate(1)
		b.rest()
		b.press(panels.CommandPreviewDomain)
		if _, shown := b.desk.Graphics(picture.PreviewClient); !shown {
			t.Fatal("expected preview back on document 1")
		}
		b.press(panels.CommandFinish)
		if _, shown := b.desk.Graphics(picture.PreviewClient); shown {
			t.Error("flow.preview stayed visible after Flow.Finish")
		}
		if len(b.desk.Handles("flow.insidePoint")) != 0 {
			t.Error("flow.insidePoint handle stayed visible after Flow.Finish")
		}
		b.expectQuietLog()
	})
}
