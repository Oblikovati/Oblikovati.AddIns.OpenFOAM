// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
)

// inTime runs a test with a clock that goes on only when all work waits.
func inTime(t *testing.T, test func(b bench)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) { test(openWith(t, pipeEntry())) })
}

// key is one key of the user: the control has this text after it.
func (b bench) key(control, text string) {
	b.Helper()
	if _, err := b.host.DockableWindows().SetValue("flow.inspector", control, text); err != nil {
		b.Fatal(err)
	}
	b.flow.Settle()
}

func (b bench) pause(length time.Duration) {
	time.Sleep(length)
	synctest.Wait()
	b.flow.Settle()
}

func (b bench) saves() int { return count(b.desk.Calls(), wire.MethodDocumentsAddInterest) }

func (b bench) inlet() study.Quantity { return b.book().Entries[0].Study.Conditions[0].Value }

func TestTypingMakesOneUndoStep(t *testing.T) {
	inTime(t, func(b bench) {
		before, saves := b.inlet(), b.saves()
		for _, text := range []string{"2", "2.", "2.5"} {
			b.key("value:inlet", text)
			b.pause(300 * time.Millisecond)
		}
		if got := b.saves() - saves; got != 0 {
			t.Errorf("got %d saves while the user types, want none", got)
		}
		b.pause(100 * time.Millisecond)
		if got := b.saves() - saves; got != 1 || b.inlet().Value != 2.5 {
			t.Errorf("got %d saves and the value %v, want 1 and 2.5", got, b.inlet().Value)
		}
		b.desk.Undo()
		b.flow.Settle()
		if got := b.inlet(); got != before {
			t.Errorf("got %+v after one undo, want %+v", got, before)
		}
		if shown := b.control("value:inlet").Value; shown == "2.5" {
			t.Error("the inspector shows the value from before the undo")
		}
		b.expectQuietLog()
	})
}

func TestPartialNumberKeepsTheStudy(t *testing.T) {
	inTime(t, func(b bench) {
		before := b.stored()
		for _, text := range []string{"2", "2,", "2,5"} {
			b.key("value:inlet", text)
		}
		b.pause(time.Second)
		if b.stored() != before {
			t.Errorf("got the studies %s, want no change", b.stored())
		}
		shown := b.control("value:inlet")
		if want := `"2,5": expected a number with a point, for example 2.5`; shown.Value != "2,5" || shown.ValidationText != want {
			t.Errorf("got the text %q and the message %q, want the text of the user and %q", shown.Value, shown.ValidationText, want)
		}
		if row, _ := b.row(panels.StudyRow("S1")); row.BadgeText != "1 missing" {
			t.Errorf("got the badge %q, want 1 missing", row.BadgeText)
		}
		b.key("value:inlet", "2.5")
		b.pause(time.Second)
		if shown := b.control("value:inlet"); shown.ValidationText != "" || b.inlet().Value != 2.5 {
			t.Errorf("got the message %q and the value %v after the correction", shown.ValidationText, b.inlet().Value)
		}
	})
}

// A window that comes during the typing could put an old text into the field.
func TestWindowIsNotSentWhileTheUserTypes(t *testing.T) {
	inTime(t, func(b bench) {
		windows := func() int { return count(b.desk.Calls(), wire.MethodDockableWindowsSet) }
		before := windows()
		for _, text := range []string{"0", "0.", "0.5", "0.50"} {
			b.key("value:inlet", text)
		}
		b.desk.Recolor(1)
		b.flow.Settle()
		if got := windows() - before; got != 0 {
			t.Errorf("got %d windows during the typing, want none", got)
		}
		b.pause(time.Second)
		if got := windows() - before; got != 1 || b.control("value:inlet").Value != "0.50" {
			t.Errorf("got %d windows and the text %q, want 1 and the form of the user", got, b.control("value:inlet").Value)
		}
	})
}

func TestEachReasonToSaveAtOnce(t *testing.T) {
	for name, act := range map[string]func(b bench){
		"another control": func(b bench) { b.key("cells", "9") },
		"a command":       func(b bench) { b.command("Flow.Finish") },
		"a command of the host": func(b bench) {
			b.flow.Notify([]byte(`{"type":"command.started","command":"File.Save"}`))
		},
		"a row":              func(b bench) { b.desk.SelectNode("flow.tree", "study/S1/mesh") },
		"a new document":     func(b bench) { b.desk.AddAssembly("Pump"); b.flow.Settle(); b.desk.Activate(1) },
		"a shutdown":         func(b bench) { b.flow.Shutdown() },
		"a different window": func(b bench) { b.leaveEnvironment() },
	} {
		t.Run(name, func(t *testing.T) {
			inTime(t, func(b bench) {
				b.key("value:inlet", "2.5")
				act(b)
				b.flow.Settle()
				if got := b.inlet().Value; got != 2.5 {
					t.Errorf("got the value %v, want 2.5 at once", got)
				}
				b.expectQuietLog()
			})
		})
	}
}

func (b bench) leaveEnvironment() {
	b.Helper()
	if _, err := b.host.UI().ExitParallelEnvironment(); err != nil {
		b.Fatal(err)
	}
}

// The host tells the command after the undo, so a save then would take the undo back.
func TestUndoDuringTheTypingWins(t *testing.T) {
	inTime(t, func(b bench) {
		b.key("cells", "20")
		b.pause(time.Second)
		b.key("value:inlet", "2.5")
		b.desk.Undo()
		b.flow.Notify([]byte(`{"type":"command.started","command":"Edit.Undo"}`))
		b.pause(time.Second)
		if got := b.stored(); got != encoded(t, pipeEntry()) {
			t.Errorf("got the studies %s, want those from before both edits", got)
		}
	})
}

func TestChoiceIsSavedAtOnce(t *testing.T) {
	b := openWith(t, pipeEntry())
	number := b.inlet().Value
	b.key("unit:inlet", "m3/h")
	if got := b.inlet(); got.Unit != "m3/h" || got.Value != number {
		t.Errorf("got %+v, want the same number in m3/h", got)
	}
	b.key("value:inlet", "7")
	b.key("kind:inlet", "Inlet, speed")
	if got := b.inlet(); got.Unit != "m/s" || got.Value != 0 || b.control("value:inlet").Value != "0" {
		t.Errorf("got %+v and the text %q, want 0 m/s", got, b.control("value:inlet").Value)
	}
	b.expectQuietLog()
}

func TestNewFluidReplacesTheTypedValues(t *testing.T) {
	inTime(t, func(b bench) {
		b.key("fluid", "Water")
		b.key("temperature", "30.0")
		b.pause(time.Second)
		if entry := b.book().Entries[0]; entry.Fluid.Celsius != 30 || b.control("temperature").Value != "30.0" {
			t.Errorf("got the fluid %+v and the text %q", entry.Fluid, b.control("temperature").Value)
		}
		b.key("temperature", "x")
		b.key("fluid", "Air")
		if shown := b.control("temperature"); shown.Value != "30" || shown.ValidationText != "" {
			t.Errorf("got the temperature %q with the message %q, want the stored one", shown.Value, shown.ValidationText)
		}
	})
}

func TestDraftGoesAwayWithItsOpening(t *testing.T) {
	inTime(t, func(b bench) {
		b.key("value:outlet", "x")
		b.pause(time.Second)
		if got := b.missing(); !slices.Equal(got, []string{"Outlet 1: Correct the marked entry."}) {
			t.Fatalf("got the texts %q, want only the draft of the outlet", got)
		}
		b.menu(panels.OpeningRow("S1", "L0002"), "remove")
		want := []string{"Add an inlet and an outlet.", "One opening needs a pressure. Make one opening an outlet with a pressure."}
		if got := b.missing(); !slices.Equal(got, want) {
			t.Errorf("got the texts %q after the removal, want %q", got, want)
		}
		b.desk.Undo()
		b.flow.Settle()
		if shown := b.control("value:outlet"); shown.Value != "0" {
			t.Errorf("got the text %q after the undo, want the stored value", shown.Value)
		}
	})
}

func (b bench) missing() []string {
	b.Helper()
	return strings.Split(b.control("state").Text, "\n")
}

// The choice of a program is for this computer, so it is not in the document.
func TestProgramChoiceIsNotStored(t *testing.T) {
	c := &computer{files: map[string]string{}, root: t.TempDir()}
	c.install("2606")
	c.install("2612")
	b := startWith(t, deskWithAPart(), c)
	b.store(encoded(t, pipeEntry()))
	b.command("Flow.Open")
	before, options := b.stored(), b.control("runtime").Options
	if len(options) != 2 || b.control("runtime").Value != options[0] {
		t.Fatalf("got the programs %q and %q, want 2 and the first one", options, b.control("runtime").Value)
	}
	b.key("runtime", options[1])
	if row, _ := b.row("runtime"); row.Tooltip != options[1] || b.stored() != before {
		t.Errorf("got the program %q, want %q and no change of the document", row.Tooltip, options[1])
	}
}

// An event can be older than the window that Flow showed last.
func TestEditOfAControlThatIsNotThere(t *testing.T) {
	b := openWith(t, pipeEntry())
	before := b.stored()
	for _, raw := range []string{
		`{"type":"panel.valueChanged","windowId":"flow.inspector","controlId":"value:gone","value":"1"}`,
		`{"type":"panel.valueChanged","windowId":"other","controlId":"cells","value":"1"}`,
	} {
		b.flow.Notify([]byte(raw))
	}
	b.command("Flow.Finish")
	b.flow.Notify([]byte(`{"type":"panel.valueChanged","windowId":"flow.inspector","controlId":"cells","value":"1"}`))
	b.flow.Settle()
	if b.stored() != before {
		t.Errorf("got the studies %s, want no change", b.stored())
	}
	b.expectQuietLog()
}
