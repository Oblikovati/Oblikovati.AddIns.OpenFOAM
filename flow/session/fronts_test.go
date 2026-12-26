// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/hosttest"
	"oblikovati.org/flow/flow/panels"
)

// The keys of the faces of hexStepped, in the order of the snapshot.
const (
	portEnd, stepOuter, chamberEnd = "0a", "0b", "0c"
	chamber, step, port            = "0d", "0e", "0f"
)

const textInPart = "does not calculate the flow there"

func hexStepped() domain.Snapshot {
	snap := withKeys(flowtest.SteppedSnapshot(16), portEnd, stepOuter, chamberEnd, chamber, step, port)
	snap.BodyKey = "pipe"
	return snap
}

// mirrored is the same part with its port at the far end along x.
func mirrored(snap domain.Snapshot) domain.Snapshot {
	for _, f := range snap.Faces {
		for i, v := range f.Vertices {
			f.Vertices[i] = domain.Point{0.100 - v[0], v[1], v[2]}
		}
		for i, t := range f.Triangles {
			f.Triangles[i] = [3]int{t[0], t[2], t[1]}
		}
	}
	return snap
}

func (b bench) expectNotice(want bool) {
	b.Helper()
	found, shown := findControl(b.panel().Controls, "notice")
	if shown != want || shown && !strings.Contains(found.Text, textInPart) {
		b.Errorf("got the warning %q (shown: %v), want one: %v", found.Text, shown, want)
	}
}

// Both ends of the port have one diameter. The end in the chamber is not the first choice, also
// when it is the first one in the list.
func TestFirstChoiceIsTheEndOfTheChannel(t *testing.T) {
	upright := domain.Point{0, 0, 1}
	for name, c := range map[string]struct {
		snap  domain.Snapshot
		first string // the number in the list
	}{
		"port first": {hexStepped(), "1: "}, "chamber first": {mirrored(hexStepped()), "2: "},
		"at 150 degrees": {flowtest.Tilted(hexStepped(), upright, 150), "2: "},
		"at 210 degrees": {flowtest.Tilted(hexStepped(), upright, 210), "2: "},
	} {
		t.Run(name, func(t *testing.T) {
			picking(t, c.snap, func(b bench) {
				b.command("Flow.AddInlet")
				b.click(port)
				place := b.place()
				if len(place.Options) != 2 || !strings.HasPrefix(place.Value, c.first) {
					t.Fatalf("got the opening %q of %q, want number %q", place.Value, place.Options, c.first)
				}
				b.expectNotice(false)
				b.typeIn("value", "0.01")
				b.end(true)
				if o := b.onlyStudy().Openings[0]; o.FaceKey != portEnd {
					t.Errorf("got the opening %+v, want the end of the port", o)
				}
			})
		})
	}
}

// The user can want only this part of the channel, so the run is permitted, and each place tells
// what it leaves out.
func TestPartInFrontOfAnOpeningIsTold(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk, c := hosttest.NewDesk(), solverComputer(t)
		desk.AddPart("Pipe", hexStepped())
		b := solverBench{startWith(t, desk, c), c.runner}
		b.store(encoded(t, waterEntry()))
		b.command("Flow.Open")
		b.addOpening("Flow.AddInlet", portEnd, "0.01")
		b.command("Flow.AddOutlet")
		b.click(step)
		b.expectNotice(true)
		b.expectProblem("")
		b.end(true)
		b.pause(time.Second)
		b.expectBadge(panels.OpeningRow("S1", "L0001"), "Ready")
		b.expectBadge(panels.OpeningRow("S1", "L0002"), "1 warning")
		b.expectBadge(pipeRow, "Ready")
		if notice := b.control("notice.L0002"); !strings.Contains(notice.Text, textInPart) {
			t.Errorf("got the text %q at the opening, want the warning", notice.Text)
		}
		b.press("Flow.Solve")
		b.expectStarts(1)
		b.pause(time.Second)
		if text := b.control("warnings").Text; !strings.Contains(text, "The space in front of Outlet 1") || !strings.Contains(text, textInPart) {
			t.Errorf("got the warnings %q of the result, want that of the outlet", text)
		}
	})
}

// A body that is the fluid ends at its faces, so it has no space in front of an opening.
func TestNoticeIsOnlyForTheSpaceInAPart(t *testing.T) {
	entry := waterEntry()
	entry.Study.AddOpening(portEnd, 1)
	entry.Study.AddOpening(step, 1)
	synctest.Test(t, func(t *testing.T) {
		desk := hosttest.NewDesk()
		desk.AddPart("Pipe", hexStepped())
		b := startOn(t, desk)
		b.store(encoded(t, entry))
		b.command("Flow.Open")
		if got, _ := b.row(panels.OpeningRow("S1", "L0002")); !strings.Contains(got.Tooltip, textInPart) {
			t.Errorf("got the tooltip %q, want the warning", got.Tooltip)
		}
		b.key("domain", "The body")
		b.pause(time.Second)
		if got, _ := b.row(panels.OpeningRow("S1", "L0002")); got.Tooltip != "" {
			t.Errorf("got the tooltip %q for a body that is the fluid, want none", got.Tooltip)
		}
	})
}
