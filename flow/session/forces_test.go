// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"math"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/hosttest"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

func hexPipeWithRoundAxis() domain.Snapshot {
	snap := hexPipe()
	// Cylindrical bore axis offset along Y by +10 mm and pointing along +Z to distinguish from origin X/Y/Z.
	snap.Faces[0].Axis = &domain.Axis{
		Origin:    domain.Point{0, 0.01, 0},
		Direction: domain.Point{0, 0, 1},
	}
	return snap
}

func hexPipeEntry(snap domain.Snapshot) studybook.Entry {
	s := study.New("S1", "Pipe")
	s.Fluid = study.Fluid{Name: "Water", DensityKgM3: 998.2, KinematicViscosityM2S: 1e-6}
	for _, f := range snap.Faces {
		s.BindFace(f.Key)
	}
	inlet, outlet := s.AddOpening(end0, 1), s.AddOpening(end1, 1)
	s.Conditions = []study.Condition{
		{ID: "inlet", Kind: study.ConditionFlowRateInlet, Patch: inlet, Value: study.Quantity{Value: 0.00942477796, Unit: "l/min"}},
		{ID: "outlet", Kind: study.ConditionPressureOutlet, Patch: outlet, Value: study.Quantity{Value: 0, Unit: "Pa"}},
	}
	return studybook.Entry{Study: s, BodyKey: snap.BodyKey, Fluid: studybook.FluidChoice{Library: "Water", Celsius: 20}}
}

func solvingOn(t *testing.T, snap domain.Snapshot, test func(b solverBench), entries ...studybook.Entry) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		c := solverComputer(t)
		desk := hosttest.NewDesk()
		desk.AddPart("Pipe", snap)
		b := solverBench{startWith(t, desk, c), c.runner}
		if len(entries) == 0 {
			entries = []studybook.Entry{hexPipeEntry(snap)}
		}
		b.store(encoded(t, entries...))
		b.press("Flow.Open")
		test(b)
	})
}

func addForceGroup(t *testing.T, b solverBench, faceKeys ...string) studybook.ForceGroup {
	t.Helper()
	before := len(b.book().Entries[0].Views.Forces)
	b.press(panels.CommandAddForce)
	pick, active := b.desk.Picking()
	if !active || pick.PickID != panels.ForceTaskPanel || !pick.Multi || !slices.Equal(pick.Accepts, []string{"face"}) {
		t.Fatalf("got pick %+v (active=%v), want multi face pick for %q", pick, active, panels.ForceTaskPanel)
	}
	panel, open := b.desk.TaskPanel(panels.ForceTaskPanel)
	if !open || !panel.OKDisabled {
		t.Fatalf("got force panel %+v (open=%v), want open with OKDisabled=true", panel, open)
	}
	for _, key := range faceKeys {
		b.desk.ClickFace(key)
		b.rest()
	}
	if panel, _ = b.desk.TaskPanel(panels.ForceTaskPanel); panel.OKDisabled {
		t.Fatalf("OK stayed disabled after clicking faces %q", faceKeys)
	}
	b.desk.EndTaskPanel(panels.ForceTaskPanel, true)
	b.rest()
	forces := b.book().Entries[0].Views.Forces
	if len(forces) != before+1 {
		t.Fatalf("got %d force groups, want %d", len(forces), before+1)
	}
	return forces[before]
}

func TestPressurePartNamesTheReference(t *testing.T) {
	for _, c := range []struct {
		value     float64
		unit      string
		wantTitle string
		wantRef   string
	}{
		{0, "Pa", "Pressure, Pipe", "reference pressure of 0 Pa"},
		{1, "bar", "Pressure minus 1 bar, Pipe", "reference pressure of 1 bar"},
	} {
		t.Run(c.unit, func(t *testing.T) {
			snap := hexPipe()
			entry := hexPipeEntry(snap)
			entry.Study.Conditions[1].Value = study.Quantity{Value: c.value, Unit: c.unit}
			solvingOn(t, snap, func(b solverBench) {
				b.press("Flow.Solve")
				b.expectTitle(c.wantTitle)
				fg := addForceGroup(t, b, bore)

				vals := b.book().Entries[0].Run.ViewValues
				for _, suffix := range []string{
					"force.total", "force.pressure", "force.viscous",
					"moment.total", "moment.pressure", "moment.viscous",
				} {
					v, ok := findReported(vals, "force."+fg.ID+"."+suffix)
					if !ok {
						t.Fatalf("missing reported value force.%s.%s in %+v", fg.ID, suffix, vals)
					}
					if !strings.Contains(v.Definition, c.wantRef) {
						t.Errorf("%s: got definition %q, want %q", v.Name, v.Definition, c.wantRef)
					}
				}
				b.expectQuietLog()
			}, entry)
		})
	}
}

func TestAxisChangeStartsNoProgram(t *testing.T) {
	snap := hexPipe()
	solvingOn(t, snap, func(b solverBench) {
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")
		fg := addForceGroup(t, b, bore)

		fx := expectReported(t, b.book().Entries[0].Run.ViewValues, "force."+fg.ID+".force.total", "N")
		if math.Abs(fx.Value-flowtest.PipeForceX) > 1e-11 {
			t.Fatalf("got initial force along X = %g N, want %g N", fx.Value, flowtest.PipeForceX)
		}

		// Switch axis from X to Y: must start NO OpenFOAM program and update force along Y to 0.
		before := b.samples()
		b.key(panels.ForceAxisControl(fg.ID), "Y")
		b.rest()
		if got := b.samples(); got != before {
			t.Errorf("axis change started %d postProcess programs, want 0", got-before)
		}
		fy := expectReported(t, b.book().Entries[0].Run.ViewValues, "force."+fg.ID+".force.total", "N")
		if math.Abs(fy.Value) > 1e-12 {
			t.Errorf("got force along Y = %g N, want 0", fy.Value)
		}
		if !strings.Contains(fy.Definition, "along Y") {
			t.Errorf("got definition %q after axis change to Y, want 'along Y'", fy.Definition)
		}
		b.expectQuietLog()
	})
}

func TestAxisOfARoundFace(t *testing.T) {
	snap := hexPipeWithRoundAxis()
	solvingOn(t, snap, func(b solverBench) {
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")
		fg := addForceGroup(t, b, bore)
		b.pause(time.Second) // let geometry reading fetch the round face's CAD axis

		axisCtrl := b.control(panels.ForceAxisControl(fg.ID))
		if !slices.Contains(axisCtrl.Options, "Axis of face 1") {
			t.Fatalf("got axis options %q, want 'Axis of face 1'", axisCtrl.Options)
		}

		before := b.samples()
		b.key(panels.ForceAxisControl(fg.ID), "Axis of face 1")
		b.rest()
		if got := b.samples(); got != before {
			t.Errorf("choosing round face axis started %d programs, want 0", got-before)
		}
		updated := b.book().Entries[0].Views.Forces[0]
		expectNear(t, updated.AtM, [3]float64{0, 0.01, 0}, 1e-9)
		expectNear(t, updated.Axis, [3]float64{0, 0, 1}, 1e-9)

		// F = (+PipeForceX, 0, 0) N, M = 0, P = (0, 0.01, 0) m, a = (0, 0, 1) => moment = +0.01 * PipeForceX.
		mz := expectReported(t, b.book().Entries[0].Run.ViewValues, "force."+fg.ID+".moment.total", "N*m")
		wantMoment := 0.01 * flowtest.PipeForceX
		if math.Abs(mz.Value-wantMoment) > 1e-12 {
			t.Errorf("got moment about round face axis = %g N*m, want %g N*m", mz.Value, wantMoment)
		}
		b.expectQuietLog()
	})
}

func TestRowShowsItsDefinition(t *testing.T) {
	snap := hexPipe()
	solvingOn(t, snap, func(b solverBench) {
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")
		fg := addForceGroup(t, b, bore)

		// 1) Click a plan 2a value row (pressureDrop): shows definition below table with 0 saves.
		saves := b.saves()
		b.key(panels.ControlValues, "pressureDrop")
		def := b.control("valueDefinition")
		if !strings.Contains(def.Text, "Inlet 1") || !strings.Contains(def.Text, "Outlet 1") {
			t.Errorf("got pressureDrop definition %q, want Inlet 1 and Outlet 1", def.Text)
		}
		if b.saves() != saves {
			t.Errorf("selecting a table row performed %d saves, want 0", b.saves()-saves)
		}

		// 2) Click a force row on a document where saving fails (read-only): still shows definition with quiet log!
		b.desk.FailNext(wire.MethodDocumentsAddInterest, "read-only document")
		b.key(panels.ControlValues, "force."+fg.ID+".force.pressure")
		def = b.control("valueDefinition")
		if !strings.Contains(def.Text, "reference pressure of 0 Pa") {
			t.Errorf("got force definition %q, want reference pressure of 0 Pa", def.Text)
		}
		if b.saves() != saves {
			t.Errorf("selecting force row performed %d saves, want 0", b.saves()-saves)
		}
		b.expectQuietLog()
	})
}

func TestForceOfAStaleRunIsStale(t *testing.T) {
	snap := hexPipe()
	solvingOn(t, snap, func(b solverBench) {
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")
		fg := addForceGroup(t, b, bore)

		// Change inlet flow so the run becomes stale.
		b.key("value:inlet", "0.02")
		b.pause(time.Second)

		table := b.control(panels.ControlValues)
		for _, suffix := range []string{
			"force.total", "force.pressure", "force.viscous",
			"moment.total", "moment.pressure", "moment.viscous",
		} {
			key := "force." + fg.ID + "." + suffix
			i := slices.IndexFunc(table.TableRows, func(r wire.TableRow) bool { return r.Key == key })
			if i < 0 {
				t.Fatalf("missing row %q in table %+v", key, table.TableRows)
			}
			if state := table.TableRows[i].Cells[2]; state != "Stale" {
				t.Errorf("row %q: got state %q, want Stale", key, state)
			}
		}
		b.expectQuietLog()
	})
}

func TestDryFaceForceGroupIsMissingAndRemoveCleansUp(t *testing.T) {
	snap := hexPipe()
	solvingOn(t, snap, func(b solverBench) {
		b.press("Flow.Solve")
		b.expectTitle("Pressure, Pipe")
		// Outer face (F0002) is dry in the pipe mesh -> marked Missing without breaking readiness.
		fg := addForceGroup(t, b, outer)
		row, found := b.row(panels.ViewRow("S1", fg.ID))
		if !found || row.BadgeText != "Missing" || row.Status != types.BrowserStatusWarning || row.Tooltip == "" {
			t.Errorf("got dry force row %+v (found=%v), want Missing warning", row, found)
		}
		if state := b.control("state"); state.Title != "Ready" {
			t.Errorf("got study state %q, want Ready", state.Title)
		}

		// Add a valid force group, verify its rows appear, then remove it and verify cleanup.
		good := addForceGroup(t, b, bore)
		expectReported(t, b.book().Entries[0].Run.ViewValues, "force."+good.ID+".force.total", "N")
		b.press(panels.CommandRemoveView)
		if _, has := findReported(b.book().Entries[0].Run.ViewValues, "force."+good.ID+".force.total"); has {
			t.Error("force values stayed after removing the force group")
		}
		b.expectQuietLog()
	})
}
