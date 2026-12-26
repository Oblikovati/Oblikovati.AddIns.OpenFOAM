// SPDX-License-Identifier: GPL-3.0-or-later

package panels

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/studybook"
)

// Control IDs and prefixes for the results display and view controls in the inspector.
const (
	ControlQuantity  = "view.quantity"
	ControlShowWalls = "view.walls"

	sectionNamePrefix      = "section.name."
	sectionDirectionPrefix = "section.direction."
	sectionPositionPrefix  = "section.position."
	sectionLimitPrefix     = "section.limit."
)

// SectionNameControl returns the inspector control ID for a section's name.
//
//	id := panels.SectionNameControl("V0001") // "section.name.V0001"
func SectionNameControl(viewID string) string { return sectionNamePrefix + viewID }

// SectionDirectionControl returns the inspector control ID for a section's direction choice.
//
//	id := panels.SectionDirectionControl("V0001") // "section.direction.V0001"
func SectionDirectionControl(viewID string) string { return sectionDirectionPrefix + viewID }

// SectionPositionControl returns the inspector control ID for a section's position in mm.
//
//	id := panels.SectionPositionControl("V0001") // "section.position.V0001"
func SectionPositionControl(viewID string) string { return sectionPositionPrefix + viewID }

// SectionLimitControl returns the inspector control ID for a section's cube limit in mm.
//
//	id := panels.SectionLimitControl("V0001") // "section.limit.V0001"
func SectionLimitControl(viewID string) string { return sectionLimitPrefix + viewID }

// ViewOf returns the view ID when control belongs to a view's inspector fields.
//
//	id, ok := panels.ViewOf("section.position.V0001") // "V0001", true
func ViewOf(control string) (id string, isView bool) {
	for _, prefix := range []string{
		sectionNamePrefix, sectionDirectionPrefix, sectionPositionPrefix, sectionLimitPrefix,
		streamNamePrefix, streamCountPrefix, probeNamePrefix, forceNamePrefix, forceAxisPrefix,
	} {
		if id, ok := strings.CutPrefix(control, prefix); ok && id != "" {
			return id, true
		}
	}
	return "", false
}

// PositionOfDirection returns the position control ID paired with a section direction control.
//
//	pos, ok := panels.PositionOfDirection("section.direction.V0001") // "section.position.V0001", true
func PositionOfDirection(control string) (position string, isDirection bool) {
	id, ok := strings.CutPrefix(control, sectionDirectionPrefix)
	if !ok || id == "" {
		return "", false
	}
	return SectionPositionControl(id), true
}

func isTypedViewControl(control string) bool {
	return strings.HasPrefix(control, sectionNamePrefix) ||
		strings.HasPrefix(control, sectionPositionPrefix) ||
		strings.HasPrefix(control, sectionLimitPrefix) ||
		strings.HasPrefix(control, streamNamePrefix) ||
		strings.HasPrefix(control, streamCountPrefix) ||
		strings.HasPrefix(control, probeNamePrefix) ||
		strings.HasPrefix(control, forceNamePrefix)
}

type quantityChoice struct {
	quantity studybook.Quantity
	label    string
}

var quantityChoices = []quantityChoice{
	{studybook.Pressure, "Pressure"},
	{studybook.Speed, "Velocity"},
	{studybook.Shear, "Wall shear stress"},
}

func quantityOptions() []string {
	options := make([]string, len(quantityChoices))
	for i, c := range quantityChoices {
		options[i] = c.label
	}
	return options
}

func quantityLabel(q studybook.Quantity) string {
	for _, c := range quantityChoices {
		if c.quantity == q {
			return c.label
		}
	}
	return quantityChoices[0].label
}

func editQuantity(entry *studybook.Entry, text string) error {
	i := slices.IndexFunc(quantityChoices, func(c quantityChoice) bool { return c.label == text })
	if i < 0 {
		return fmt.Errorf("%q: expected one of %s", text, strings.Join(quantityOptions(), ", "))
	}
	entry.Views.Quantity = quantityChoices[i].quantity
	return nil
}

func editShowWalls(entry *studybook.Entry, text string) error {
	shown, err := strconv.ParseBool(strings.TrimSpace(text))
	if err != nil {
		return fmt.Errorf("%q: expected \"true\" or \"false\"", text)
	}
	entry.Views.NoWalls = !shown
	return nil
}

func viewControls(f form) []wire.PanelControlSpec {
	views := f.study.Entry.Views
	qty := views.EffectiveQuantity()
	controls := grid("views", []field{
		{"Quantity", f.choice(ControlQuantity, quantityOptions(), quantityLabel(qty))},
	})
	controls = append(controls,
		f.locked(client.PanelCheckBox(ControlShowWalls, "Walls", !views.NoWalls)),
		f.locked(client.PanelButton("addSection", "Add section", CommandAddSection)),
		f.locked(client.PanelButton("addStreamlines", "Add streamlines", CommandAddStreamlines)),
		f.locked(client.PanelButton("addStreamPoint", "Streamlines from point", CommandAddStreamPoint)),
		f.locked(client.PanelButton("addProbe", "Read a value", CommandAddProbe)),
		f.locked(client.PanelButton("addForce", "Add force", CommandAddForce)),
	)
	if qty == studybook.Shear {
		controls = append(controls, client.PanelLabel("shearOnlyWalls", textShearOnlyWalls))
	}
	for _, item := range viewItems(views) {
		controls = append(controls, client.PanelLabel("view."+item.id, viewLine(item, qty, f.study.MissingViews[item.id])))
	}
	return controls
}

func selectedViewControls(f form) []wire.PanelControlSpec {
	studyID, viewID, isView := ParseViewRow(f.view.Row)
	if !isView || studyID != f.study.Entry.Study.ID {
		return nil
	}
	if sec, found := f.study.Entry.Views.FindSection(viewID); found {
		return []wire.PanelControlSpec{f.sectionPanel(*sec)}
	}
	if st, found := f.study.Entry.Views.FindStream(viewID); found {
		return []wire.PanelControlSpec{f.streamPanel(*st)}
	}
	if p, found := f.study.Entry.Views.FindProbe(viewID); found {
		return []wire.PanelControlSpec{f.probePanel(*p)}
	}
	if fg, found := f.study.Entry.Views.FindForce(viewID); found {
		return []wire.PanelControlSpec{f.forcePanel(*fg)}
	}
	return nil
}

func (f form) sectionPanel(sec studybook.Section) wire.PanelControlSpec {
	choices := directionChoices(f.study.Openings)
	dir := f.choice(SectionDirectionControl(sec.ID), directionNames(choices), directionLabel(sec.Normal, choices))
	dir.Placeholder = "Select a direction"
	limit := f.number(SectionLimitControl(sec.ID), sectionLimitText(sec.SizeM))
	limit.Placeholder = "No limit"
	fields := []field{
		{"Name", f.typed(client.PanelTextBox(SectionNameControl(sec.ID), "", sec.Name))},
		{"Direction", dir},
		{"Position, mm", f.number(SectionPositionControl(sec.ID), sectionPositionText(sec))},
		{"Limit, mm", limit},
	}
	children := append(grid("section."+sec.ID, fields), f.locked(client.PanelButton("removeView", "Remove", CommandRemoveView)))
	return wire.PanelControlSpec{
		Kind: types.PanelGroup, ID: "sectionView." + sec.ID, Title: cmp.Or(sec.Name, sec.ID), Children: children,
	}
}

func viewLine(item viewItem, qty studybook.Quantity, reason string) string {
	if reason != "" {
		return item.name + " — Missing: " + reason
	}
	if qty == studybook.Shear && item.hiddenOnShear {
		return item.name + " — hidden for wall shear stress"
	}
	return item.name + " (" + item.kind + ")"
}

type directionChoice struct {
	label  string
	normal [3]float64
}

func directionChoices(openings []OpeningView) []directionChoice {
	choices := []directionChoice{
		{"X", [3]float64{1, 0, 0}},
		{"Y", [3]float64{0, 1, 0}},
		{"Z", [3]float64{0, 0, 1}},
	}
	names := openingNames(StudyView{Openings: openings})
	for _, o := range openings {
		if n, ok := unitNormal(o.Normal); ok {
			choices = append(choices, directionChoice{names[o.Patch], n})
		}
	}
	return choices
}

func directionNames(choices []directionChoice) []string {
	names := make([]string, len(choices))
	for i, c := range choices {
		names[i] = c.label
	}
	return names
}

func directionLabel(normal [3]float64, choices []directionChoice) string {
	n, ok := unitNormal(normal)
	if !ok {
		return ""
	}
	for _, c := range choices {
		if dot3(n, c.normal) > 1-1e-6 {
			return c.label
		}
	}
	return ""
}

func sectionPositionText(sec studybook.Section) string {
	n, ok := unitNormal(sec.Normal)
	if !ok {
		return "0"
	}
	posMM := dot3(sec.AtM, n) * mmPerMetre
	if math.Abs(posMM) < 1e-9 {
		posMM = 0
	}
	return numberText(posMM, 6)
}

func sectionLimitText(sizeM float64) string {
	if sizeM <= 0 {
		return ""
	}
	return numberText(sizeM*mmPerMetre, 6)
}

func editSection(entry *studybook.Entry, e Edit) (bool, error) {
	viewID, isView := ViewOf(e.Control)
	if !isView {
		return false, nil
	}
	sec, found := entry.Views.FindSection(viewID)
	if !found {
		return false, nil
	}
	switch {
	case strings.HasPrefix(e.Control, sectionNamePrefix):
		return true, editSectionName(sec, e.Text)
	case strings.HasPrefix(e.Control, sectionDirectionPrefix):
		return true, editSectionDirection(sec, e.Text, e.Openings)
	case strings.HasPrefix(e.Control, sectionPositionPrefix):
		return true, editSectionPosition(sec, e.Text)
	case strings.HasPrefix(e.Control, sectionLimitPrefix):
		return true, editSectionLimit(sec, e.Text)
	}
	return false, nil
}

func editSectionName(sec *studybook.Section, text string) error {
	name := strings.TrimSpace(text)
	if name == "" || len([]rune(name)) > LongestName {
		return fmt.Errorf("%q: expected a name of 1 to %d letters, for example Mid", text, LongestName)
	}
	sec.Name = name
	return nil
}

func editSectionDirection(sec *studybook.Section, text string, openings []OpeningView) error {
	choices := directionChoices(openings)
	i := slices.IndexFunc(choices, func(c directionChoice) bool { return c.label == text })
	if i < 0 {
		return fmt.Errorf("%q: expected one of %s", text, strings.Join(directionNames(choices), ", "))
	}
	sec.Normal = choices[i].normal
	return nil
}

func editSectionPosition(sec *studybook.Section, text string) error {
	posMM, err := parseNumber(text)
	if err != nil {
		return err
	}
	n, ok := unitNormal(sec.Normal)
	if !ok {
		return fmt.Errorf("%q: the section has no direction, expected X, Y, Z, or an opening", text)
	}
	delta := posMM/mmPerMetre - dot3(sec.AtM, n)
	sec.AtM = [3]float64{sec.AtM[0] + delta*n[0], sec.AtM[1] + delta*n[1], sec.AtM[2] + delta*n[2]}
	return nil
}

func editSectionLimit(sec *studybook.Section, text string) error {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		sec.SizeM = 0
		return nil
	}
	mm, err := parseNumber(trimmed)
	if err != nil {
		return err
	}
	if mm <= 0 {
		return fmt.Errorf("%q: expected a positive number in mm or empty for no limit, for example 40", text)
	}
	sec.SizeM = mm / mmPerMetre
	return nil
}

func unitNormal(v [3]float64) ([3]float64, bool) {
	length := math.Sqrt(dot3(v, v))
	if !(length > 0) || math.IsInf(length, 0) {
		return [3]float64{}, false
	}
	return [3]float64{v[0] / length, v[1] / length, v[2] / length}, true
}

func dot3(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
