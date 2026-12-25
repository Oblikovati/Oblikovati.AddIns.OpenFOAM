// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"oblikovati.org/api/client"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/hostlink"
	"oblikovati.org/flow/flow/hosttest"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

// freshRun gives the entry a run on the part as it is now in the desk.
func freshRun(t *testing.T, desk *hosttest.Desk, e studybook.Entry) studybook.Entry {
	t.Helper()
	snap, err := hostlink.New(desk).ReadForStudy(e.Study, e.BodyKey)
	if err != nil {
		t.Fatal(err)
	}
	e.Run = &studybook.RunSummary{StudyDigest: e.Study.Digest(), Fingerprint: snap.Fingerprint(), Outcome: pipeline.Complete}
	return e
}

// solved runs a test on a part whose study has a result, with the clock of the test.
func solved(t *testing.T, test func(b bench)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		b.store(encoded(t, freshRun(t, b.desk, pipeEntry())))
		b.command("Flow.Open")
		b.expectBadge(panels.StudyRow("S1"), "Complete")
		test(b)
		b.expectQuietLog()
	})
}

func (b bench) expectBadge(row, want string) {
	b.Helper()
	if got, shown := b.row(row); !shown || got.BadgeText != want {
		b.Errorf("got the badge %q of the row %s (shown: %v), want %q", got.BadgeText, row, shown, want)
	}
}

func (b bench) readings() int { return count(b.desk.Calls(), wire.MethodBodyRangeBox) }

func widerPipe() domain.Snapshot { return flowtest.PipeSnapshot(0.012, 0.014, 0.100, 16) }

func TestChangedPartIsStale(t *testing.T) {
	solved(t, func(b bench) {
		before := b.readings()
		for range 3 { // for example the steps of a parameter
			b.desk.ReplaceGeometry(1, widerPipe())
			b.pause(300 * time.Millisecond)
		}
		if got := b.readings() - before; got != 0 {
			t.Errorf("got %d readings while the part changes, want none", got)
		}
		b.pause(200 * time.Millisecond)
		if got := b.readings() - before; got != 1 {
			t.Errorf("got %d readings after the last change, want 1", got)
		}
		b.expectBadge(panels.StudyRow("S1"), "Stale")
		b.desk.ReplaceGeometry(1, flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16))
		b.pause(time.Second)
		b.expectBadge(panels.StudyRow("S1"), "Complete")
	})
}

func TestNewColorIsNotStale(t *testing.T) {
	solved(t, func(b bench) {
		b.desk.Recolor(1)
		b.pause(time.Second)
		b.expectBadge(panels.StudyRow("S1"), "Complete")
	})
}

func TestOwnSaveIsNotStale(t *testing.T) {
	solved(t, func(b bench) {
		b.menu(panels.StudyRow("S1"), "copy")
		b.desk.SelectNode("flow.tree", panels.StudyRow("S1"))
		b.flow.Settle()
		before := b.readings()
		b.key("name", "Pipe at 20 °C")
		b.pause(time.Minute)
		if got := b.readings() - before; got != 0 {
			t.Errorf("got %d readings after a save of Flow, want none", got)
		}
	})
}

func TestChangedStudyIsStale(t *testing.T) {
	solved(t, func(b bench) {
		b.key("cells", "9")
		b.pause(time.Second)
		b.expectBadge(panels.StudyRow("S1"), "Stale")
		b.desk.Undo()
		b.pause(time.Second)
		b.expectBadge(panels.StudyRow("S1"), "Complete")
	})
}

// The part can change while the workbench is closed, or a different part is in front.
func TestPartThatChangedBehindIsStale(t *testing.T) {
	solved(t, func(b bench) {
		b.command("Flow.Finish")
		b.desk.ReplaceGeometry(1, widerPipe())
		b.command("Flow.Open")
		b.expectBadge(panels.StudyRow("S1"), "Stale")
	})
}

func TestLostFaceIsAFindingOfItsOpening(t *testing.T) {
	solved(t, func(b bench) {
		changed := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16)
		changed.Faces[3].Key = "end-new"
		b.desk.ReplaceGeometry(1, changed)
		b.pause(time.Second)
		b.expectBadge(panels.OpeningRow("S1", "L0002"), "1 missing")
		b.expectBadge(panels.OpeningRow("S1", "L0001"), "Ready")
		b.expectBadge(panels.StudyRow("S1"), "1 missing")
		if got := b.missing(); len(got) != 1 || !strings.HasPrefix(got[0], "Outlet 1: The face is not in the part") {
			t.Errorf("got the texts %q, want the lost face of the outlet", got)
		}
	})
}

func TestLostInletIsOneFinding(t *testing.T) {
	solved(t, func(b bench) {
		changed := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16)
		changed.Faces[2].Key = "end-new"
		b.desk.ReplaceGeometry(1, changed)
		b.pause(time.Second)
		if got := b.missing(); len(got) != 1 || !strings.HasPrefix(got[0], "Inlet 1: The face is not in the part") {
			t.Errorf("got the texts %q, want only the lost face of the inlet", got)
		}
	})
}

func TestWallOfALostFaceIsAFinding(t *testing.T) {
	entry := pipeEntry()
	entry.Study.Conditions = append(entry.Study.Conditions, study.Condition{ID: "slip", Kind: study.ConditionSlipWall, Patch: "F0002"})
	synctest.Test(t, func(t *testing.T) {
		b := openWith(t, entry)
		b.expectBadge("study/S1/walls", "Ready")
		changed := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16)
		changed.Faces[1].Key = "outer-new"
		b.desk.ReplaceGeometry(1, changed)
		b.pause(time.Second)
		b.expectBadge("study/S1/walls", "1 missing")
		b.expectBadge("study/S1/openings", "Ready")
	})
}

// A face that lost its hole has no opening any more, also for a study without a witness.
func TestClosedHoleIsAFinding(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := openWith(t, pipeEntry())
		solid := flowtest.FluidCylinder(0.014, 0.100, 16)
		solid.BodyKey = "pipe"
		b.desk.ReplaceGeometry(1, solid)
		b.pause(time.Second)
		if got := b.missing(); len(got) != 2 || !strings.Contains(got[0], "holes of the face changed") || !strings.Contains(got[1], "holes of the face changed") {
			t.Errorf("got the texts %q, want one for each opening", got)
		}
	})
}

func TestLostBodyIsAFinding(t *testing.T) {
	solved(t, func(b bench) {
		b.desk.ReplaceGeometry(1, flowtest.FluidCylinder(0.010, 0.100, 16))
		b.pause(time.Second)
		if got := b.missing(); len(got) != 1 || !strings.HasPrefix(got[0], "The body of this study") {
			t.Errorf("got the texts %q, want only the lost body", got)
		}
		if body := b.control("body"); body.Value != "" || len(body.Options) != 1 {
			t.Errorf("got the body %q of %q, want no choice of the new one", body.Value, body.Options)
		}
		b.key("body", "Solid1")
		if got := b.missing(); len(got) != 2 {
			t.Errorf("got the texts %q in the new body, want those of its faces", got)
		}
	})
}

func TestSizesOfTheOpenings(t *testing.T) {
	inTime(t, func(b bench) {
		for id, want := range map[string]string{"diameter.L0001": "9.81 mm", "speed.L0001": "2.05 mm/s", "reynolds.L0001": "20.1 ", "reynolds.L0002": "not known "} {
			if got := b.control(id); got.Value+" "+got.Unit != want {
				t.Errorf("%s: got %q, want %q", id, got.Value+" "+got.Unit, want)
			}
		}
		if got := b.control("estimate").Value; !strings.HasPrefix(got, "at most ") {
			t.Errorf("got the estimate %q, want a number", got)
		}
		b.key("value:inlet", "5")
		b.pause(time.Second)
		if got := b.missing(); len(got) != 1 || !strings.Contains(got[0], "not laminar") {
			t.Errorf("got the texts %q, want the Reynolds number", got)
		}
	})
}

func TestEstimateFollowsTheMesh(t *testing.T) {
	inTime(t, func(b bench) {
		before, readings := b.control("estimate").Value, b.readings()
		b.key("cells", "20")
		b.pause(time.Second)
		if got := b.control("estimate").Value; got == before || got == "not known" || b.readings() != readings {
			t.Errorf("got the estimate %q after %q and %d readings, want a new number without a reading", got, before, b.readings()-readings)
		}
		b.key("cells", "200")
		b.pause(time.Second)
		if got := b.missing(); len(got) != 1 || !strings.Contains(got[0], "too many cells") {
			t.Errorf("got the texts %q, want the size of the mesh", got)
		}
		b.key("cells", "1")
		b.pause(time.Second)
		if got := b.missing(); len(got) != 1 || !strings.Contains(got[0], "give 4 to 200") {
			t.Errorf("got the texts %q, want only the range", got)
		}
	})
}

// The host reads the part in front. A reading during a change of the document can thus have
// the faces of the wrong part.
func TestReadingOfAnotherDocumentIsDropped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := deskWithAPart()
		gate := make(chan struct{})
		c := &computer{files: map[string]string{}, root: t.TempDir()}
		flow, log := newSession(gatedHost{desk, wire.MethodBodyRangeBox, gate}, c)
		desk.OnEvent(flow.Notify)
		flow.Start()
		flow.Settle()
		t.Cleanup(flow.Shutdown)
		b := bench{t, desk, flow, log, client.New(desk), c}
		b.store(encoded(t, freshRun(t, desk, pipeEntry())))
		if _, err := b.host.Commands().Execute("Flow.Open"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		desk.AddPart("Wide", widerPipe())
		synctest.Wait()
		close(gate)
		flow.Settle()
		desk.Activate(1)
		b.pause(time.Second)
		b.expectBadge(panels.StudyRow("S1"), "Complete")
		b.expectQuietLog()
	})
}

func TestFailedReadingIsToldOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		b.store(encoded(t, pipeEntry()))
		b.desk.FailNext(wire.MethodBodyRangeBox, "no answer")
		b.command("Flow.Open")
		b.expectStatus("no answer")
		b.pause(time.Minute)
		if got := b.readings(); got != 1 {
			t.Errorf("got %d readings, want no repetition without a change", got)
		}
		b.desk.Recolor(1)
		b.pause(time.Second)
		if got := b.control("diameter.L0001").Value; got == "not known" {
			t.Error("the size is not known after a good reading")
		}
	})
}
