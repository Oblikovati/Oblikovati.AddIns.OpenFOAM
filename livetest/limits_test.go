// SPDX-License-Identifier: GPL-3.0-or-later

//go:build live && linux

package livetest

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"oblikovati.org/api/client"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/hostlink"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/vtp"
)

const (
	// longestStall is the time without an answer of the window that a person does not feel as an
	// end of their work.
	longestStall = time.Second
	// manyFaces is the number of flat faces of a bore, as in a part with many small faces.
	manyFaces = 300
	// readingLimit is for Solve on a part with many faces, before the mesher starts.
	readingLimit = 10 * time.Second
)

// watchWindow asks the window again and again on a line of its own. The end of the watch gives
// the longest time without an answer: the thread that draws the window also answers the calls.
func (d *Desktop) watchWindow() (end func() time.Duration) {
	d.t.Helper()
	line, err := connect(d.address())
	d.check("open a second automation", err)
	longest, stop := make(chan time.Duration), make(chan struct{})
	go func() { longest <- longestAnswer(client.New(line), stop) }()
	return func() time.Duration {
		close(stop)
		defer func() { _ = line.conn.Close() }()
		return <-longest
	}
}

func longestAnswer(host *client.Client, stop <-chan struct{}) (longest time.Duration) {
	for {
		select {
		case <-stop:
			return longest
		case <-time.After(10 * time.Millisecond):
		}
		asked := time.Now()
		if _, err := host.Documents().List(); err != nil {
			return callLimit // no answer at all
		}
		longest = max(longest, time.Since(asked))
	}
}

// expectShortPause measures one part of the workflow. The parts are separate, because each has its
// own cause of a pause: the first text and the first clear surface of a new desktop stop the
// window also without Flow (ADR-0016), and the budget has an effect on the drawing only.
func (d *Desktop) expectShortPause(part string, work func()) {
	d.t.Helper()
	watched := d.watchWindow()
	work()
	stall := watched()
	d.t.Logf("%s: the longest answer takes %v", part, stall)
	if stall > longestStall {
		d.t.Errorf("%s: the window gave no answer for %v, want %v or less", part, stall, longestStall)
	}
}

// A cell at the wall has 2 triangles, so 48 cells across the bore give more than the budget.
func TestLargeResultIsReducedAndQuick(t *testing.T) {
	d := Open(t)
	entry := d.waterStudy(d.Pipe(10, 16, 100))
	entry.Study.Mesh.CellsAcrossOpening, entry.Study.Mesh.MaxCells = 48, 10_000_000
	d.store(entry)
	d.expectShortPause("nothing", func() { time.Sleep(viewPause) })
	d.expectShortPause("opening", d.openInView)
	d.expectShortPause("run", func() {
		d.press(panels.CommandSolve)
		d.WaitFor("the end of the run", solveLimit, func() bool { return d.badge(panels.StudyRow("SLIVE")) == "Complete" })
	})
	d.expectShortPause("drawing", func() { d.waitForPressure("Pressure, Water at 0.1 l/min, reduced") })
	d.Picture("reduced")
	walls := d.sampledWalls()
	inView, _ := picture.Reduce(walls, make([]float64, len(walls.Points)), picture.Budget)
	t.Logf("%d triangles, %d in the view", len(walls.Triangles), len(inView.Triangles))
	if len(walls.Triangles) <= picture.Budget {
		t.Errorf("got %d triangles, want more than the budget of %d", len(walls.Triangles), picture.Budget)
	}
}

// sampledWalls reads the complete surface from the case.
func (d *Desktop) sampledWalls() vtp.PolyData {
	d.t.Helper()
	files, err := filepath.Glob(d.path("data", "oblikovati-flow", "cases", "SLIVE", "postProcessing", "*", "*", "patch_walls.vtp"))
	if err != nil || len(files) != 1 {
		d.t.Fatalf("got the files %q, %v; expected the walls of one sample", files, err)
	}
	file, err := os.Open(files[0])
	d.check("open the walls", err)
	defer func() { _ = file.Close() }()
	walls, err := vtp.Read(file)
	d.check("read the walls", err)
	return walls
}

// polygonBore makes a pipe whose bore has many flat faces. Its smallest diameter is that of the
// usual pipe.
func (d *Desktop) polygonBore(sides int) wire.BodyInfo {
	d.t.Helper()
	_, err := d.Client().Documents().Create(wire.CreateDocumentArgs{Type: "part", Name: "Many faces"})
	d.check("create a part", err)
	d.addLength(PipeOuter, 16)
	d.addLength(PipeLength, 100)
	sketch := d.circleSketch(PipeOuter)
	_, err = d.Client().Sketch().AddPolygon(sketch, []float64{0, 0}, []float64{0.5, 0}, sides, "circumscribed", false)
	d.check("draw the polygon", err)
	d.extrude(sketch, 1, PipeLength, "new")
	d.hideSketch(sketch)
	return d.onlyBody()
}

// The host answers one call for each frame of its window, so one call for each face made a user
// wait 21 s before the mesher started.
func TestReadingOfAPartWithManyFaces(t *testing.T) {
	d := Open(t)
	pipe := d.polygonBore(manyFaces)
	if len(pipe.FaceKeys) != manyFaces+3 {
		t.Fatalf("got %d faces, want %d", len(pipe.FaceKeys), manyFaces+3)
	}
	entry := d.waterStudy(pipe)
	d.logReading(entry.Study)
	d.store(entry)
	d.openFlow()
	d.waitForProgram()
	watched, asked := d.watchWindow(), time.Now()
	d.execute(panels.CommandSolve)
	d.WaitFor("the start of the mesher", solveLimit, func() bool { return d.badge(panels.StudyRow("SLIVE")) == "Meshing" })
	took := time.Since(asked)
	t.Logf("%d faces: the mesher starts %v after Solve; the longest answer of the window takes %v", len(pipe.FaceKeys), took, watched())
	d.Picture("manyFaces")
	if took > readingLimit {
		t.Errorf("the mesher starts %v after Solve, want %v or less", took, readingLimit)
	}
}

// logReading measures the reading of Flow through the line of the test, and what it would take
// with the geometry of each face.
func (d *Desktop) logReading(s study.Study) {
	d.t.Helper()
	link := hostlink.New(d.line)
	solids, err := link.SolidBodies()
	d.check("list the solids", err)
	began := time.Now()
	_, err = link.ReadShape(s, solids[0])
	d.check("read the facets", err)
	facets := time.Since(began)
	began = time.Now()
	_, err = link.ReadFacets(solids[0], 0.01)
	d.check("read the facets and the geometry of each face", err)
	d.t.Logf("%d faces: the facets need %v, the facets and the geometry of each face %v", len(solids[0].FaceKeys), facets, time.Since(began))
}
