// SPDX-License-Identifier: GPL-3.0-or-later

package panels_test

import (
	"slices"
	"strings"
	"testing"

	"oblikovati.org/api/types"

	"oblikovati.org/flow/flow/panels"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

func studyWithViews() panels.StudyView {
	s := solvedPipe(pipeline.Complete)
	s.Entry.Views = studybook.Views{
		Quantity: studybook.Pressure,
		Next:     4,
		Sections: []studybook.Section{{ID: "V0001", Name: "Mid"}},
		Streams:  []studybook.Stream{{ID: "V0002", Name: "From Inlet 1", Opening: "L0001", Count: 20}},
		Probes:   []studybook.Probe{{ID: "V0003", Name: "Axis"}},
		Forces:   []studybook.ForceGroup{{ID: "V0004", Name: "Bore", Walls: []study.PatchID{"F0001"}}},
	}
	return s
}

func TestViewRowAndParse(t *testing.T) {
	row := panels.ViewRow("S1", "V0002")
	if row != "study/S1/results/V0002" {
		t.Fatalf("got %q, want study/S1/results/V0002", row)
	}
	studyID, viewID, ok := panels.ParseViewRow(row)
	if !ok || studyID != "S1" || viewID != "V0002" {
		t.Errorf("got %q, %q, %v; want S1, V0002, true", studyID, viewID, ok)
	}
	if _, _, ok := panels.ParseViewRow("study/S1/results"); ok {
		t.Error("results parent row parsed as a view row")
	}
}

func TestTreeListsViewsAndMissingBadge(t *testing.T) {
	s := studyWithViews()
	s.MissingViews = map[string]string{"V0002": "The opening was removed."}
	nodes := panels.Tree(viewOf(s)).Nodes
	resultsNode := rowOf(t, nodes, "study/S1/results")
	if !resultsNode.Expanded || len(resultsNode.Children) != 4 {
		t.Fatalf("got results node expanded=%v with %d children, want expanded with 4", resultsNode.Expanded, len(resultsNode.Children))
	}
	streamRow := rowOf(t, nodes, panels.ViewRow("S1", "V0002"))
	if streamRow.BadgeText != "Missing" || streamRow.Status != types.BrowserStatusWarning || !strings.Contains(streamRow.Tooltip, "removed") {
		t.Errorf("got stream row %+v, want Missing warning with tooltip", streamRow)
	}
	sectionRow := rowOf(t, nodes, panels.ViewRow("S1", "V0001"))
	if sectionRow.Label != "Mid" || sectionRow.BadgeText != "" {
		t.Errorf("got section row %+v, want Mid without badge", sectionRow)
	}
}

func TestResultsPanelHasQuantityWallsAndViews(t *testing.T) {
	s := studyWithViews()
	s.Entry.Views.Quantity = studybook.Shear
	controls := panels.Inspector(viewOf(s)).Controls
	qty := controlOf(t, controls, panels.ControlQuantity)
	if qty.Value != "Wall shear stress" || !slices.Equal(qty.Options, []string{"Pressure", "Velocity", "Wall shear stress"}) {
		t.Errorf("got quantity control %+v", qty)
	}
	walls := controlOf(t, controls, panels.ControlShowWalls)
	if walls.Kind != types.PanelCheckBox || walls.Text != "Walls" || walls.Value != "true" {
		t.Errorf("got walls control %+v", walls)
	}
	if note := controlOf(t, controls, "shearOnlyWalls"); !strings.Contains(note.Text, "only on walls") {
		t.Errorf("got shear note %+v", note)
	}
	if line := controlOf(t, controls, "view.V0001"); !strings.Contains(line.Text, "Mid") {
		t.Errorf("got view line %+v", line)
	}
	if show := controlOf(t, controls, "showPressure"); show.Text != "Show results" || show.CommandID != panels.CommandShow {
		t.Errorf("got show button %+v", show)
	}
}

func TestApplyViewControls(t *testing.T) {
	entry := studyWithViews().Entry
	changed := applied(t, entry, panels.ControlQuantity, "Velocity")
	if changed.Views.Quantity != studybook.Speed {
		t.Errorf("got quantity %q, want speed", changed.Views.Quantity)
	}
	changed = applied(t, changed, panels.ControlShowWalls, "false")
	if !changed.Views.NoWalls {
		t.Error("got NoWalls=false, want true")
	}
	for _, bad := range [][2]string{{panels.ControlQuantity, "Temperature"}, {panels.ControlShowWalls, "maybe"}} {
		if _, err := panels.Apply(panels.Edit{Control: bad[0], Text: bad[1]}, entry, twoBodies); err == nil || !strings.Contains(err.Error(), bad[1]) {
			t.Errorf("%s=%q: got %v, want error naming offending value", bad[0], bad[1], err)
		}
	}
}

func studyWithSection() panels.StudyView {
	s := studyWithViews()
	s.Entry.Views.Sections[0] = studybook.Section{
		ID: "V0001", Name: "Mid", AtM: [3]float64{0.05, 0, 0}, Normal: [3]float64{1, 0, 0}, SizeM: 0.04,
	}
	s.Openings[0].Normal = [3]float64{-1, 0, 0}
	s.Openings[1].Normal = [3]float64{1, 0, 0}
	return s
}

func TestSectionPanel(t *testing.T) {
	v := viewOf(studyWithSection())
	v.Row = panels.ViewRow("S1", "V0001")
	controls := panels.Inspector(v).Controls

	for id, wantCmd := range map[string]string{"addSection": panels.CommandAddSection, "removeView": panels.CommandRemoveView} {
		if c := controlOf(t, controls, id); c.CommandID != wantCmd {
			t.Errorf("%s: got %+v, want command %s", id, c, wantCmd)
		}
	}
	for id, wantVal := range map[string]string{
		panels.SectionNameControl("V0001"): "Mid", panels.SectionPositionControl("V0001"): "50", panels.SectionLimitControl("V0001"): "40",
	} {
		if c := controlOf(t, controls, id); c.Value != wantVal {
			t.Errorf("%s: got %q, want %q", id, c.Value, wantVal)
		}
	}
	dir := controlOf(t, controls, panels.SectionDirectionControl("V0001"))
	if dir.Value != "X" || !slices.Equal(dir.Options, []string{"X", "Y", "Z", "Inlet 1", "Outlet 1"}) {
		t.Errorf("got direction %+v", dir)
	}
	row := rowOf(t, panels.Tree(v).Nodes, panels.ViewRow("S1", "V0001"))
	if len(row.Menu) != 1 || row.Menu[0].ID != panels.MenuRemove {
		t.Errorf("got view row menu %+v, want Remove", row.Menu)
	}
}

func TestSectionEdits(t *testing.T) {
	s := studyWithSection()
	changed, err := panels.Apply(panels.Edit{Control: panels.SectionDirectionControl("V0001"), Text: "Inlet 1", Openings: s.Openings}, s.Entry, twoBodies)
	if err != nil || changed.Views.Sections[0].Normal != [3]float64{-1, 0, 0} {
		t.Fatalf("direction Inlet 1: got %+v, %v", changed.Views.Sections[0], err)
	}
	changed, err = panels.Apply(panels.Edit{Control: panels.SectionPositionControl("V0001"), Text: "75", Openings: s.Openings}, s.Entry, twoBodies)
	if err != nil || changed.Views.Sections[0].AtM[0] != 0.075 {
		t.Fatalf("position 75: got %+v, %v", changed.Views.Sections[0], err)
	}
	changed, err = panels.Apply(panels.Edit{Control: panels.SectionLimitControl("V0001"), Text: ""}, s.Entry, twoBodies)
	if err != nil || changed.Views.Sections[0].SizeM != 0 {
		t.Fatalf("empty limit: got %+v, %v", changed.Views.Sections[0], err)
	}
	if _, err := panels.Apply(panels.Edit{Control: panels.SectionLimitControl("V0001"), Text: "-5"}, s.Entry, twoBodies); err == nil {
		t.Error("negative limit was accepted")
	}
	for ctrl, want := range map[string]bool{
		panels.SectionPositionControl("V0001"): true, panels.SectionLimitControl("V0001"): true,
		panels.SectionNameControl("V0001"): true, panels.SectionDirectionControl("V0001"): false,
		panels.StreamNameControl("V0002"): true, panels.StreamCountControl("V0002"): true,
	} {
		if panels.IsTyped(ctrl) != want {
			t.Errorf("IsTyped(%q) = %v, want %v", ctrl, !want, want)
		}
	}
}

func TestStreamPanelAndEdits(t *testing.T) {
	s := studyWithViews()
	s.ViewWarnings = map[string][]string{"V0002": {`streamlines "V0002": 3 of 5 start points are not in the fluid`}}
	v := viewOf(s)
	v.Row = panels.ViewRow("S1", "V0002")
	controls := panels.Inspector(v).Controls

	if c := controlOf(t, controls, panels.StreamNameControl("V0002")); c.Value != "From Inlet 1" {
		t.Errorf("got stream name %q, want From Inlet 1", c.Value)
	}
	if c := controlOf(t, controls, panels.StreamCountControl("V0002")); c.Value != "20" {
		t.Errorf("got stream count %q, want 20", c.Value)
	}
	if c := controlOf(t, controls, "streamWarnings.V0002"); c.Text != "3 of 5 start points are not in the fluid" {
		t.Errorf("got warning text %q, want clean text without internal ID", c.Text)
	}
	if c := controlOf(t, controls, "removeView"); c.CommandID != panels.CommandRemoveView {
		t.Errorf("got remove button %+v", c)
	}

	changed, err := panels.Apply(panels.Edit{Control: panels.StreamNameControl("V0002"), Text: "Inlet jet"}, s.Entry, twoBodies)
	if err != nil || changed.Views.Streams[0].Name != "Inlet jet" {
		t.Fatalf("rename stream: got %+v, %v", changed.Views.Streams[0], err)
	}
	changed, err = panels.Apply(panels.Edit{Control: panels.StreamCountControl("V0002"), Text: "35"}, changed, twoBodies)
	if err != nil || changed.Views.Streams[0].Count != 35 {
		t.Fatalf("count 35: got %+v, %v", changed.Views.Streams[0], err)
	}
	if _, err := panels.Apply(panels.Edit{Control: panels.StreamCountControl("V0002"), Text: "0"}, changed, twoBodies); err == nil {
		t.Error("count 0 was accepted")
	}

	// Single-point stream has read-only count 1; line stream requires count >= 2.
	s.Entry.Views.Streams[0] = studybook.Stream{ID: "V0002", Name: "Axis", PointsM: [][3]float64{{0.05, 0, 0}}, Count: 1}
	v = viewOf(s)
	v.Row = panels.ViewRow("S1", "V0002")
	if c := controlOf(t, panels.Inspector(v).Controls, "streamCount.V0002"); c.Text != "1" {
		t.Errorf("got single-point count readout %+v, want 1", c)
	}
	lineEntry := s.Entry
	lineEntry.Views.Streams = []studybook.Stream{{ID: "V0002", Name: "Rake", PointsM: [][3]float64{{0.05, 0, 0}, {0.05, 0.004, 0}}, Count: 20}}
	if _, err := panels.Apply(panels.Edit{Control: panels.StreamCountControl("V0002"), Text: "1"}, lineEntry, twoBodies); err == nil {
		t.Error("count 1 for a line was accepted")
	}
}

func TestStreamTaskPanelStates(t *testing.T) {
	empty := panels.StreamPanel(panels.StreamDraft{Problem: "Click a section."})
	if empty.ID != panels.StreamTaskPanel || !empty.OKDisabled {
		t.Fatalf("empty draft: got %+v, want OKDisabled=true", empty)
	}
	one := panels.StreamPanel(panels.StreamDraft{PointsM: [][3]float64{{0.05, 0, 0}}})
	if one.OKDisabled {
		t.Error("one-point draft disabled OK")
	}
	two := panels.StreamPanel(panels.StreamDraft{PointsM: [][3]float64{{0.05, -0.004, 0}, {0.05, 0.004, 0}}})
	if two.OKDisabled || controlOf(t, two.Controls, "count").Text != "20" {
		t.Errorf("two-point draft: got %+v", two)
	}
}

func studyWithProbe() panels.StudyView {
	s := studyWithViews()
	s.Entry.Run.PressureUnit = "bar"
	s.Entry.Views.Probes[0] = studybook.Probe{
		ID: "V0003", Name: "Wall point", AtM: [3]float64{0.05, 0.005, 0}, OnWall: true,
	}
	s.Entry.Run.ViewValues = []pipeline.ReportedValue{
		{Name: "probe.V0003.pressure", Unit: "Pa", Value: 101325, Outcome: pipeline.Complete},
		{Name: "probe.V0003.speed", Unit: "m/s", Value: 0.004, Outcome: pipeline.Complete},
		{Name: "probe.V0003.shear", Unit: "Pa", Value: 0.0016, Outcome: pipeline.Complete},
	}
	return s
}

func TestProbePanelAndResultsLabels(t *testing.T) {
	v := viewOf(studyWithProbe())
	v.Row = panels.ViewRow("S1", "V0003")
	controls := panels.Inspector(v).Controls

	if c := controlOf(t, controls, "addProbe"); c.CommandID != panels.CommandAddProbe || c.Text != "Read a value" {
		t.Errorf("got addProbe button %+v", c)
	}
	for id, want := range map[string]string{
		panels.ProbeNameControl("V0003"): "Wall point",
		"probePlace.V0003":               "Wall",
		"probeValue.V0003.shear":         "0.0016 Pa",
	} {
		c := controlOf(t, controls, id)
		if c.Value != want && c.Text != want {
			t.Errorf("%s: got %+v, want %q", id, c, want)
		}
	}
	gotRows := map[string][]string{}
	for _, row := range controlOf(t, controls, "values").TableRows {
		gotRows[row.Key] = row.Cells
	}
	if want := []string{"Wall point, shear", "0.0016 Pa", "Complete"}; !slices.Equal(gotRows["probe.V0003.shear"], want) {
		t.Errorf("got shear row %q, want %q", gotRows["probe.V0003.shear"], want)
	}
	if want := []string{"Wall point, U", "0.004 m/s", "Complete"}; !slices.Equal(gotRows["probe.V0003.speed"], want) {
		t.Errorf("got speed row %q, want %q", gotRows["probe.V0003.speed"], want)
	}
}

func TestProbeEdits(t *testing.T) {
	entry := studyWithProbe().Entry
	changed, err := panels.Apply(panels.Edit{Control: panels.ProbeNameControl("V0003"), Text: "Bore mid"}, entry, twoBodies)
	if err != nil || changed.Views.Probes[0].Name != "Bore mid" {
		t.Fatalf("rename probe: got %+v, %v", changed.Views.Probes[0], err)
	}
	if _, err := panels.Apply(panels.Edit{Control: panels.ProbeNameControl("V0003"), Text: "   "}, entry, twoBodies); err == nil {
		t.Error("blank probe name was accepted")
	}
	if !panels.IsTyped(panels.ProbeNameControl("V0003")) {
		t.Error("ProbeNameControl is not typed")
	}
}

func TestProbeTaskPanelStates(t *testing.T) {
	empty := panels.ProbePanel(panels.ProbeDraft{Problem: "Click a result."})
	if empty.ID != panels.ProbeTaskPanel || empty.OKLabel != "Keep" || !empty.OKDisabled {
		t.Fatalf("empty probe panel: got %+v, want Keep disabled", empty)
	}
	filled := panels.ProbePanel(panels.ProbeDraft{
		HasPoint: true, AtM: [3]float64{0.05, 0, 0}, DistanceM: 0.00025,
		PressureUnit: "Pa", HasPressure: true, PressurePa: 0.0345,
		HasSpeed: true, SpeedMS: 0.004, HasShear: true, ShearPa: 0.0016,
	})
	if filled.OKDisabled {
		t.Error("filled probe panel disabled Keep")
	}
	if got := controlOf(t, filled.Controls, "speed").Text; got != "0.004 m/s" {
		t.Errorf("got speed readout %q, want 0.004 m/s", got)
	}
	if got := controlOf(t, filled.Controls, "shear").Text; got != "0.0016 Pa" {
		t.Errorf("got shear readout %q, want 0.0016 Pa", got)
	}
}
