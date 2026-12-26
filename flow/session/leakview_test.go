// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

const testLeakLog = "Dumped leak path to \"/work/postProcessing/constant/leakPath.vtp\"\n\n" +
	"--> FOAM FATAL ERROR: (openfoam-2606)\nLocations in mesh connect to one of the locations outside mesh\n\n    From somewhere\n\nFOAM exiting\n"

const testLeakVTP = `<?xml version='1.0'?><VTKFile type='PolyData'><PolyData><Piece NumberOfPoints='3' NumberOfLines='1'>
<Points><DataArray type='Float32' NumberOfComponents='3' format='ascii'>0.01 0 0 0.05 0 0 0.11 0 0</DataArray></Points>
<Lines><DataArray type='Int32' Name='connectivity' format='ascii'>0 1 2</DataArray><DataArray type='Int32' Name='offsets' format='ascii'>3</DataArray></Lines>
</Piece></PolyData></VTKFile>`

func scriptLeak(b solverBench) {
	b.change("snappyHexMesh", func(s *flowtest.Script) {
		s.Exit.Code, s.Log = 1, testLeakLog
		s.Files = map[string]string{"postProcessing/constant/leakPath.vtp": testLeakVTP}
	})
}

const (
	teeEnd0 = "16"
	teeEnd1 = "17"
	teeEnd2 = "18"
)

func teeWithTwoOpenings() (domain.Snapshot, studybook.Entry) {
	snap := withKeys(flowtest.TeeSnapshot(0.010, 0.014, 0.100, 0.040, 16),
		"10", "11", "12", "13", "14", "15", teeEnd0, teeEnd1, teeEnd2)
	s := study.New("S1", "Tee")
	s.Fluid = study.Fluid{Name: "Water", DensityKgM3: 998.2, KinematicViscosityM2S: 1e-6}
	for _, f := range snap.Faces {
		s.BindFace(f.Key)
	}
	inlet := s.AddOpening(teeEnd0, 1)
	outlet := s.AddOpening(teeEnd2, 1)
	s.Conditions = []study.Condition{
		{ID: "inlet", Kind: study.ConditionFlowRateInlet, Patch: inlet, Value: study.Quantity{Value: 0.00942478, Unit: "l/min"}},
		{ID: "outlet", Kind: study.ConditionPressureOutlet, Patch: outlet, Value: study.Quantity{Unit: "Pa"}},
	}
	return snap, studybook.Entry{Study: s, BodyKey: snap.BodyKey, Fluid: studybook.FluidChoice{Library: "Water", Celsius: 20}}
}

func TestLeakPathShowsAfterTheRun(t *testing.T) {
	second := named(pipeEntry(), "S2", "Second")
	solving(t, func(b solverBench) {
		scriptLeak(b)
		b.press(panels.CommandSolve)
		b.expectOutcome("Failed")
		b.expectResult(false)

		// Leak path appears automatically in centimetres, with repair buttons below the callout.
		g, shown := b.desk.Graphics(picture.LeakClient)
		if !shown || len(g.Nodes) != 1 || len(g.Nodes[0].Primitives) != 3 {
			t.Fatalf("got leak graphics %+v (shown=%v), want 1 node with 3 primitives", g, shown)
		}
		if want := []float64{1, 0, 0, 5, 0, 0, 11, 0, 0}; !slices.Equal(g.Nodes[0].Primitives[0].Coordinates, want) {
			t.Errorf("got leak coordinates %v, want %v cm", g.Nodes[0].Primitives[0].Coordinates, want)
		}
		b.expectControl("leak.addInlet", true)
		b.expectControl("leak.addOutlet", true)

		// Selecting a different study hides the leak path; selecting S1 again shows it again.
		b.choose(otherRow)
		if _, shown := b.desk.Graphics(picture.LeakClient); shown {
			t.Error("flow.leak stayed visible on a different study")
		}
		b.choose(pipeRow)
		if _, shown := b.desk.Graphics(picture.LeakClient); !shown {
			t.Error("flow.leak did not return when selecting the leaking study again")
		}

		// Changing the part marks the callout Stale while keeping the leak path of the last run.
		b.desk.ReplaceGeometry(1, widerPipe())
		b.pause(time.Second)
		if title := b.control("outcome").Title; !strings.Contains(title, "Stale") {
			t.Errorf("got outcome title %q after part change, want Stale", title)
		}
		if _, shown := b.desk.Graphics(picture.LeakClient); !shown {
			t.Error("flow.leak vanished after a part change")
		}

		// Finish Flow removes the leak path.
		b.press(panels.CommandFinish)
		if _, shown := b.desk.Graphics(picture.LeakClient); shown {
			t.Error("flow.leak stayed visible after Flow.Finish")
		}
		b.expectQuietLog()
	}, pipeEntry(), second)
}

func TestAddOutletFromTheLeak(t *testing.T) {
	snap, entry := teeWithTwoOpenings()
	second := named(entry, "S2", "Second")
	solvingOn(t, snap, func(b solverBench) {
		scriptLeak(b)
		b.press(panels.CommandSolve)
		b.expectOutcome("Failed")
		if _, shown := b.desk.Graphics(picture.LeakClient); !shown {
			t.Fatal("expected flow.leak after leak run")
		}

		// Click Add outlet from below the callout: leak path stays visible while picking the open end.
		b.press(panels.CommandAddOutlet)
		if _, open := b.desk.TaskPanel(panels.OpeningTaskPanel); !open {
			t.Fatal("Add outlet did not open the opening task panel")
		}
		if _, shown := b.desk.Graphics(picture.LeakClient); !shown {
			t.Error("flow.leak vanished while picking the missing outlet")
		}
		b.desk.ClickFace(teeEnd1)
		b.rest()
		b.desk.EndTaskPanel(panels.OpeningTaskPanel, true)
		b.rest()

		// The open end is now an opening, and the leak path is cleared and stays cleared.
		if got := len(b.book().Entries[0].Study.Openings); got != 3 {
			t.Fatalf("got %d openings after Add outlet, want 3", got)
		}
		if _, shown := b.desk.Graphics(picture.LeakClient); shown {
			t.Error("flow.leak stayed visible after adding a new opening")
		}
		b.choose(otherRow)
		b.choose(pipeRow)
		if _, shown := b.desk.Graphics(picture.LeakClient); shown {
			t.Error("flow.leak returned after switching studies even though an opening was added")
		}
		b.expectQuietLog()
	}, entry, second)
}

func TestLeakPathGoesWithTheNextRun(t *testing.T) {
	solving(t, func(b solverBench) {
		scriptLeak(b)
		b.press(panels.CommandSolve)
		b.expectOutcome("Failed")
		if _, shown := b.desk.Graphics(picture.LeakClient); !shown {
			t.Fatal("expected flow.leak after leak run")
		}

		// Restore a working mesh/solve and hold simpleFoam so we observe the leak gone while running.
		b.runner.Scripts["snappyHexMesh"] = flowtest.PipeRunner(2).Scripts["snappyHexMesh"]
		release := b.hold()
		b.press(panels.CommandSolve)
		if _, shown := b.desk.Graphics(picture.LeakClient); shown {
			t.Error("flow.leak stayed visible when the next run started")
		}
		release()
		b.expectOutcome("Complete")
		if _, shown := b.desk.Graphics(picture.LeakClient); shown {
			t.Error("flow.leak returned after a complete run")
		}
		b.expectQuietLog()
	})
}

func TestLeakOfADamagedFileIsAMessage(t *testing.T) {
	solving(t, func(b solverBench) {
		scriptLeak(b)
		b.press(panels.CommandSolve)
		if _, shown := b.desk.Graphics(picture.LeakClient); !shown {
			t.Fatal("expected flow.leak before damaging the file")
		}
		// Switch away, corrupt leakPath.vtp on disk, and select S1 again.
		b.choose(otherRow)
		badFile := filepath.Join(b.computer.root, "S1", "postProcessing", "constant", "leakPath.vtp")
		if err := os.WriteFile(badFile, []byte("not valid vtp"), 0o600); err != nil {
			t.Fatal(err)
		}
		b.choose(pipeRow)
		if _, shown := b.desk.Graphics(picture.LeakClient); shown {
			t.Error("flow.leak shown for a damaged file")
		}
		b.expectStatus("leak path")
	}, pipeEntry(), named(pipeEntry(), "S2", "Second"))
}

func TestLeakGoesOnDocumentChangeAndMissingReport(t *testing.T) {
	solving(t, func(b solverBench) {
		scriptLeak(b)
		b.press(panels.CommandSolve)
		if _, shown := b.desk.Graphics(picture.LeakClient); !shown {
			t.Fatal("expected flow.leak after leak run")
		}
		// Switching to another document clears the active leak graphic.
		b.desk.AddPart("Other", widerPipe())
		b.rest()
		if _, shown := b.desk.Graphics(picture.LeakClient); shown {
			t.Error("flow.leak shown on a different document")
		}
		// Remove the case folder so LastReport is missing when returning to doc 1.
		if err := os.RemoveAll(filepath.Join(b.computer.root, "S1")); err != nil {
			t.Fatal(err)
		}
		b.desk.Activate(1)
		b.rest()
		if _, shown := b.desk.Graphics(picture.LeakClient); shown {
			t.Error("flow.leak shown when the case folder is gone")
		}
		b.expectStatus("not on this computer")
		// Closing doc 1 cleans up cleanly.
		b.desk.CloseDocument(1)
		b.rest()
	})
}
