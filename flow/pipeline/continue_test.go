// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

func monitorRange(first, last int, value float64) string {
	var b strings.Builder
	b.WriteString("# Time\tvalue\n")
	for i := first; i <= last; i++ {
		fmt.Fprintf(&b, "%d\t%.10e\n", i, value)
	}
	return b.String()
}

func setupStoppedPipe(t *testing.T, ranks, stopIter int) (*scriptedPipe, string) {
	t.Helper()
	pipe := newScriptedPipe(t, ranks)
	pipe.study.Stop.MaxIterations = stopIter
	folder := fmt.Sprintf("%d/", stopIter)
	procFolder := folder
	if ranks > 1 {
		procFolder = "processor0/" + folder
	}
	pipe.change("simpleFoam", func(s *flowtest.Script) {
		s.Log = fmt.Sprintf("Starting time loop\n\nTime = 1\n\nTime = %d\n\nEnd\n\n", stopIter)
		s.Files = map[string]string{
			casegen.ResidualFile:           monitorRange(1, stopIter, 1e-3),
			casegen.PressureFile("L0001"):  monitorRange(1, stopIter, flowtest.PipeInletPressure),
			casegen.FlowFile("L0001"):      monitorRange(1, stopIter, -flowtest.PipeFlow),
			casegen.GrossFlowFile("L0001"): monitorRange(1, stopIter, flowtest.PipeFlow),
			casegen.PressureFile("L0002"):  monitorRange(1, stopIter, 0),
			casegen.FlowFile("L0002"):      monitorRange(1, stopIter, flowtest.PipeFlow),
			casegen.GrossFlowFile("L0002"): monitorRange(1, stopIter, flowtest.PipeFlow),
			procFolder + "U":               "vel-30",
			procFolder + "p":               "pres-30",
		}
	})
	pipe.change("reconstructPar", func(s *flowtest.Script) {
		s.Files = map[string]string{folder + "U": "vel-30", folder + "p": "pres-30"}
	})
	first := pipe.run(t, context.Background(), ranks)
	if first.Outcome != pipeline.NotConverged {
		t.Fatalf("initial run got %s (%+v), want NotConverged", first.Outcome, first.Stages)
	}
	return pipe, filepath.Join(pipe.root, pipe.study.ID)
}

func scriptContinuedSolve(pipe *scriptedPipe, ranks, startIter, endIter int) {
	startStr := fmt.Sprint(startIter)
	endFolder := fmt.Sprintf("%d/", endIter)
	procFolder := endFolder
	if ranks > 1 {
		procFolder = "processor0/" + endFolder
	}
	pipe.change("simpleFoam", func(s *flowtest.Script) {
		s.Log = fmt.Sprintf("Starting time loop\n\nTime = %d\n\nTime = %d\n\nSIMPLE solution converged in %d iterations\n\nEnd\n\n", startIter+1, endIter, endIter)
		s.Files = map[string]string{
			casegen.ResidualFileAt(startStr):                                                 monitorRange(startIter+1, endIter, 1e-7),
			casegen.MonitorPath("openingPressure_L0001", startStr, "surfaceFieldValue.dat"):  monitorRange(startIter+1, endIter, flowtest.PipeInletPressure),
			casegen.MonitorPath("openingFlow_L0001", startStr, "surfaceFieldValue.dat"):      monitorRange(startIter+1, endIter, -flowtest.PipeFlow),
			casegen.MonitorPath("openingGrossFlow_L0001", startStr, "surfaceFieldValue.dat"): monitorRange(startIter+1, endIter, flowtest.PipeFlow),
			casegen.MonitorPath("openingPressure_L0002", startStr, "surfaceFieldValue.dat"):  monitorRange(startIter+1, endIter, 0),
			casegen.MonitorPath("openingFlow_L0002", startStr, "surfaceFieldValue.dat"):      monitorRange(startIter+1, endIter, flowtest.PipeFlow),
			casegen.MonitorPath("openingGrossFlow_L0002", startStr, "surfaceFieldValue.dat"): monitorRange(startIter+1, endIter, flowtest.PipeFlow),
			procFolder + "U": "vel-end",
			procFolder + "p": "pres-end",
		}
	})
	pipe.change("reconstructPar", func(s *flowtest.Script) {
		s.Files = map[string]string{endFolder + "U": "vel-end", endFolder + "p": "pres-end"}
	})
}

func TestContinueReusesMeshAndWritesNewSolverDicts(t *testing.T) {
	for _, ranks := range []int{1, 2} {
		t.Run(fmt.Sprintf("ranks-%d", ranks), func(t *testing.T) {
			verifyContinueReusesMesh(t, ranks)
		})
	}
}

func verifyContinueReusesMesh(t *testing.T, ranks int) {
	t.Helper()
	pipe, caseDir := setupStoppedPipe(t, ranks, 30)
	origZeroU, err := os.ReadFile(filepath.Join(caseDir, "0", "U"))
	if err != nil {
		t.Fatal(err)
	}
	beforeCmds := len(pipe.runner.Commands())

	pipe.study.Stop.MaxIterations = 200
	pipe.study.Stop.VelocityRelaxation = 0.7
	scriptContinuedSolve(pipe, ranks, 30, 73)

	report, err := pipe.engine.Continue(context.Background(), pipe.study, pipe.snap, ranks)
	if err != nil || report.Outcome != pipeline.Complete {
		t.Fatalf("Continue got outcome=%s err=%v (%+v), want Complete", report.Outcome, err, report.Stages)
	}
	wantCmds := []string{"simpleFoam"}
	if ranks > 1 {
		wantCmds = []string{"decomposePar -force -latestTime", "mpirun -np 2 simpleFoam -parallel", "reconstructPar -latestTime"}
	}
	if got := pipe.runner.Commands()[beforeCmds:]; !slices.Equal(got, wantCmds) {
		t.Errorf("got commands %q, want %q", got, wantCmds)
	}
	checkContinuedCaseFiles(t, caseDir, origZeroU, report)
}

func checkContinuedCaseFiles(t *testing.T, caseDir string, origZeroU []byte, report pipeline.Report) {
	t.Helper()
	fvSol, err := os.ReadFile(filepath.Join(caseDir, "system", "fvSolution"))
	if err != nil || !strings.Contains(string(fvSol), "U 0.7;") {
		t.Errorf("fvSolution not updated with velocity relaxation 0.7: %v %s", err, fvSol)
	}
	ctrl, err := os.ReadFile(filepath.Join(caseDir, "system", "controlDict"))
	if err != nil || !strings.Contains(string(ctrl), "endTime 200;") {
		t.Errorf("controlDict not updated with endTime 200: %v %s", err, ctrl)
	}
	afterZeroU, err := os.ReadFile(filepath.Join(caseDir, "0", "U"))
	if err != nil || string(afterZeroU) != string(origZeroU) {
		t.Errorf("0/U was modified during Continue")
	}
	if _, err := os.Stat(filepath.Join(caseDir, "30", "U")); err != nil {
		t.Errorf("30/U was removed during Continue: %v", err)
	}
	if report.Mesh.Cells != 23124 {
		t.Errorf("got Mesh.Cells=%d, want 23124 preserved", report.Mesh.Cells)
	}
}

func TestContinueRefusesChangedMeshKey(t *testing.T) {
	pipe, _ := setupStoppedPipe(t, 1, 30)
	beforeCmds := len(pipe.runner.Commands())

	// Changing mesh cells changes MeshKey -> must refuse with NotReadyError.
	changedMesh := pipe.study
	changedMesh.Stop.MaxIterations = 200
	changedMesh.Mesh.CellsAcrossOpening = 16
	_, err := pipe.engine.Continue(context.Background(), changedMesh, pipe.snap, 1)
	if _, ok := errors.AsType[pipeline.NotReadyError](err); !ok || !strings.Contains(err.Error(), "mesh changed") {
		t.Errorf("changed mesh: got err=%v, want NotReadyError mentioning mesh changed", err)
	}

	// Not raising MaxIterations above lastTime (30) -> must refuse with NotReadyError.
	sameIter := pipe.study
	sameIter.Stop.MaxIterations = 30
	_, err = pipe.engine.Continue(context.Background(), sameIter, pipe.snap, 1)
	if _, ok := errors.AsType[pipeline.NotReadyError](err); !ok || !strings.Contains(err.Error(), "30") {
		t.Errorf("same maxIterations: got err=%v, want NotReadyError mentioning 30", err)
	}

	// Missing existing case -> must refuse with NotReadyError.
	other := pipe.study
	other.ID = "S_MISSING"
	other.Stop.MaxIterations = 200
	_, err = pipe.engine.Continue(context.Background(), other, pipe.snap, 1)
	if _, ok := errors.AsType[pipeline.NotReadyError](err); !ok {
		t.Errorf("missing case: got err=%v, want NotReadyError", err)
	}

	// Changed part geometry -> must refuse with NotReadyError.
	wider := flowtest.PipeSnapshot(0.012, 0.014, 0.100, 64)
	widerStudy := pipe.study
	widerStudy.Stop.MaxIterations = 200
	_, err = pipe.engine.Continue(context.Background(), widerStudy, wider, 1)
	if _, ok := errors.AsType[pipeline.NotReadyError](err); !ok {
		t.Errorf("changed snapshot: got err=%v, want NotReadyError", err)
	}

	if got := len(pipe.runner.Commands()); got != beforeCmds {
		t.Errorf("refused Continue calls ran %d programs, want 0", got-beforeCmds)
	}
}

func TestContinueCleansRestartMonitorFolder(t *testing.T) {
	pipe, caseDir := setupStoppedPipe(t, 1, 30)
	staleRes := writeMonitorFile(t, caseDir, "residuals", "30", "solverInfo.dat", "# stale\n")
	staleP := writeMonitorFile(t, caseDir, "openingPressure_L0001", "30", "surfaceFieldValue.dat", "# stale\n")

	pipe.study.Stop.MaxIterations = 200
	scriptContinuedSolve(pipe, 1, 30, 73)
	pipe.change("simpleFoam", func(s *flowtest.Script) {
		s.AtStart = func(folder string) {
			for _, stale := range []string{staleRes, staleP} {
				if _, err := os.Stat(stale); !os.IsNotExist(err) {
					t.Errorf("stale restart monitor %s still exists at simpleFoam start", stale)
				}
			}
			// Time 0 monitors must be preserved!
			if _, err := os.Stat(filepath.Join(folder, filepath.FromSlash(casegen.PressureFile("L0001")))); err != nil {
				t.Errorf("time 0 monitor was removed: %v", err)
			}
		}
	})

	report, err := pipe.engine.Continue(context.Background(), pipe.study, pipe.snap, 1)
	if err != nil || report.Outcome != pipeline.Complete {
		t.Fatalf("Continue got outcome=%s err=%v, want Complete", report.Outcome, err)
	}
	_ = study.Study{} // keep import if needed
}
