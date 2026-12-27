// SPDX-License-Identifier: GPL-3.0-or-later

package panels

import (
	"fmt"
	"slices"
	"strings"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/study"
)

// WallTaskPanel is the ID of the task panel and multi-face pick for a wall condition.
const WallTaskPanel = "flow.wall"

// ControlWallDraftValue is the typed value control of the new wall condition panel.
const ControlWallDraftValue = "value"

const (
	wallDraftKind = "kind"
	wallDraftUnit = "unit"
	wallDraftAxis = "axis"
)

var wallKinds = []kindName{
	{study.ConditionSlipWall, "Slip"},
	{study.ConditionMovingWall, "Moving"},
	{study.ConditionRotatingWall, "Rotating"},
}

// WallFaceDraft is one face picked while creating a wall condition before OK.
type WallFaceDraft struct {
	Label string
	Axis  *domain.Axis // CAD cylinder or cone axis in metres, or nil
}

// WallDraft holds the state of the task panel for adding a wall condition.
type WallDraft struct {
	Faces      []WallFaceDraft
	Kind       study.ConditionKind
	Value      study.Quantity
	Text       string
	AxisLabel  string
	AxisChosen bool
	Origin     [3]float64
	Direction  [3]float64
	Problem    string
}

// NewWallDraft returns the default draft for a new wall condition.
//
//	draft := panels.NewWallDraft()
func NewWallDraft() WallDraft {
	return WallDraft{
		Kind:      study.ConditionSlipWall,
		AxisLabel: "X",
		Direction: [3]float64{1, 0, 0},
		Problem:   textClickWallFace,
	}
}

// EditWallDraft applies one control change to a wall draft without mutating its input.
//
//	draft = panels.EditWallDraft(draft, "kind", "Rotating")
func EditWallDraft(d WallDraft, control, text string) WallDraft {
	switch control {
	case wallDraftKind:
		return editWallDraftKind(d, text)
	case ControlWallDraftValue:
		d.Text = text
		if value, err := parseNumber(text); err == nil {
			d.Value.Value = value
		}
	case wallDraftUnit:
		if slices.Contains(study.Units(d.Kind), text) {
			d.Value.Unit = text
		}
	case wallDraftAxis:
		return editWallDraftAxis(d, text)
	}
	return d
}

func editWallDraftKind(d WallDraft, text string) WallDraft {
	i := slices.IndexFunc(wallKinds, func(k kindName) bool { return k.name == text })
	if i < 0 {
		return d
	}
	d.Kind = wallKinds[i].kind
	if d.Kind == study.ConditionSlipWall {
		d.Value, d.Text = study.Quantity{}, ""
		return d
	}
	if units := study.Units(d.Kind); !slices.Contains(units, d.Value.Unit) {
		d.Value, d.Text = study.Quantity{Unit: units[0]}, ""
	}
	return SyncWallDraftAxis(d)
}

func editWallDraftAxis(d WallDraft, text string) WallDraft {
	choices := wallDraftAxisChoices(d.Faces)
	i := slices.IndexFunc(choices, func(c axisChoice) bool { return c.label == text })
	if i < 0 {
		return d
	}
	d.AxisChosen, d.AxisLabel = true, choices[i].label
	d.Origin, d.Direction = choices[i].atM, choices[i].axis
	return d
}

// SyncWallDraftAxis selects the first round face's CAD axis automatically when the user
// has not chosen an explicit axis yet.
//
//	draft = panels.SyncWallDraftAxis(draft)
func SyncWallDraftAxis(d WallDraft) WallDraft {
	if d.AxisChosen {
		return d
	}
	for _, f := range d.Faces {
		if f.Axis == nil {
			continue
		}
		if n, ok := unitNormal([3]float64(f.Axis.Direction)); ok {
			d.AxisLabel = "Axis of " + f.Label
			d.Origin, d.Direction = [3]float64(f.Axis.Origin), n
			return d
		}
	}
	return d
}

// WallProblem returns what the user must still enter before OK, or "".
//
//	draft.Problem = panels.WallProblem(draft)
func WallProblem(d WallDraft) string {
	if len(d.Faces) == 0 {
		return textClickWallFace
	}
	if d.Kind == study.ConditionSlipWall {
		return ""
	}
	if strings.TrimSpace(d.Text) == "" {
		return textGiveValue
	}
	if _, err := parseNumber(d.Text); err != nil {
		return err.Error()
	}
	if d.Direction == ([3]float64{}) {
		return findingTexts[study.CodeConditionDirection]
	}
	return ""
}

// WallPanel builds the task panel for adding a wall condition to one or more faces.
//
//	_, err := link.Client().TaskPanels().Show(panels.WallPanel(draft))
func WallPanel(d WallDraft) wire.TaskPanelSpec {
	panel := wire.TaskPanelSpec{
		ID:         WallTaskPanel,
		Title:      "Add wall condition",
		OKDisabled: d.Problem != "",
		Controls:   grid("wallDraft", wallDraftFields(d)),
	}
	if d.Problem != "" {
		panel.Controls = append(panel.Controls, wallProblemCallout(d.Problem))
	}
	return panel
}

func wallDraftFields(d WallDraft) []field {
	var fields []field
	if len(d.Faces) > 0 {
		fields = append(fields, readout("faces", "Faces", wallDraftFacesText(d.Faces)))
	}
	fields = append(fields, field{"Condition", client.PanelDropdown(wallDraftKind, "", wallKindNames(), wallKindText(d.Kind))})
	if d.Kind == study.ConditionSlipWall {
		return fields
	}
	choices := wallDraftAxisChoices(d.Faces)
	return append(fields,
		field{wallValueLabel(d.Kind), client.PanelValueEditor(ControlWallDraftValue, "", d.Text)},
		field{"Unit", client.PanelDropdown(wallDraftUnit, "", study.Units(d.Kind), d.Value.Unit)},
		field{wallAxisLabel(d.Kind), client.PanelDropdown(wallDraftAxis, "", axisNames(choices), d.AxisLabel)},
	)
}

func wallProblemCallout(problem string) wire.PanelControlSpec {
	if problem == textClickWallFace || problem == textGiveValue {
		return callout("problem", "Next step", problem, types.CalloutInfo)
	}
	return callout("problem", "Not possible", problem, types.CalloutWarning)
}

func wallDraftFacesText(faces []WallFaceDraft) string {
	names := make([]string, len(faces))
	for i, f := range faces {
		names[i] = f.Label
	}
	return strings.Join(names, ", ")
}

func wallDraftAxisChoices(faces []WallFaceDraft) []axisChoice {
	choices := cardinalAxisChoices()
	for _, f := range faces {
		if f.Axis == nil {
			continue
		}
		if n, ok := unitNormal([3]float64(f.Axis.Direction)); ok {
			choices = append(choices, axisChoice{"Axis of " + f.Label, [3]float64(f.Axis.Origin), n})
		}
	}
	return choices
}

func cardinalAxisChoices() []axisChoice {
	return []axisChoice{
		{"X", [3]float64{}, [3]float64{1, 0, 0}},
		{"Y", [3]float64{}, [3]float64{0, 1, 0}},
		{"Z", [3]float64{}, [3]float64{0, 0, 1}},
	}
}

func wallAxisChoices(patch study.PatchID, faceAxes map[study.PatchID]domain.Axis) []axisChoice {
	return append(cardinalAxisChoices(), roundFaceAxes([]study.PatchID{patch}, faceAxes)...)
}

func wallKindNames() []string {
	names := make([]string, len(wallKinds))
	for i, k := range wallKinds {
		names[i] = k.name
	}
	return names
}

func wallKindText(kind study.ConditionKind) string {
	i := slices.IndexFunc(wallKinds, func(k kindName) bool { return k.kind == kind })
	if i < 0 {
		return ""
	}
	return wallKinds[i].name
}

func wallValueLabel(kind study.ConditionKind) string {
	if kind == study.ConditionRotatingWall {
		return "Angular speed"
	}
	return "Speed"
}

func wallAxisLabel(kind study.ConditionKind) string {
	if kind == study.ConditionRotatingWall {
		return "Axis"
	}
	return "Direction"
}

func wallConditions(s study.Study) []study.Condition {
	var walls []study.Condition
	for _, c := range s.Conditions {
		if c.Kind.IsWall() {
			walls = append(walls, c)
		}
	}
	return walls
}

func hasWallCondition(s study.Study, patch study.PatchID) bool {
	return slices.ContainsFunc(s.Conditions, func(c study.Condition) bool { return c.Patch == patch && c.Kind.IsWall() })
}

func wallsNodeLabel(s StudyView) string {
	if !s.DefaultWallsKnown {
		return partLabels[wallsPart]
	}
	return fmt.Sprintf("%s (%d)", partLabels[wallsPart], s.DefaultWalls)
}

func wallsSummaryText(s StudyView) string {
	if !s.DefaultWallsKnown {
		return textWalls
	}
	if s.DefaultWalls == 1 {
		return "1 default wall. " + textWalls
	}
	return fmt.Sprintf("%d default walls. %s", s.DefaultWalls, textWalls)
}

func wallConditionTitle(patch study.PatchID) string {
	label := FaceLabel(patch)
	if label == "" {
		return string(patch)
	}
	return strings.ToUpper(label[:1]) + label[1:]
}

func wallNodes(v View, s StudyView, counts map[string]int) []wire.BrowserNodeSpec {
	walls := wallConditions(s.Entry.Study)
	if len(walls) == 0 {
		return nil
	}
	nodes := make([]wire.BrowserNodeSpec, len(walls))
	for i, c := range walls {
		row := WallRow(s.Entry.Study.ID, c.Patch)
		state := missing(counts[wallPrefix+string(c.Patch)])
		nodes[i] = wire.BrowserNodeSpec{
			ID: row, Label: wallKindText(c.Kind) + ", " + FaceLabel(c.Patch), IconSVG: iconWalls,
			Status: state.status, BadgeText: state.badge, Tooltip: wallNodeTooltip(c),
			Selected: v.Row == row,
			Menu:     []wire.BrowserMenuItem{{ID: MenuRemove, Label: "Remove", Disabled: v.ReadOnly != ""}},
		}
	}
	return nodes
}

func wallNodeTooltip(c study.Condition) string {
	if c.Kind == study.ConditionSlipWall {
		return "Slip wall on " + FaceLabel(c.Patch)
	}
	return fmt.Sprintf("%s wall on %s: %s", wallKindText(c.Kind), FaceLabel(c.Patch), ValueText(c.Value))
}

func (f form) walls() wire.PanelControlSpec {
	children := []wire.PanelControlSpec{client.PanelLabel("walls", wallsSummaryText(f.study))}
	for _, c := range wallConditions(f.study.Entry.Study) {
		children = append(children, f.wallConditionGroup(c))
	}
	children = append(children, f.locked(client.PanelButton("addWallCondition", "Add wall condition", CommandAddWallCondition)))
	return section("walls", "Walls", nil, children...)
}

func (f form) wallConditionGroup(c study.Condition) wire.PanelControlSpec {
	children := grid("wall."+string(c.Patch), f.wallConditionFields(c))
	if f.view.Row == WallRow(f.study.Entry.Study.ID, c.Patch) {
		children = append(children, f.locked(client.PanelButton("removeWall."+string(c.Patch), "Remove", CommandRemoveCondition)))
	}
	return wire.PanelControlSpec{
		Kind: types.PanelGroup, ID: "wall." + string(c.Patch), Title: wallConditionTitle(c.Patch), Children: children,
	}
}

func (f form) wallConditionFields(c study.Condition) []field {
	fields := []field{{"Condition", f.choice(controlKind+c.ID, wallKindNames(), wallKindText(c.Kind))}}
	if c.Kind == study.ConditionSlipWall {
		return fields
	}
	choices := wallAxisChoices(c.Patch, f.study.FaceAxes)
	axis := f.choice(controlAxis+c.ID, axisNames(choices), wallAxisLabelSelected(c, choices))
	axis.Placeholder = "Select an axis"
	return append(fields,
		field{wallValueLabel(c.Kind), f.number(controlValue+c.ID, numberText(c.Value.Value, -1))},
		field{"Unit", f.choice(controlUnit+c.ID, study.Units(c.Kind), c.Value.Unit)},
		field{wallAxisLabel(c.Kind), axis},
	)
}

func wallAxisLabelSelected(c study.Condition, choices []axisChoice) string {
	if c.Kind == study.ConditionRotatingWall {
		return axisLabel(c.Origin, c.Direction, choices)
	}
	n, ok := unitNormal(c.Direction)
	if !ok {
		return ""
	}
	for _, ch := range choices {
		if dot3(n, ch.axis) > 1-1e-6 {
			return ch.label
		}
	}
	return ""
}

func editWallKind(c *study.Condition, text string) error {
	i := slices.IndexFunc(wallKinds, func(k kindName) bool { return k.name == text })
	if i < 0 {
		return fmt.Errorf("%q: expected one of %s", text, strings.Join(wallKindNames(), ", "))
	}
	c.Kind = wallKinds[i].kind
	if c.Kind == study.ConditionSlipWall {
		c.Value, c.Direction, c.Origin = study.Quantity{}, [3]float64{}, [3]float64{}
		return nil
	}
	if units := study.Units(c.Kind); !slices.Contains(units, c.Value.Unit) {
		c.Value = study.Quantity{Unit: units[0]}
	}
	if c.Direction == ([3]float64{}) {
		c.Direction = [3]float64{1, 0, 0}
	}
	return nil
}

func editWallAxis(c *study.Condition, text string, faceAxes map[study.PatchID]domain.Axis) error {
	if !c.Kind.IsWall() || c.Kind == study.ConditionSlipWall {
		return fmt.Errorf("%q: condition %q does not use an axis", text, c.ID)
	}
	choices := wallAxisChoices(c.Patch, faceAxes)
	i := slices.IndexFunc(choices, func(ch axisChoice) bool { return ch.label == text })
	if i < 0 {
		return fmt.Errorf("%q: expected one of %s", text, strings.Join(axisNames(choices), ", "))
	}
	c.Direction = choices[i].axis
	if c.Kind == study.ConditionRotatingWall {
		c.Origin = choices[i].atM
	} else {
		c.Origin = [3]float64{}
	}
	return nil
}
