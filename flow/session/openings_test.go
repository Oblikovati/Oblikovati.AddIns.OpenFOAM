// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"slices"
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
	"oblikovati.org/flow/flow/studybook"
)

// The keys of the faces of hexPipe. The host has keys with hex digits.
const (
	bore, outer = "0a", "0b"
	end0, end1  = "0c", "0d"
)

func hexPipe() domain.Snapshot {
	return withKeys(flowtest.PipeSnapshot(0.010, 0.014, 0.100, 16), bore, outer, end0, end1)
}

// waterEntry is a study of water without an opening.
func waterEntry() studybook.Entry {
	entry := studybook.Entry{Study: study.New("S1", "Pipe"), BodyKey: "pipe", Fluid: studybook.FluidChoice{Library: "Water", Celsius: 20}}
	entry.Study.Fluid = study.Fluid{Name: "Water", DensityKgM3: 998.2, KinematicViscosityM2S: 1e-6}
	return entry
}

// picking runs a test on a part whose study has no opening, with the clock of the test.
func picking(t *testing.T, snap domain.Snapshot, test func(b bench)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		desk := hosttest.NewDesk()
		desk.AddPart("Pipe", snap)
		b := startOn(t, desk)
		b.store(encoded(t, waterEntry()))
		b.command("Flow.Open")
		test(b)
		b.expectQuietLog()
	})
}

func (b bench) click(face string) {
	b.Helper()
	b.desk.ClickFace(face)
	b.flow.Settle()
}

// typeIn sets a control of the task panel, and waits for the end of the typing.
func (b bench) typeIn(control, text string) {
	b.Helper()
	b.desk.TypeInTaskPanel("flow.opening", control, text)
	b.flow.Settle()
	b.pause(time.Second)
}

func (b bench) end(accepted bool) {
	b.Helper()
	b.desk.EndTaskPanel("flow.opening", accepted)
	b.flow.Settle()
}

func (b bench) panel() wire.TaskPanelSpec {
	b.Helper()
	panel, open := b.desk.TaskPanel("flow.opening")
	if !open {
		b.Fatal("the task panel is not open")
	}
	return panel
}

// place gives the control with the opening of the clicked face.
func (b bench) place() wire.PanelControlSpec {
	b.Helper()
	found, ok := findControl(b.panel().Controls, "loop")
	if !ok {
		b.Fatal("the task panel has no opening")
	}
	return found
}

// expectProblem wants a disabled OK and this text, or an enabled OK for "".
func (b bench) expectProblem(want string) {
	b.Helper()
	panel := b.panel()
	found, _ := findControl(panel.Controls, "problem")
	if panel.OKDisabled != (want != "") || !strings.Contains(found.Text, want) {
		b.Errorf("got the problem %q (OK disabled: %v), want %q", found.Text, panel.OKDisabled, want)
	}
}

// expectNoTool wants no panel and no pick.
func (b bench) expectNoTool() {
	b.Helper()
	_, open := b.desk.TaskPanel("flow.opening")
	if pick, active := b.desk.Picking(); open || active && pick.PickID == "flow.opening" {
		b.Errorf("got an open panel: %v, and an active pick: %v, want none", open, active)
	}
}

func (b bench) onlyStudy() study.Study {
	b.Helper()
	entries := b.book().Entries
	if len(entries) != 1 {
		b.Fatalf("got %d studies, want 1", len(entries))
	}
	return entries[0].Study
}

func TestOneClickClosesAPipeEnd(t *testing.T) {
	picking(t, hexPipe(), func(b bench) {
		before := b.stored()
		b.command("Flow.AddInlet")
		if pick, active := b.desk.Picking(); !active || pick.PickID != "flow.opening" || !pick.Multi || !slices.Equal(pick.Accepts, []string{"face"}) {
			t.Errorf("got the pick %+v (active: %v), want faces for flow.opening", pick, active)
		}
		b.expectProblem("Click the face")
		b.click(end0)
		if got := b.place().Text; got != "9.81 mm" {
			t.Errorf("got the opening %q, want the bore", got)
		}
		b.expectProblem("Give a value")
		b.typeIn("value", "0.5")
		b.expectProblem("")
		saves := b.saves()
		b.end(true)
		b.expectInlet(end0, study.Quantity{Value: 0.5, Unit: "l/min"})
		if row, _ := b.row(panels.OpeningRow("S1", "L0001")); !row.Selected || row.Label != "Inlet 1" {
			t.Errorf("got the row %+v, want the new inlet selected", row)
		}
		if got := b.saves() - saves; got != 1 {
			t.Errorf("got %d saves, want one edit", got)
		}
		b.expectNoTool()
		b.desk.Undo()
		b.flow.Settle()
		if got := b.stored(); got != before {
			t.Errorf("got the studies %s after one undo, want those from before", got)
		}
	})
}

// expectInlet wants one inlet through the hole of an end face.
func (b bench) expectInlet(face string, value study.Quantity) {
	b.Helper()
	s := b.onlyStudy()
	if len(s.Openings) != 1 || len(s.Conditions) != 1 {
		b.Fatalf("got the openings %+v and the conditions %+v, want one of each", s.Openings, s.Conditions)
	}
	if o := s.Openings[0]; o.FaceKey != face || o.Loop != 1 || o.Witness == nil || o.Witness.Holes != 1 {
		b.Errorf("got the opening %+v, want loop 1 of the face with a witness", o)
	}
	if c := s.Conditions[0]; c.Kind != study.ConditionFlowRateInlet || c.Patch != "L0001" || c.Value != value {
		b.Errorf("got the condition %+v, want an inlet of %v", c, value)
	}
}

func TestTwoClicksMakeAReadyStudy(t *testing.T) {
	picking(t, hexPipe(), func(b bench) {
		b.addOpening("Flow.AddInlet", end0, "0.01")
		b.expectBadge(panels.StudyRow("S1"), "1 missing")
		if got := b.missing(); !slices.Equal(got, []string{"Add an outlet."}) {
			t.Errorf("got the texts %q with an inlet, want only the outlet", got)
		}
		b.addOpening("Flow.AddOutlet", end1, "")
		s := b.onlyStudy()
		if len(s.Conditions) != 2 || s.Conditions[1].Kind != study.ConditionPressureOutlet || s.Conditions[1].Value != (study.Quantity{Unit: "Pa"}) || s.Conditions[0].ID == s.Conditions[1].ID {
			t.Errorf("got the conditions %+v, want an inlet and an outlet with 0 Pa", s.Conditions)
		}
		b.pause(time.Second)
		b.expectBadge(panels.StudyRow("S1"), "Ready")
	})
}

// addOpening makes one opening. An empty value keeps the first one.
func (b bench) addOpening(command, face, value string) {
	b.Helper()
	b.command(command)
	b.click(face)
	if value != "" {
		b.typeIn("value", value)
	}
	b.expectProblem("")
	b.end(true)
}

func TestCancelLeavesNoTrace(t *testing.T) {
	for name, cancel := range map[string]func(b bench){
		"cancel": func(b bench) { b.end(false) },
		"escape": func(b bench) { b.desk.PressEscape(); b.flow.Settle() },
		"finish": func(b bench) { b.command("Flow.Finish") },
		"leave":  bench.leaveEnvironment,
		"other document": func(b bench) {
			b.desk.AddPart("Elbow", hexPipe())
			b.flow.Settle()
			b.expectNoTool()
			b.desk.Activate(1)
			b.flow.Settle()
		},
		"other study": func(b bench) {
			b.desk.SelectNode("flow.tree", panels.StudyRow("S2"))
			b.flow.Settle()
		},
	} {
		t.Run(name, func(t *testing.T) {
			picking(t, hexPipe(), func(b bench) {
				b.store(encoded(t, waterEntry(), named(waterEntry(), "S2", "Second")))
				before, saves := b.stored(), b.saves()
				b.command("Flow.AddInlet")
				b.click(end0)
				b.typeIn("value", "0.5")
				if _, drawn := b.desk.Graphics("flow.marks"); !drawn {
					t.Error("the opening shows no lid")
				}
				cancel(b)
				b.pause(time.Second)
				b.expectNoTool()
				if b.stored() != before || b.saves() != saves {
					t.Errorf("got the studies %s after %d saves, want no change", b.stored(), b.saves()-saves)
				}
				if _, drawn := b.desk.Graphics("flow.marks"); drawn {
					t.Error("the lid stays in the view")
				}
			})
		})
	}
}

func TestClosedPartEndsTheTool(t *testing.T) {
	picking(t, hexPipe(), func(b bench) {
		b.command("Flow.AddInlet")
		b.desk.CloseDocument(1)
		b.flow.Settle()
		b.expectNoTool()
		b.expectOpen(false)
	})
}

func TestShutdownRemovesTheTool(t *testing.T) {
	picking(t, hexPipe(), func(b bench) {
		b.command("Flow.AddInlet")
		b.click(end0)
		b.desk.SelectNode("flow.tree", panels.WallsRow("S1"))
		b.flow.Settle()
		b.flow.Shutdown()
		b.expectNoTool()
		if _, drawn := b.desk.Graphics("flow.marks"); drawn {
			t.Error("the marks stay in the view")
		}
		if faces, exists := b.desk.Highlighted("flow.selection"); exists {
			t.Errorf("the outline of %q stays in the view", faces)
		}
	})
}

func TestPickOfAnotherAddInEndsTheTool(t *testing.T) {
	picking(t, hexPipe(), func(b bench) {
		b.command("Flow.AddInlet")
		if _, err := b.host.Interaction().BeginPick(wire.BeginPickArgs{PickID: "cam.stock", Accepts: []string{"face"}}); err != nil {
			t.Fatal(err)
		}
		b.flow.Settle()
		b.expectNoTool()
		if pick, active := b.desk.Picking(); !active || pick.PickID != "cam.stock" {
			t.Errorf("got the pick %+v (active: %v), want that of the other add-in", pick, active)
		}
		b.click(end0) // a face for the other add-in
		if len(b.onlyStudy().Openings) != 0 {
			t.Error("the click for a different add-in made an opening")
		}
	})
}

// The end of the first pick comes as an event after the second tool started.
func TestOwnEndOfAPickKeepsTheNextTool(t *testing.T) {
	picking(t, hexPipe(), func(b bench) {
		b.command("Flow.AddInlet")
		var late [][]byte
		b.desk.OnEvent(func(raw []byte) {
			if strings.Contains(string(raw), "viewport.picked") {
				late = append(late, raw)
				return
			}
			b.flow.Notify(raw)
		})
		b.end(false)
		b.command("Flow.AddOutlet")
		b.desk.OnEvent(b.flow.Notify)
		if len(late) != 1 {
			t.Fatalf("got %d late events, want the end of the first pick", len(late))
		}
		b.flow.Notify(late[0])
		b.flow.Settle()
		if got := b.panel().Title; got != "Add outlet" {
			t.Errorf("got the panel %q, want that of the outlet", got)
		}
		b.desk.PressEscape()
		b.flow.Settle()
		b.expectNoTool()
	})
}

func TestSecondToolReplacesTheFirst(t *testing.T) {
	picking(t, hexPipe(), func(b bench) {
		b.command("Flow.AddInlet")
		b.click(end0)
		b.command("Flow.AddOutlet")
		if got := b.panel().Title; got != "Add outlet" {
			t.Errorf("got the panel %q, want that of the outlet", got)
		}
		b.expectProblem("Click the face")
		b.click(end1)
		b.end(true)
		if s := b.onlyStudy(); len(s.Openings) != 1 || s.Openings[0].FaceKey != end1 {
			t.Errorf("got the openings %+v, want only the outlet", s.Openings)
		}
	})
}

func TestSecondConditionOnOneOpeningIsRefused(t *testing.T) {
	picking(t, hexPipe(), func(b bench) {
		b.addOpening("Flow.AddInlet", end0, "0.5")
		before := b.stored()
		b.command("Flow.AddOutlet")
		b.click(end0)
		b.expectProblem("has a condition already")
		if got := len(b.marks("triangles")); got != 2 {
			t.Errorf("got %d shapes, want only the lid and the arrow of the inlet", got)
		}
		b.click(bore) // the other end is free
		b.expectProblem("")
		list := b.place()
		taken := slices.DeleteFunc(slices.Clone(list.Options), func(one string) bool { return one == list.Value })
		b.typeIn("loop", taken[0])
		b.expectProblem("has a condition already")
		b.end(false)
		if b.stored() != before {
			t.Errorf("got the studies %s, want no change", b.stored())
		}
	})
}

// An opening can lose its condition in a different program. A new pick repairs it.
func TestOpeningWithoutAConditionGetsOne(t *testing.T) {
	picking(t, hexPipe(), func(b bench) {
		entry := waterEntry()
		entry.Study.AddOpening(end0, 1)
		b.store(encoded(t, entry))
		b.addOpening("Flow.AddOutlet", end0, "")
		if s := b.onlyStudy(); len(s.Openings) != 1 || len(s.Conditions) != 1 || s.Conditions[0].Patch != "L0001" || s.Openings[0].Witness == nil {
			t.Errorf("got the openings %+v and the conditions %+v, want one of each", s.Openings, s.Conditions)
		}
	})
}

func TestToolNeedsAStudy(t *testing.T) {
	b := newBench(t)
	b.command("Flow.AddInlet")
	b.expectStatus("Open a part to use Flow.")
	b.command("Flow.Open")
	b.command("Flow.AddInlet")
	b.expectStatus("Select a study in the tree.")
	b.expectNoTool()
	b.expectQuietLog()
}

// The keys come faster than the panel. A panel that Flow sends between them would remove a key.
func TestPanelWaitsForTheEndOfTheTyping(t *testing.T) {
	picking(t, hexPipe(), func(b bench) {
		b.command("Flow.AddInlet")
		b.click(end0)
		sent := count(b.desk.Calls(), wire.MethodTaskPanelUpdate)
		for _, text := range []string{"0", "0.", "0.5"} {
			b.desk.TypeInTaskPanel("flow.opening", "value", text)
			b.pause(100 * time.Millisecond)
		}
		if got := count(b.desk.Calls(), wire.MethodTaskPanelUpdate); got != sent {
			t.Errorf("got %d new panels while the user types, want none", got-sent)
		}
		b.pause(time.Second)
		b.expectProblem("")
		b.typeIn("value", "0,5")
		b.expectProblem("with a point")
	})
}

// OK can come before the panel knows that the last text is wrong.
func TestOKWithAWrongValueOpensThePanelAgain(t *testing.T) {
	picking(t, hexPipe(), func(b bench) {
		b.command("Flow.AddInlet")
		b.click(end0)
		b.typeIn("value", "0.5")
		b.desk.TypeInTaskPanel("flow.opening", "value", "0.5x")
		b.end(true)
		b.expectProblem("with a point")
		if got := len(b.onlyStudy().Openings); got != 0 {
			t.Errorf("got %d openings with a wrong value, want none", got)
		}
		b.typeIn("value", "0.7")
		b.end(true)
		if s := b.onlyStudy(); len(s.Conditions) != 1 || s.Conditions[0].Value.Value != 0.7 {
			t.Errorf("got the conditions %+v, want the correct value", s.Conditions)
		}
	})
}

func TestFailedPickLeavesNoPanel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		b.store(encoded(t, waterEntry()))
		b.command("Flow.Open")
		b.desk.FailNext(wire.MethodInteractionBeginPick, "expected a live viewport window")
		b.command("Flow.AddInlet")
		b.expectNoTool()
		b.expectStatus("expected a live viewport window")
	})
}

// The event of an undo can come after OK. The new opening must not bring the old studies back.
func TestOKKeepsAnUndoWhoseEventIsLate(t *testing.T) {
	picking(t, hexPipe(), func(b bench) {
		b.addOpening("Flow.AddInlet", end0, "0.5")
		b.command("Flow.AddOutlet")
		b.click(end1)
		b.desk.OnEvent(func([]byte) {})
		b.desk.Undo()
		b.desk.OnEvent(b.flow.Notify)
		b.end(true)
		if s := b.onlyStudy(); len(s.Openings) != 1 || s.Openings[0].FaceKey != end1 {
			t.Errorf("got the openings %+v, want only the outlet", s.Openings)
		}
	})
}
