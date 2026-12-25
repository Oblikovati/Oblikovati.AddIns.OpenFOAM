// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"math"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/hosttest"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
)

// plate is a part with the faces of a pipe and a face with holes of 6 mm and 2 mm.
func plate() domain.Snapshot {
	snap := hexPipe()
	face := flowtest.PlateWithHoles(1, 3)
	face.Key = "0e"
	snap.Faces = append(snap.Faces, face)
	return snap
}

func TestFaceWithTwoHolesAsks(t *testing.T) {
	picking(t, plate(), func(b bench) {
		b.command("Flow.AddOutlet")
		b.click("0e")
		list := b.place()
		if len(list.Options) != 2 || !strings.HasPrefix(list.Options[0], "1: 5.9") || !strings.HasPrefix(list.Options[1], "2: 1.9") || list.Value != list.Options[0] {
			t.Fatalf("got the list %q with %q, want the largest first and selected", list.Options, list.Value)
		}
		large := b.lidWidth()
		b.typeIn("loop", list.Options[1])
		if small := b.lidWidth(); math.Abs(large-0.6) > 0.01 || math.Abs(small-0.2) > 0.01 {
			t.Errorf("got lids of %g cm and %g cm, want 0.6 and 0.2", large, small)
		}
		b.end(true)
		if s := b.onlyStudy(); len(s.Openings) != 1 || s.Openings[0].Loop != 2 {
			t.Errorf("got the openings %+v, want the second one", s.Openings)
		}
	})
}

// A click on the wall in the bore has two ends of one size.
func TestWallOfTheBoreOffersBothEnds(t *testing.T) {
	picking(t, hexPipe(), func(b bench) {
		b.command("Flow.AddOutlet")
		b.click(bore)
		list := b.place()
		if len(list.Options) != 2 || list.Options[0] != "1: 9.81 mm" || list.Options[1] != "2: 9.81 mm" {
			t.Fatalf("got the list %q, want both ends", list.Options)
		}
		b.typeIn("loop", list.Options[1])
		b.end(true)
		if o := b.onlyStudy().Openings; len(o) != 1 || o[0].Loop != 1 || o[0].FaceKey != end0 && o[0].FaceKey != end1 {
			t.Errorf("got the openings %+v, want the hole of an end face", o)
		}
	})
}

func TestFluidBodyTakesTheFaceItself(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		snap := withKeys(flowtest.FluidCylinder(0.010, 0.050, 16), "1a", "1b", "1c")
		snap.BodyKey = "pipe"
		desk := hosttest.NewDesk()
		desk.AddPart("Pipe", snap)
		b := startOn(t, desk)
		entry := waterEntry()
		entry.Study.Domain = study.DomainFluidBody
		entry.Study.BindFace("1b") // for example from a run before the opening
		b.store(encoded(t, entry))
		b.command("Flow.Open")
		b.command("Flow.AddOutlet")
		b.click("1a")
		b.expectProblem("looks to all sides")
		b.click("1b")
		if got := b.place().Text; !strings.HasPrefix(got, "Complete face, 9.8") {
			t.Errorf("got the opening %q, want the face", got)
		}
		b.end(true)
		s := b.onlyStudy()
		if len(s.Openings) != 1 || s.Openings[0].Loop != 0 || len(s.Faces) != 0 {
			t.Errorf("got the openings %+v and the walls %+v, want the face only as an opening", s.Openings, s.Faces)
		}
		b.expectQuietLog()
	})
}

func TestFaceWithoutAnOpeningIsAProblem(t *testing.T) {
	picking(t, hexPipe(), func(b bench) {
		b.command("Flow.AddOutlet")
		b.click(end0)
		b.expectProblem("")
		b.click(outer)
		b.expectProblem("no opening in this face")
		b.click(end0) // the user can try again
		b.expectProblem("")
	})
}

func TestRimThatIsNotFlatIsAProblem(t *testing.T) {
	snap := hexPipe()
	saddle := flowtest.Saddle()
	saddle.Key = "0f"
	snap.Faces = append(snap.Faces, saddle)
	picking(t, snap, func(b bench) {
		b.command("Flow.AddOutlet")
		b.click("0f")
		b.expectProblem("is not flat")
		b.expectProblem("use a fluid body for this opening")
	})
}

func TestPickOnAnotherBodyIsAProblem(t *testing.T) {
	picking(t, hexPipe(), func(b bench) {
		b.desk.AddSolid(1, withBody(withKeys(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16), "3a", "3b", "3c", "3d"), "second"))
		b.pause(time.Second)
		before := b.stored()
		b.command("Flow.AddOutlet")
		b.click("3c")
		b.expectProblem("different body")
		b.end(false)
		if b.stored() != before {
			t.Error("the pick on a different body changed the study")
		}
	})
}

func withBody(snap domain.Snapshot, key string) domain.Snapshot {
	snap.BodyKey = key
	return snap
}

func deskWithTheHexPipe() *hosttest.Desk {
	desk := hosttest.NewDesk()
	desk.AddPart("Pipe", hexPipe())
	return desk
}

func TestFaceThatCannotBeReadIsAProblem(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := startOn(t, deskWithTheHexPipe())
		b.store(encoded(t, waterEntry()))
		b.command("Flow.Open")
		b.command("Flow.AddOutlet")
		b.desk.FailNext(wire.MethodBodyCalculateFacets, "no facets")
		b.click(end0)
		b.expectProblem("cannot read this face")
		b.expectStatus("no facets")
		b.click(end0)
		b.expectProblem("")
	})
}

// A click during the reading of the face before it wins.
func TestLastClickWins(t *testing.T) {
	picking(t, plate(), func(b bench) {
		b.command("Flow.AddOutlet")
		b.desk.ClickFace("0e")
		b.click(end0)
		if got := b.place().Text; got != "9.81 mm" {
			t.Errorf("got the opening %q, want that of the last click", got)
		}
	})
}

// The part can change while the panel is open.
func TestOpenToolFollowsThePart(t *testing.T) {
	picking(t, hexPipe(), func(b bench) {
		b.command("Flow.AddOutlet")
		b.click(end0)
		b.desk.ReplaceGeometry(1, withKeys(widerPipe(), bore, outer, end0, end1))
		b.pause(time.Second)
		if got := b.place().Text; got != "11.8 mm" {
			t.Errorf("got the opening %q, want the wider bore", got)
		}
		b.desk.ReplaceGeometry(1, withKeys(widerPipe(), bore, outer, "9c", end1))
		b.pause(time.Second)
		b.expectProblem("not in the part any more")
	})
}

// Flow holds the panel back while the user types. The marks must know the new face at once.
func TestClickDuringTheTypingShowsTheNewFace(t *testing.T) {
	picking(t, hexPipe(), func(b bench) {
		b.command("Flow.AddInlet")
		b.click(end0)
		b.desk.TypeInTaskPanel("flow.opening", "value", "0.5")
		b.click(end1)
		if got := len(b.marks("triangles")); got != 2 {
			t.Errorf("got %d shapes during the typing, want the lid and the arrow of the new face", got)
		}
		b.pause(time.Second)
		b.expectProblem("")
		if b.panel().OKDisabled {
			return
		}
		b.end(true)
		if o := b.onlyStudy().Openings; len(o) != 1 || o[0].FaceKey != end1 {
			t.Errorf("got the openings %+v, want the face of the last click", o)
		}
	})
}

// The face goes away while the user types its value.
func TestFaceGoesAwayDuringTheTyping(t *testing.T) {
	picking(t, hexPipe(), func(b bench) {
		b.command("Flow.AddInlet")
		b.click(end0)
		b.desk.ReplaceGeometry(1, withKeys(widerPipe(), bore, outer, "9c", end1))
		b.pause(300 * time.Millisecond)
		b.desk.TypeInTaskPanel("flow.opening", "value", "0.5")
		b.pause(300 * time.Millisecond) // the part is read, and the pause of the key goes on
		if _, drawn := b.desk.Graphics("flow.marks"); drawn {
			t.Error("the lid of a face that is not there stays in the view")
		}
		b.pause(time.Second)
		b.expectProblem("not in the part any more")
	})
}

// dividedPipe has two faces at each end, as after two extrusions or a split of the face.
func dividedPipe() domain.Snapshot {
	return withKeys(flowtest.Halved(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16), "end-0", "end-1"), bore, outer, "8a", "8b", "8c", "8d")
}

func TestPipeWithDividedEndsIsReadyAfterTwoClicks(t *testing.T) {
	picking(t, dividedPipe(), func(b bench) {
		b.addOpening("Flow.AddInlet", "8a", "0.01")
		b.addOpening("Flow.AddOutlet", "8d", "")
		b.pause(time.Second)
		s := b.onlyStudy()
		if len(s.Openings) != 2 || s.Openings[0].FaceKey != bore || s.Openings[1].FaceKey != bore || s.Openings[0].Loop == s.Openings[1].Loop {
			t.Errorf("got the openings %+v, want the two ends of the bore", s.Openings)
		}
		b.expectBadge(panels.StudyRow("S1"), "Ready")
		b.command("Flow.AddOutlet")
		b.click("8b") // the second half of the first ring
		b.expectProblem("has a condition already")
	})
}

// The bore has two ends for the fluid in the part, and is no opening of a body that is the fluid.
func TestDomainDecidesWhatTheFaceMeans(t *testing.T) {
	picking(t, dividedPipe(), func(b bench) {
		b.command("Flow.AddOutlet")
		b.click(bore)
		b.expectProblem("")
		b.key("domain", "The body")
		b.pause(time.Second)
		b.expectProblem("looks to all sides")
	})
}
