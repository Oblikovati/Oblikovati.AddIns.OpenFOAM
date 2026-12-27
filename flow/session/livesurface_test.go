// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/picture"
)

func writeCompleteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// denseGridVTP creates a flat grid VTP with 2*nx*ny triangles and uniform kinematic pressure p.
func denseGridVTP(nx, ny int, p float64) string {
	points := (nx + 1) * (ny + 1)
	tris := 2 * nx * ny
	var pts, conn, off, pVals, uVals strings.Builder
	for j := range ny + 1 {
		for i := range nx + 1 {
			fmt.Fprintf(&pts, "%g %g 0 ", 0.1*float64(i)/float64(nx), 0.05*float64(j)/float64(ny))
			fmt.Fprintf(&pVals, "%g ", p*float64(i)/float64(nx))
			uVals.WriteString("0.002 0 0 ")
		}
	}
	idx := 0
	for j := range ny {
		for i := range nx {
			a := j*(nx+1) + i
			b, c, d := a+1, a+(nx+1), a+(nx+1)+1
			fmt.Fprintf(&conn, "%d %d %d %d %d %d ", a, b, d, a, d, c)
			idx += 3
			fmt.Fprintf(&off, "%d ", idx)
			idx += 3
			fmt.Fprintf(&off, "%d ", idx)
		}
	}
	return fmt.Sprintf(
		"<VTKFile type='PolyData'><PolyData><Piece NumberOfPoints='%d' NumberOfPolys='%d'>"+
			"<Points><DataArray type='Float32' Name='Points' NumberOfComponents='3' format='ascii'>%s</DataArray></Points>"+
			"<Polys><DataArray type='Int32' Name='connectivity' NumberOfComponents='1' format='ascii'>%s</DataArray>"+
			"<DataArray type='Int32' Name='offsets' NumberOfComponents='1' format='ascii'>%s</DataArray></Polys>"+
			"<PointData><DataArray type='Float32' Name='p' NumberOfComponents='1' format='ascii'>%s</DataArray>"+
			"<DataArray type='Float32' Name='U' NumberOfComponents='3' format='ascii'>%s</DataArray></PointData>"+
			"</Piece></PolyData></VTKFile>\n",
		points, tris, pts.String(), conn.String(), off.String(), pVals.String(), uVals.String(),
	)
}

func TestLiveSurfaceUpdatesViewportDuringRun(t *testing.T) {
	watching(t, func(b solverBench) {
		b.writeInCase(casegen.LiveSurfaceFile("100"), denseGridVTP(4, 4, 1e-3))
		b.pause(2 * time.Second)
		b.expectResult(true)
		firstLegend := b.legend()
		if !strings.Contains(firstLegend.Title, "Running") {
			t.Errorf("got live legend title %q, want Running", firstLegend.Title)
		}
		firstGraphics, _ := b.desk.Graphics(picture.ResultClient)
		firstCoords := firstGraphics.Nodes[0].Primitives[0].Coordinates
		firstIndices := firstGraphics.Nodes[0].Primitives[0].Indices
		firstMax := firstLegend.Max

		b.writeInCase(casegen.LiveSurfaceFile("200"), denseGridVTP(4, 4, 3e-3))
		b.pause(2 * time.Second)
		secondLegend := b.legend()
		if secondLegend.Max <= firstMax*2 {
			t.Errorf("got second live legend max %g, want ~3x first %g", secondLegend.Max, firstMax)
		}
		secondGraphics, _ := b.desk.Graphics(picture.ResultClient)
		if len(secondGraphics.Nodes[0].Primitives[0].Coordinates) != len(firstCoords) ||
			len(secondGraphics.Nodes[0].Primitives[0].Indices) != len(firstIndices) {
			t.Errorf("live geometry changed unexpectedly across write times")
		}
		b.expectQuietLog()
	})
}

func TestLiveSurfaceRespectsTriangleBudget(t *testing.T) {
	watching(t, func(b solverBench) {
		// 180*180*2 = 64,800 triangles > picture.Budget (50,000).
		b.writeInCase(casegen.LiveSurfaceFile("100"), denseGridVTP(180, 180, 1e-3))
		b.pause(2 * time.Second)
		b.expectResult(true)
		graphics, ok := b.desk.Graphics(picture.ResultClient)
		if !ok || len(graphics.Nodes) == 0 || len(graphics.Nodes[0].Primitives) == 0 {
			t.Fatalf("got no live graphics %+v", graphics)
		}
		tris := len(graphics.Nodes[0].Primitives[0].Indices) / 3
		if tris == 0 || tris > picture.Budget {
			t.Errorf("got %d triangles, want 1..%d", tris, picture.Budget)
		}
		title := strings.Join(strings.Fields(b.legend().Title), " ")
		if !strings.Contains(title, "Running") || !strings.Contains(title, "reduced") {
			t.Errorf("got legend title %q, want Running and reduced", title)
		}
		// Second write time with identical topology updates scalars while staying within budget.
		b.writeInCase(casegen.LiveSurfaceFile("200"), denseGridVTP(180, 180, 2e-3))
		b.pause(2 * time.Second)
		if got := b.legend().Max; math.Abs(got-2e-3*pipeEntry().Study.Fluid.DensityKgM3) > 1e-3 {
			t.Errorf("got updated reduced max %g, want ~%g", got, 2e-3*pipeEntry().Study.Fluid.DensityKgM3)
		}
	})
}

func TestLiveSurfaceNeverOverwritesFinishedResult(t *testing.T) {
	solving(t, func(b solverBench) {
		release := b.hold()
		b.press("Flow.Solve")
		b.pause(1500 * time.Millisecond)
		b.writeInCase(casegen.LiveSurfaceFile("50"), denseGridVTP(4, 4, 5e-3))
		b.pause(2 * time.Second)
		if !strings.Contains(b.legend().Title, "Running") {
			t.Fatalf("got legend %q during run, want Running", b.legend().Title)
		}
		release()
		b.rest()
		// After completion, the final sampled result must replace the live surface.
		b.expectTitle("Pressure, Pipe")
		wantMax := flowtest.PipeInletPressure * pipeEntry().Study.Fluid.DensityKgM3
		if got := b.legend().Max; math.Abs(got-wantMax) > 1e-6 {
			t.Errorf("got finished legend max %g, want final result %g", got, wantMax)
		}
		// A late surface written after the run ended must never replace the finished result.
		b.writeInCase(casegen.LiveSurfaceFile("999"), denseGridVTP(4, 4, 9e-2))
		b.pause(2 * time.Second)
		b.expectTitle("Pressure, Pipe")
		if got := b.legend().Max; math.Abs(got-wantMax) > 1e-6 {
			t.Errorf("got legend max %g after late write, want unchanged %g", got, wantMax)
		}
	})
}

func TestLiveSurfaceRetriesAfterPartialWrite(t *testing.T) {
	watching(t, func(b solverBench) {
		b.writeInCase(casegen.LiveSurfaceFile("100"), "<VTKFile type='PolyData'><PolyData><Piece")
		b.pause(2 * time.Second)
		b.expectResult(false)
		// Complete the file on disk (replace with valid VTP at the same write time).
		b.writeInCase(casegen.LiveSurfaceFile("100"), "") // ensure dir exists
		path := b.computer.root + "/S1/" + casegen.LiveSurfaceFile("100")
		writeCompleteFile(t, path, denseGridVTP(3, 3, 1e-3))
		b.pause(2 * time.Second)
		b.expectResult(true)
		if !strings.Contains(b.legend().Title, "Running") {
			t.Errorf("got legend %q, want Running after retry", b.legend().Title)
		}
		b.expectQuietLog()
	})
}

func TestLiveSurfaceSpeedAndShearFallback(t *testing.T) {
	entry := pipeEntry()
	entry.Views.Quantity = "speed"
	solving(t, func(b solverBench) {
		release := b.hold()
		b.press("Flow.Solve")
		b.pause(1500 * time.Millisecond)
		b.writeInCase(casegen.LiveSurfaceFile("100"), denseGridVTP(4, 4, 1e-3))
		b.pause(2 * time.Second)
		if title := strings.Join(strings.Fields(b.legend().Title), " "); !strings.HasPrefix(title, "Velocity,") || !strings.Contains(title, "Running") {
			t.Errorf("got speed live legend %q, want Velocity ... Running", title)
		}
		if b.legend().Unit != "m/s" {
			t.Errorf("got unit %q, want m/s", b.legend().Unit)
		}
		release()
	}, entry)

	shearEntry := pipeEntry()
	shearEntry.Views.Quantity = "shear"
	solving(t, func(b solverBench) {
		release := b.hold()
		b.press("Flow.Solve")
		b.pause(1500 * time.Millisecond)
		b.writeInCase(casegen.LiveSurfaceFile("100"), denseGridVTP(4, 4, 1e-3))
		b.pause(2 * time.Second)
		if title := strings.Join(strings.Fields(b.legend().Title), " "); !strings.HasPrefix(title, "Pressure,") || !strings.Contains(title, "Running") {
			t.Errorf("got shear fallback live legend %q, want Pressure ... Running", title)
		}
		release()
	}, shearEntry)
}
