// SPDX-License-Identifier: GPL-3.0-or-later

//go:build solvers

package solvertest

import (
	"slices"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

func TestForceOnTheBore(t *testing.T) {
	run := usualPipe(t, defaultCells)
	dropIdx := slices.IndexFunc(run.report.Values, func(v pipeline.ReportedValue) bool { return v.Name == "pressureDrop" })
	if dropIdx < 0 {
		t.Fatalf("report has no pressureDrop value: %+v", run.report.Values)
	}
	dropPa := run.report.Values[dropIdx].Value
	borePatch := run.study.BindFace("bore")

	ctx, cancel := testContext(t)
	defer cancel()
	forces, err := run.engine.Forces(ctx, run.study, []casegen.ForceSample{
		{Name: "bore", Walls: []study.PatchID{borePatch}},
	})
	if err != nil {
		t.Fatalf("Forces failed: %v", err)
	}
	if len(forces) != 1 || forces[0].Outcome != pipeline.Complete {
		t.Fatalf("got forces %+v, want 1 Complete force", forces)
	}
	bore := forces[0]
	xAxis := domain.Axis{Direction: domain.Point{1, 0, 0}}
	fxTotal, _ := bore.Total.Along(xAxis)
	fxPress, _ := bore.Pressure.Along(xAxis)
	fxVisc, _ := bore.Viscous.Along(xAxis)
	wantForce := dropPa * wantAreaM2
	t.Logf("drop=%.6g Pa, drop*area=%.6g N, Fx_total=%.6g N (pressure=%.6g N, viscous=%.6g N, viscous_share=%.4f%%)",
		dropPa, wantForce, fxTotal, fxPress, fxVisc, 100*fxVisc/fxTotal)
	checkNear(t, "axial force on the bore in N", fxTotal, wantForce, 0.05)
	if share := fxVisc / fxTotal; share <= 0.99 {
		t.Errorf("viscous share is %.6f, want > 0.99", share)
	}

	zAxis := domain.Axis{Origin: domain.Point{0, -0.01, 0}, Direction: domain.Point{0, 0, 1}}
	_, mz := bore.Total.Along(zAxis)
	wantMoment := -0.01 * fxTotal
	t.Logf("Mz about (0, -0.01, 0) m = %.6g N*m (want %.6g N*m)", mz, wantMoment)
	if mz >= 0 {
		t.Errorf("got non-negative moment %g N*m, want negative", mz)
	}
	checkNear(t, "magnitude of moment about parallel Z axis in N*m", -mz, 0.01*fxTotal, 0.01)
}
