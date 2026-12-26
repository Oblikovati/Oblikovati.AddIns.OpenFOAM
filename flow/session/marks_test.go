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

	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/hosttest"
	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

// marks gives the primitives of one kind that Flow drew in the active document.
func (b bench) marks(kind string) []wire.GraphicsPrimitive {
	group, _ := b.desk.Graphics("flow.marks")
	var found []wire.GraphicsPrimitive
	for _, n := range group.Nodes {
		for _, p := range n.Primitives {
			if p.Kind == kind {
				found = append(found, p)
			}
		}
	}
	return found
}

func (b bench) labels() string {
	var texts []string
	for _, p := range b.marks("text") {
		texts = append(texts, p.Text)
	}
	return strings.Join(texts, ", ")
}

func (b bench) expectLabels(want string) {
	b.Helper()
	if got := b.labels(); got != want {
		b.Errorf("got the labels %q in the view, want %q", got, want)
	}
}

// lidWidth gives the size of the only lid along y, in centimetres.
func (b bench) lidWidth() float64 {
	b.Helper()
	low, high := math.Inf(1), math.Inf(-1)
	for _, p := range b.marks("triangles") {
		if p.Opacity == 0 {
			continue // an arrow
		}
		for i := 1; i < len(p.Coordinates); i += 3 {
			low, high = min(low, p.Coordinates[i]), max(high, p.Coordinates[i])
		}
	}
	return high - low
}

// openPipe has an inlet of 0.5 l/min at x = 0 and an outlet at x = 10 cm.
func openPipe() studybook.Entry {
	entry := waterEntry()
	s := &entry.Study
	in, out := s.AddOpening(end0, 1), s.AddOpening(end1, 1)
	s.Conditions = []study.Condition{
		{ID: "in", Kind: study.ConditionFlowRateInlet, Patch: in, Value: study.Quantity{Value: 0.5, Unit: "l/min"}},
		{ID: "out", Kind: study.ConditionPressureOutlet, Patch: out, Value: study.Quantity{Unit: "Pa"}},
	}
	return entry
}

// marked runs a test on a part whose study has two openings.
func marked(t *testing.T, test func(b bench)) {
	t.Helper()
	picking(t, hexPipe(), func(b bench) {
		b.store(encoded(t, openPipe()))
		b.pause(time.Second) // the part is read after the change
		b.expectLabels("0.5 l/min, 0 Pa")
		test(b)
	})
}

func TestArrowsOfTheOpenings(t *testing.T) {
	marked(t, func(b bench) {
		expectPipeArrows(t, b)
	})
}

func TestArrowsOfMassAndOutflowOpenings(t *testing.T) {
	picking(t, hexPipe(), func(b bench) {
		entry := openPipe()
		entry.Study.Conditions[0].Kind, entry.Study.Conditions[0].Value = study.ConditionMassFlowInlet, study.Quantity{Value: 1, Unit: "g/s"}
		entry.Study.Conditions[1].Kind, entry.Study.Conditions[1].Value = study.ConditionMassFlowOutlet, study.Quantity{Value: 1, Unit: "g/s"}
		b.store(encoded(t, entry))
		b.pause(time.Second)
		b.expectLabels("1 g/s, 1 g/s")
		expectPipeArrows(t, b)
	})
}

func expectPipeArrows(t *testing.T, b bench) {
	t.Helper()
	shapes := b.marks("triangles")
	if len(shapes) != 4 {
		t.Fatalf("got %d shapes, want 2 lids and 2 arrows", len(shapes))
	}
	for _, p := range shapes {
		low, high := math.Inf(1), math.Inf(-1)
		for i := 0; i < len(p.Coordinates); i += 3 {
			low, high = min(low, p.Coordinates[i]), max(high, p.Coordinates[i])
		}
		if p.ColorRole == types.OverlayRoleSupport && (math.Abs(high) > 0.01 || math.Abs(low+1.47) > 0.01) {
			t.Errorf("got the arrow of the inlet from %g to %g cm, want its tip at the opening", low, high)
		}
		if p.ColorRole == types.OverlayRoleDomain && (math.Abs(low-10) > 0.01 || math.Abs(high-11.47) > 0.01) {
			t.Errorf("got the arrow of the outlet from %g to %g cm, want its begin at the opening", low, high)
		}
	}
}

func TestMarksFollowTheStudy(t *testing.T) {
	marked(t, func(b bench) {
		b.key("value:in", "0.7")
		b.pause(time.Second)
		b.expectLabels("0.7 l/min, 0 Pa")
		b.desk.Undo()
		b.pause(time.Second)
		b.expectLabels("0.5 l/min, 0 Pa")
		b.menu(panels.OpeningRow("S1", "L0002"), "remove")
		b.expectLabels("0.5 l/min")
		b.desk.Undo()
		b.pause(time.Second)
		b.expectLabels("0.5 l/min, 0 Pa")
		width := b.lidWidth()
		b.desk.ReplaceGeometry(1, withKeys(widerPipe(), bore, outer, end0, end1))
		b.pause(time.Second)
		if got := b.lidWidth(); got <= width {
			t.Errorf("got lids of %g cm after a change of the part, want wider ones than %g", got, width)
		}
		b.command("Flow.NewStudy")
		if _, drawn := b.desk.Graphics("flow.marks"); drawn {
			t.Error("a study without an opening has marks")
		}
		b.desk.SelectNode("flow.tree", panels.StudyRow("S1"))
		b.flow.Settle()
		b.expectLabels("0.5 l/min, 0 Pa")
		b.command("Flow.Finish")
		if _, drawn := b.desk.Graphics("flow.marks"); drawn {
			t.Error("the marks stay after the end of the workbench")
		}
	})
}

func TestEqualMarksAreNotSentAgain(t *testing.T) {
	marked(t, func(b bench) {
		sent := count(b.desk.Calls(), wire.MethodClientGraphicsSet)
		b.desk.Recolor(1)
		b.pause(time.Second)
		b.desk.SelectNode("flow.tree", panels.StudyRow("S1"))
		b.flow.Settle()
		if got := count(b.desk.Calls(), wire.MethodClientGraphicsSet); got != sent {
			t.Errorf("got %d new groups without a change, want none", got-sent)
		}
	})
}

// The host changes only the graphics of the active document. The marks of a document behind it
// go when it comes to the front again.
func TestMarksOfADocumentBehindGoWhenItComesBack(t *testing.T) {
	for name, finish := range map[string]bool{"after the end of the workbench": true, "in the workbench": false} {
		t.Run(name, func(t *testing.T) {
			marked(t, func(b bench) {
				second := b.desk.AddPart("Elbow", hexPipe())
				b.flow.Settle()
				if _, drawn := b.desk.Graphics("flow.marks"); drawn {
					t.Error("the second part has the marks of the first one")
				}
				if finish {
					b.command("Flow.Finish")
				}
				b.desk.Activate(1)
				b.flow.Settle()
				if got := len(b.marks("text")); (got == 0) != finish {
					t.Errorf("got %d labels in the first part, want them only in the open workbench", got)
				}
				b.desk.Activate(second)
				b.flow.Settle()
				if _, drawn := b.desk.Graphics("flow.marks"); drawn {
					t.Error("the second part has marks")
				}
			})
		})
	}
}

// The user can change the document while the marks are on their way.
func TestMarksDoNotStayInTheWrongDocument(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := hosttest.NewDesk()
		desk.AddPart("Pipe", hexPipe())
		gate := make(chan struct{})
		b := startThrough(t, desk, gatedHost{desk, wire.MethodClientGraphicsSet, gate})
		b.store(encoded(t, openPipe()))
		if _, err := b.host.Commands().Execute("Flow.Open"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		desk.AddPart("Elbow", hexPipe())
		close(gate)
		b.flow.Settle()
		if _, drawn := desk.Graphics("flow.marks"); drawn {
			t.Error("the second part has the marks of the first one")
		}
		desk.Activate(1)
		b.pause(time.Second)
		b.expectLabels("0.5 l/min, 0 Pa")
		b.expectQuietLog()
	})
}

func (b bench) expectOutline(want ...string) {
	b.Helper()
	got, exists := b.desk.Highlighted("flow.selection")
	if exists != (len(want) != 0) || !slices.Equal(got, want) {
		b.Errorf("got an outline of %q (exists: %v), want %q", got, exists, want)
	}
}

func TestWallsNodeHighlightsTheDefaultWalls(t *testing.T) {
	picking(t, hexPipe(), func(b bench) {
		entry := openPipe()
		slip := entry.Study.BindFace(outer)
		entry.Study.Conditions = append(entry.Study.Conditions, study.Condition{ID: "slip", Kind: study.ConditionSlipWall, Patch: slip})
		b.store(encoded(t, entry))
		b.expectOutline()
		b.desk.SelectNode("flow.tree", panels.WallsRow("S1"))
		b.flow.Settle()
		b.expectOutline("face:"+bore, "face:"+end0, "face:"+end1)
		b.desk.SelectNode("flow.tree", panels.OpeningRow("S1", "L0002"))
		b.flow.Settle()
		b.expectOutline("face:" + end1)
		b.desk.SelectNode("flow.tree", "study/S1/mesh")
		b.flow.Settle()
		b.expectOutline()
	})
}

// A face that is an opening as a whole is no wall.
func TestOpenFaceOfAFluidBodyIsNoWall(t *testing.T) {
	snap := withBody(withKeys(flowtest.FluidCylinder(0.010, 0.050, 16), "1a", "1b", "1c"), "pipe")
	picking(t, snap, func(b bench) {
		entry := waterEntry()
		entry.Study.Domain = study.DomainFluidBody
		entry.Study.AddOpening("1b", 0)
		b.store(encoded(t, entry))
		b.desk.SelectNode("flow.tree", panels.WallsRow("S1"))
		b.flow.Settle()
		b.expectOutline("face:1a", "face:1c")
	})
}

func TestOutlineGoesWithTheSelection(t *testing.T) {
	marked(t, func(b bench) {
		show := func() {
			b.desk.SelectNode("flow.tree", panels.OpeningRow("S1", "L0001"))
			b.flow.Settle()
			b.expectOutline("face:" + end0)
		}
		show()
		b.desk.AddAssembly("Pump")
		b.flow.Settle()
		b.expectOutline()
		b.desk.Activate(1)
		b.flow.Settle()
		b.expectOutline("face:" + end0)
		b.command("Flow.Finish")
		b.expectOutline()
	})
}

// An outline can stay after a session that did not end correctly. The host refuses a second one
// with the same name.
func TestOutlineOfAnEarlierSessionIsReplaced(t *testing.T) {
	marked(t, func(b bench) {
		if _, err := b.host.Model().CreateHighlightSet("flow.selection", "#ffffff"); err != nil {
			t.Fatal(err)
		}
		b.desk.SelectNode("flow.tree", panels.OpeningRow("S1", "L0001"))
		b.flow.Settle()
		b.expectOutline("face:" + end0)
	})
}
