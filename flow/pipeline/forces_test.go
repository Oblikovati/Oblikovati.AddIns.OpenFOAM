// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline_test

import (
	"context"
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

func TestMomentAboutAParallelAxis(t *testing.T) {
	parts := pipeline.ForceParts{ForceN: domain.Point{2, 0, 0}}
	axis := domain.Axis{Origin: domain.Point{0, 1, 0}, Direction: domain.Point{0, 0, 1}}
	forceN, momentNM := parts.Along(axis)
	if math.Abs(forceN) > 1e-12 {
		t.Errorf("got force %g N along Z, want 0", forceN)
	}
	if math.Abs(momentNM-2) > 1e-12 {
		t.Errorf("got moment %g N*m about parallel Z axis, want +2", momentNM)
	}
	// Non-unit direction gives the same projection and moment.
	scaled := domain.Axis{Origin: domain.Point{0, 1, 0}, Direction: domain.Point{0, 0, 5}}
	if f, m := parts.Along(scaled); math.Abs(f) > 1e-12 || math.Abs(m-2) > 1e-12 {
		t.Errorf("scaled direction: got %g N, %g N*m; want 0, +2", f, m)
	}
	// Force along X gives +2 N.
	if f, m := parts.Along(domain.Axis{Direction: domain.Point{1, 0, 0}}); math.Abs(f-2) > 1e-12 || math.Abs(m) > 1e-12 {
		t.Errorf("X axis: got %g N, %g N*m; want 2, 0", f, m)
	}
	// Zero or non-finite direction returns 0, 0.
	if f, m := parts.Along(domain.Axis{}); f != 0 || m != 0 {
		t.Errorf("zero direction: got %g, %g; want 0, 0", f, m)
	}
}

func TestForcesReadTotalPressureAndViscous(t *testing.T) {
	pipe := solvedPipe(t, 1)
	before := len(pipe.runner.Commands())
	got, err := pipe.engine.Forces(context.Background(), pipe.study, []casegen.ForceSample{
		{Name: "bore", Walls: []study.PatchID{"F0001"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "bore" || got[0].Outcome != pipeline.Complete {
		t.Fatalf("got %+v, want 1 Complete force for bore", got)
	}
	if math.Abs(got[0].Total.ForceN[0]-flowtest.PipeForceX) > 1e-12 ||
		math.Abs(got[0].Pressure.ForceN[0]-flowtest.PipeForcePressureX) > 1e-12 ||
		math.Abs(got[0].Viscous.ForceN[0]-flowtest.PipeForceViscousX) > 1e-12 {
		t.Errorf("got force %+v, want X components %g / %g / %g", got[0], flowtest.PipeForceX, flowtest.PipeForcePressureX, flowtest.PipeForceViscousX)
	}
	started := pipe.runner.Commands()[before:]
	if len(started) != 1 || !strings.Contains(started[0], "simpleFoam -postProcess -dict system/flowForce_") || !strings.Contains(started[0], "-fields (p U phi) -latestTime") {
		t.Errorf("got commands %q, want simpleFoam -postProcess on flowForce_<digest>", started)
	}
}

func runPipeWithOutlet(t *testing.T, value float64, unit string) (pipeline.Report, pipeline.Force, string) {
	t.Helper()
	pipe := newScriptedPipe(t, 1)
	pipe.study.Conditions[1].Value = study.Quantity{Value: value, Unit: unit}
	report := pipe.run(t, context.Background(), 1)
	if report.Outcome != pipeline.Complete {
		t.Fatalf("got outcome %s, want Complete", report.Outcome)
	}
	pField, err := os.ReadFile(pipe.caseFile("0/p"))
	if err != nil {
		t.Fatal(err)
	}
	forces, err := pipe.engine.Forces(context.Background(), pipe.study, []casegen.ForceSample{{Name: "bore", Walls: []study.PatchID{"F0001"}}})
	if err != nil || len(forces) != 1 {
		t.Fatalf("got forces %+v, err %v", forces, err)
	}
	return report, forces[0], string(pField)
}

func refPressureOf(t *testing.T, r pipeline.Report) float64 {
	t.Helper()
	for _, v := range r.Values {
		if v.Name == "referencePressure" {
			return v.Value
		}
	}
	t.Fatal("report missing referencePressure")
	return 0
}

func TestReferenceOf1BarDoesNotChangeTheForce(t *testing.T) {
	rep0, f0, p0 := runPipeWithOutlet(t, 0, "Pa")
	rep1, f1, p1 := runPipeWithOutlet(t, 1, "bar")
	_, body0, _ := strings.Cut(p0, "FoamFile")
	_, body1, _ := strings.Cut(p1, "FoamFile")
	if body0 == "" || body0 != body1 {
		t.Errorf("0/p dictionary changed between 0 Pa and 1 bar:\n0 Pa:\n%s\n1 bar:\n%s", p0, p1)
	}
	if f0.Total != f1.Total || f0.Pressure != f1.Pressure || f0.Viscous != f1.Viscous {
		t.Errorf("force changed between 0 Pa (%+v) and 1 bar (%+v)", f0, f1)
	}
	if ref0, ref1 := refPressureOf(t, rep0), refPressureOf(t, rep1); ref0 != 0 || math.Abs(ref1-1e5) > 1e-6 {
		t.Errorf("got references %g Pa and %g Pa, want 0 and 100000", ref0, ref1)
	}
}

func TestForcesRefusals(t *testing.T) {
	pipe := solvedPipe(t, 1)
	bore := []casegen.ForceSample{{Name: "bore", Walls: []study.PatchID{"F0001"}}}

	changed := pipe.study
	changed.Fluid.DensityKgM3 = 850
	var refusal pipeline.NotReadyError
	if _, err := pipe.engine.Forces(context.Background(), changed, bore); !errors.As(err, &refusal) || !strings.Contains(err.Error(), "changed after") {
		t.Errorf("changed study: got %v, want NotReadyError", err)
	}
	if _, err := pipe.engine.Forces(context.Background(), pipe.study, []casegen.ForceSample{{Name: "outer", Walls: []study.PatchID{"F0002"}}}); !errors.As(err, &refusal) || !strings.Contains(err.Error(), "F0002") {
		t.Errorf("dry face: got %v, want NotReadyError naming F0002", err)
	}
	badEngine := pipe.engine
	badEngine.Runtime = foamrun.NewNative("/opt/openfoam2512", foamrun.Version{API: 2512})
	if _, err := badEngine.Forces(context.Background(), pipe.study, bore); err == nil || !strings.Contains(err.Error(), "2512") {
		t.Errorf("unsupported version: got %v, want error naming 2512", err)
	}
}

func TestForcesFaultsAndCancellation(t *testing.T) {
	pipe := solvedPipe(t, 1)
	bore := []casegen.ForceSample{{Name: "bore", Walls: []study.PatchID{"F0001"}}}
	if _, err := pipe.engine.Forces(context.Background(), pipe.study, bore); err != nil {
		t.Fatal(err)
	}
	pipe.runner.Scripts["postProcess"] = flowtest.Script{Log: "End\n\n", BeforeEnd: func(folder string) {
		if matches, _ := filepath.Glob(filepath.Join(folder, "postProcessing", "flowForce_*_bore", "87", "force.dat")); len(matches) != 0 {
			t.Errorf("old force.dat %q stayed during new run", matches)
		}
	}}
	var fault pipeline.SampleError
	if _, err := pipe.engine.Forces(context.Background(), pipe.study, bore); !errors.As(err, &fault) || !strings.Contains(err.Error(), "bore") {
		t.Errorf("missing force.dat: got %v, want SampleError naming bore", err)
	}
	pipe.runner.Scripts["postProcess"] = flowtest.SampleScript(nil, nil, nil)
	pipe.change("postProcess", func(s *flowtest.Script) {
		write := s.BeforeEnd
		s.BeforeEnd = func(folder string) {
			write(folder)
			for _, m := range mustGlob(t, filepath.Join(folder, "postProcessing", "flowForce_*_bore", "87", "force.dat")) {
				_ = os.WriteFile(m, []byte("# Time\ttotal_x\n87 nan 0 0 0 0 0 0 0 0\n"), 0o600)
			}
		}
	})
	if _, err := pipe.engine.Forces(context.Background(), pipe.study, bore); !errors.As(err, &fault) || !strings.Contains(err.Error(), "finite") {
		t.Errorf("non-finite force.dat: got %v, want SampleError naming finite", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := pipe.engine.Forces(ctx, pipe.study, bore); !errors.As(err, &fault) || fault.Report.Outcome != pipeline.Stopped {
		t.Errorf("cancelled before start: got %v, want Stopped SampleError", err)
	}
	if _, err := os.Stat(pipe.caseFile(".") + ".lock"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("lock file remained: %v", err)
	}
}

func mustGlob(t *testing.T, pattern string) []string {
	t.Helper()
	matches, err := filepath.Glob(pattern)
	if err != nil {
		t.Fatal(err)
	}
	return matches
}
