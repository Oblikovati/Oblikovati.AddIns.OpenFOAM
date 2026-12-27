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

// OpeningTaskPanel is the ID of the panel for a new opening. The pick in the view has the same
// ID.
const OpeningTaskPanel = "flow.opening"

// ControlOpeningValue is the only control of the panel that the user types.
const ControlOpeningValue = "value"

// The other controls of the panel for a new opening.
const (
	draftLoop = "loop"
	draftKind = "kind"
	draftUnit = "unit"
)

// OpeningDraft is an opening that the study does not have yet.
type OpeningDraft struct {
	Inlet    bool
	FaceKey  string       // "" before a click on a face
	Loops    []LoopChoice // the openings of the face, largest first; the face itself last
	Selected int
	Kind     study.ConditionKind
	Value    study.Quantity
	Text     string // the value as the user typed it, or "" without a value
	Problem  string // why OK is not possible, or ""
}

// LoopChoice is one opening of the face.
type LoopChoice struct {
	WholeFace  bool // the opening is the face itself, for a body that is the fluid
	DiameterMM float64
	Center     domain.Point // in metres
	Fault      string       // why the user cannot have it, or ""
	// FrontInPart tells that the part goes beyond the free space in front of the opening.
	FrontInPart bool
}

// NewOpeningDraft gives the first values. An inlet has no value, because nobody can guess the
// flow. An outlet has the pressure 0, to which the other pressures are then relative.
//
//	draft := panels.NewOpeningDraft(true)
func NewOpeningDraft(inlet bool) OpeningDraft {
	d := OpeningDraft{Inlet: inlet, Kind: study.ConditionFlowRateInlet}
	if !inlet {
		d.Kind, d.Text = study.ConditionPressureOutlet, "0"
	}
	d.Value.Unit = study.Units(d.Kind)[0]
	return d
}

// EditOpening gives the draft after an edit. It ignores a choice that the panel does not have,
// because an event can be older than the panel. A wrong value stays as a text, and
// OpeningProblem then has the reason.
//
//	draft = panels.EditOpening(draft, "value", "0.5")
func EditOpening(d OpeningDraft, control, text string) OpeningDraft {
	switch control {
	case draftLoop:
		if i := slices.Index(loopNames(d.Loops), text); i >= 0 {
			d.Selected = i
		}
	case ControlOpeningValue:
		d.Text = text
		if value, err := parseNumber(text); err == nil {
			d.Value.Value = value
		}
	case draftKind, draftUnit:
		return editDraftCondition(d, control, text)
	}
	return d
}

// editDraftCondition has the rules of the inspector. A value of a different sort goes away.
func editDraftCondition(d OpeningDraft, control, text string) OpeningDraft {
	c, edit := study.Condition{Kind: d.Kind, Value: d.Value}, editUnit
	if control == draftKind {
		edit = editKind
	}
	if err := edit(&c, text); err != nil || c.Kind.IsInlet() != d.Inlet {
		return d
	}
	if control == draftKind && c.Value.Unit != d.Value.Unit {
		d.Text = ""
	}
	d.Kind, d.Value = c.Kind, c.Value
	return d
}

// OpeningProblem tells what the user must still do before OK, or "". It does not know why a
// click found nothing.
//
//	draft.Problem = panels.OpeningProblem(draft)
func OpeningProblem(d OpeningDraft) string {
	if d.FaceKey == "" || len(d.Loops) == 0 {
		return textClickFace
	}
	if fault := d.Loops[d.Selected].Fault; fault != "" {
		return fault
	}
	if strings.TrimSpace(d.Text) == "" {
		return textGiveValue
	}
	if _, err := parseNumber(d.Text); err != nil {
		return err.Error()
	}
	findings := study.Check(study.Study{Conditions: []study.Condition{{Kind: d.Kind, Value: d.Value}}})
	if slices.ContainsFunc(findings, func(f study.Finding) bool { return f.Code == study.CodeConditionNotAbove0 }) {
		return findingTexts[study.CodeConditionNotAbove0]
	}
	return ""
}

// OpeningPanel gives the task panel for a new opening. OK is disabled while the draft has a
// problem. The warning and the problem are the last controls, so that no field moves below the
// mouse.
//
//	_, err := link.Client().TaskPanels().Show(panels.OpeningPanel(draft))
func OpeningPanel(d OpeningDraft) wire.TaskPanelSpec {
	panel := wire.TaskPanelSpec{ID: OpeningTaskPanel, Title: "Add outlet", OKDisabled: d.Problem != ""}
	var fields []field
	if len(d.Loops) != 0 {
		fields = append(fields, field{"Opening", loopControl(d)})
	}
	if d.Inlet {
		panel.Title = "Add inlet"
	}
	fields = append(fields, field{"Condition", client.PanelDropdown(draftKind, "", openingKindNames(d.Inlet), kindText(d.Kind))})
	panel.Controls = grid("draft", append(fields,
		field{valueLabel(d.Kind), client.PanelValueEditor(ControlOpeningValue, "", d.Text)},
		field{"Unit", client.PanelDropdown(draftUnit, "", study.Units(d.Kind), d.Value.Unit)},
	))
	if d.frontIsInPart() {
		panel.Controls = append(panel.Controls, noticeCallout("notice", findingTexts[domain.CodeFrontInPart]))
	}
	if d.Problem != "" {
		panel.Controls = append(panel.Controls, problemCallout(d.Problem))
	}
	return panel
}

func (d OpeningDraft) frontIsInPart() bool {
	return len(d.Loops) != 0 && d.Loops[d.Selected].Fault == "" && d.Loops[d.Selected].FrontInPart
}

// FirstLoop gives the best first choice: an opening that the user can have and that has no
// warning about the space in front of it, then one that the user can have, then the first one.
//
//	draft.Selected = panels.FirstLoop(draft.Loops)
func FirstLoop(loops []LoopChoice) int {
	best := slices.IndexFunc(loops, func(l LoopChoice) bool { return l.Fault == "" && !l.FrontInPart })
	if best < 0 {
		best = slices.IndexFunc(loops, func(l LoopChoice) bool { return l.Fault == "" })
	}
	return max(best, 0)
}

func problemCallout(problem string) wire.PanelControlSpec {
	if problem == textClickFace || problem == textGiveValue {
		return callout("problem", "Next step", problem, types.CalloutInfo)
	}
	return callout("problem", "Not possible", problem, types.CalloutWarning)
}

func valueLabel(kind study.ConditionKind) string {
	switch kind {
	case study.ConditionFlowRateInlet, study.ConditionFlowRateOutlet:
		return "Volume flow"
	case study.ConditionMassFlowInlet, study.ConditionMassFlowOutlet:
		return "Mass flow"
	case study.ConditionVelocityInlet:
		return "Speed"
	}
	return "Pressure"
}

func openingKindNames(inlet bool) []string {
	var names []string
	for _, k := range flowKinds {
		if k.kind.IsInlet() == inlet {
			names = append(names, k.name)
		}
	}
	return names
}

// loopControl is a list only when the user has a choice.
func loopControl(d OpeningDraft) wire.PanelControlSpec {
	if len(d.Loops) == 1 {
		return client.PanelLabel(draftLoop, loopText(d.Loops[0]))
	}
	names := loopNames(d.Loops)
	return client.PanelDropdown(draftLoop, "", names, names[d.Selected])
}

// loopNames has a number for each one, because two openings can have equal sizes.
func loopNames(loops []LoopChoice) []string {
	names := make([]string, len(loops))
	for i, l := range loops {
		names[i] = fmt.Sprintf("%d: %s", i+1, loopText(l))
	}
	return names
}

func loopText(l LoopChoice) string {
	size := readable(l.DiameterMM) + " mm"
	if l.DiameterMM == 0 {
		size = "not possible"
	}
	if l.WholeFace {
		return "Complete face, " + size
	}
	return size
}

// ValueText is a value with its unit, as the user gave it.
//
//	text := panels.ValueText(condition.Value) // "0.5 l/min"
func ValueText(q study.Quantity) string { return numberText(q.Value, -1) + " " + q.Unit }
