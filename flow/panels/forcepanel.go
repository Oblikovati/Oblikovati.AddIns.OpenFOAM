// SPDX-License-Identifier: GPL-3.0-or-later

package panels

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

// ForceTaskPanel is the ID of the task panel and multi-face pick for a force group.
const ForceTaskPanel = "flow.force"

const (
	forceNamePrefix = "force.name."
	forceAxisPrefix = "force.axis."
)

// ForceNameControl returns the inspector control ID for a force group's editable name.
//
//	id := panels.ForceNameControl("V0004") // "force.name.V0004"
func ForceNameControl(viewID string) string { return forceNamePrefix + viewID }

// ForceAxisControl returns the inspector control ID for a force group's axis selector.
//
//	id := panels.ForceAxisControl("V0004") // "force.axis.V0004"
func ForceAxisControl(viewID string) string { return forceAxisPrefix + viewID }

// FaceLabel returns the user-facing name of a wall patch ID such as "face 1".
//
//	label := panels.FaceLabel("F0001") // "face 1"
func FaceLabel(patch study.PatchID) string {
	if patch.Kind() == study.PatchFace {
		return "face " + strings.TrimLeft(string(patch[1:]), "0")
	}
	return string(patch)
}

// FormatPressure formats a pressure in Pa into the given display unit using the table rules.
//
//	text := panels.FormatPressure(100000, "bar") // "1 bar"
func FormatPressure(pa float64, unit string) string { return pressureText(pa, unit) }

// ForceDraft holds the faces picked so far while creating a force group before OK.
type ForceDraft struct {
	Faces   []string // user-facing labels of picked faces
	Problem string   // refusal from the last click, or ""
}

// ForcePanel returns the task panel for selecting faces of a new force group.
//
//	_, err := link.Client().TaskPanels().Show(panels.ForcePanel(draft))
func ForcePanel(d ForceDraft) wire.TaskPanelSpec {
	panel := wire.TaskPanelSpec{
		ID:         ForceTaskPanel,
		Title:      "Add force",
		OKDisabled: len(d.Faces) == 0,
		Controls:   forceDraftControls(d),
	}
	if d.Problem != "" {
		panel.Controls = append(panel.Controls, callout("problem", "Not possible", d.Problem, types.CalloutWarning))
	}
	return panel
}

func forceDraftControls(d ForceDraft) []wire.PanelControlSpec {
	if len(d.Faces) == 0 {
		return []wire.PanelControlSpec{
			callout("hint", "Next step", "Click one or more faces of the body to measure fluid forces, then click OK.", types.CalloutInfo),
		}
	}
	fields := []field{readout("faces", "Faces", strings.Join(d.Faces, ", "))}
	hint := callout("hint", "Next step", "Click more faces or click OK to calculate the force.", types.CalloutInfo)
	return append(grid("forceDraft", fields), hint)
}

func (f form) forcePanel(fg studybook.ForceGroup) wire.PanelControlSpec {
	choices := axisChoices(fg.Walls, f.study.Openings, f.study.FaceAxes)
	axis := f.choice(ForceAxisControl(fg.ID), axisNames(choices), axisLabel(fg.AtM, fg.Axis, choices))
	axis.Placeholder = "Select an axis"
	fields := []field{
		{"Name", f.typed(client.PanelTextBox(ForceNameControl(fg.ID), "", fg.Name))},
		readout("forceFaces."+fg.ID, "Faces", forceFacesText(fg.Walls)),
		{"Axis", axis},
	}
	fields = append(fields, forceValueFields(fg.ID, f.study.Entry)...)
	children := grid("force."+fg.ID, fields)
	if reason := f.study.MissingViews[fg.ID]; reason != "" {
		children = append(children, callout("forceMissing."+fg.ID, "Missing", reason, types.CalloutWarning))
	}
	children = append(children, f.locked(client.PanelButton("removeView", "Remove", CommandRemoveView)))
	return wire.PanelControlSpec{
		Kind: types.PanelGroup, ID: "forceView." + fg.ID, Title: cmp.Or(fg.Name, fg.ID), Children: children,
	}
}

func forceFacesText(walls []study.PatchID) string {
	if len(walls) == 0 {
		return "All walls"
	}
	names := make([]string, len(walls))
	for i, w := range walls {
		names[i] = FaceLabel(w)
	}
	return strings.Join(names, ", ")
}

type axisChoice struct {
	label string
	atM   [3]float64
	axis  [3]float64
}

func axisChoices(walls []study.PatchID, openings []OpeningView, faceAxes map[study.PatchID]domain.Axis) []axisChoice {
	choices := []axisChoice{
		{"X", [3]float64{}, [3]float64{1, 0, 0}},
		{"Y", [3]float64{}, [3]float64{0, 1, 0}},
		{"Z", [3]float64{}, [3]float64{0, 0, 1}},
	}
	names := openingNames(StudyView{Openings: openings})
	for _, o := range openings {
		if n, ok := unitNormal(o.Normal); ok {
			choices = append(choices, axisChoice{names[o.Patch], o.Origin, n})
		}
	}
	return append(choices, roundFaceAxes(walls, faceAxes)...)
}

func roundFaceAxes(walls []study.PatchID, faceAxes map[study.PatchID]domain.Axis) []axisChoice {
	var choices []axisChoice
	for _, w := range walls {
		ax, has := faceAxes[w]
		if !has {
			continue
		}
		if n, ok := unitNormal([3]float64(ax.Direction)); ok {
			choices = append(choices, axisChoice{"Axis of " + FaceLabel(w), [3]float64(ax.Origin), n})
		}
	}
	return choices
}

func axisNames(choices []axisChoice) []string {
	names := make([]string, len(choices))
	for i, c := range choices {
		names[i] = c.label
	}
	return names
}

func axisLabel(atM, dir [3]float64, choices []axisChoice) string {
	n, ok := unitNormal(dir)
	if !ok {
		return ""
	}
	for _, c := range choices {
		if dot3(n, c.axis) > 1-1e-6 && axisDistance(atM, c.atM, c.axis) <= 1e-6 {
			return c.label
		}
	}
	return ""
}

func axisDistance(p, origin, unitDir [3]float64) float64 {
	dx, dy, dz := p[0]-origin[0], p[1]-origin[1], p[2]-origin[2]
	cx := dy*unitDir[2] - dz*unitDir[1]
	cy := dz*unitDir[0] - dx*unitDir[2]
	cz := dx*unitDir[1] - dy*unitDir[0]
	return math.Sqrt(cx*cx + cy*cy + cz*cz)
}

func forceValueFields(viewID string, entry studybook.Entry) []field {
	if entry.Run == nil {
		return nil
	}
	prefix, unit := "force."+viewID+".", pressureUnit(entry)
	var fields []field
	for _, v := range entry.Run.ViewValues {
		part, ok := strings.CutPrefix(v.Name, prefix)
		if !ok {
			continue
		}
		fields = append(fields, readout("forceValue."+viewID+"."+part, forcePartLabel(part), shownValue(v, unit)))
	}
	return fields
}

func forcePartLabel(part string) string {
	switch part {
	case "force.total":
		return "Force, total"
	case "force.pressure":
		return "Force, pressure"
	case "force.viscous":
		return "Force, viscous"
	case "moment.total":
		return "Moment, total"
	case "moment.pressure":
		return "Moment, pressure"
	case "moment.viscous":
		return "Moment, viscous"
	}
	return part
}

var forceTableSuffixes = map[string]string{
	"force.total":     ", F",
	"force.pressure":  ", Fp",
	"force.viscous":   ", Fv",
	"moment.total":    ", M",
	"moment.pressure": ", Mp",
	"moment.viscous":  ", Mv",
}

func forceTableName(rest string, forces []studybook.ForceGroup) string {
	id, part, _ := strings.Cut(rest, ".")
	label := id
	for _, fg := range forces {
		if fg.ID == id {
			label = cmp.Or(fg.Name, fg.ID)
			break
		}
	}
	return label + forceTableSuffixes[part]
}

func editForce(entry *studybook.Entry, e Edit) (bool, error) {
	viewID, isView := ViewOf(e.Control)
	if !isView {
		return false, nil
	}
	fg, found := entry.Views.FindForce(viewID)
	if !found {
		return false, nil
	}
	switch {
	case strings.HasPrefix(e.Control, forceNamePrefix):
		return true, editForceName(fg, e.Text)
	case strings.HasPrefix(e.Control, forceAxisPrefix):
		return true, editForceAxis(fg, e.Text, e.Openings, e.FaceAxes)
	}
	return false, nil
}

func editForceName(fg *studybook.ForceGroup, text string) error {
	name := strings.TrimSpace(text)
	if name == "" || len([]rune(name)) > LongestName {
		return fmt.Errorf("%q: expected a name of 1 to %d letters, for example Bore", text, LongestName)
	}
	fg.Name = name
	return nil
}

func editForceAxis(fg *studybook.ForceGroup, text string, openings []OpeningView, faceAxes map[study.PatchID]domain.Axis) error {
	choices := axisChoices(fg.Walls, openings, faceAxes)
	i := slices.IndexFunc(choices, func(c axisChoice) bool { return c.label == text })
	if i < 0 {
		return fmt.Errorf("%q: expected one of %s", text, strings.Join(axisNames(choices), ", "))
	}
	fg.AtM, fg.Axis = choices[i].atM, choices[i].axis
	return nil
}
