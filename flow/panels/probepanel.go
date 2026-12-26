// SPDX-License-Identifier: GPL-3.0-or-later

package panels

import (
	"cmp"
	"fmt"
	"strings"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/studybook"
)

// ProbeTaskPanel is the ID of the task panel and graphic pick for reading values at a point.
const ProbeTaskPanel = "flow.probe"

const probeNamePrefix = "probe.name."

// ProbeNameControl returns the inspector control ID for a probe's editable name.
//
//	id := panels.ProbeNameControl("V0003") // "probe.name.V0003"
func ProbeNameControl(viewID string) string { return probeNamePrefix + viewID }

// ProbeDraft holds the reading from the last click in the probe tool before Keep.
type ProbeDraft struct {
	HasPoint     bool
	AtM          [3]float64 // clicked point in metres
	DistanceM    float64    // distance to the nearest sample point in metres
	OnWall       bool
	PressureUnit string // display unit for pressure, e.g. "Pa"
	HasPressure  bool
	PressurePa   float64
	HasSpeed     bool
	SpeedMS      float64
	HasShear     bool
	ShearPa      float64
	Problem      string // refusal from the last click, or ""
}

// ProbePanel returns the task panel for reading values on a wall, section, or streamline.
//
//	_, err := link.Client().TaskPanels().Show(panels.ProbePanel(draft))
func ProbePanel(d ProbeDraft) wire.TaskPanelSpec {
	panel := wire.TaskPanelSpec{
		ID:         ProbeTaskPanel,
		Title:      "Read a value",
		OKLabel:    "Keep",
		OKDisabled: !d.HasPoint,
		Controls:   probeDraftControls(d),
	}
	if d.Problem != "" {
		panel.Controls = append(panel.Controls, callout("problem", "Not possible", d.Problem, types.CalloutWarning))
	}
	return panel
}

func probeDraftControls(d ProbeDraft) []wire.PanelControlSpec {
	if !d.HasPoint {
		return []wire.PanelControlSpec{
			callout("hint", "Next step", "Click a wall, section, or streamline in the result to read its value.", types.CalloutInfo),
		}
	}
	fields := []field{
		readout("point", "Point, mm", pointMMText(d.AtM)),
		readout("distance", "Distance, mm", compact(d.DistanceM*mmPerMetre, usualDigits)),
	}
	fields = append(fields, probeDraftReadings(d)...)
	hint := callout("hint", "Next step", "Click Keep to add this probe to the results table, or click another point.", types.CalloutInfo)
	return append(grid("probeDraft", fields), hint)
}

func probeDraftReadings(d ProbeDraft) []field {
	var fields []field
	if d.HasPressure {
		fields = append(fields, readout("pressure", "Pressure", pressureText(d.PressurePa, cmp.Or(d.PressureUnit, "Pa"))))
	}
	if d.HasSpeed {
		fields = append(fields, readout("speed", "Velocity", compact(d.SpeedMS, usualDigits)+" m/s"))
	}
	if d.HasShear {
		fields = append(fields, readout("shear", "Wall shear stress", pressureText(d.ShearPa, "Pa")))
	}
	return fields
}

func (f form) probePanel(p studybook.Probe) wire.PanelControlSpec {
	fields := []field{
		{"Name", f.typed(client.PanelTextBox(ProbeNameControl(p.ID), "", p.Name))},
		readout("probePosition."+p.ID, "Position, mm", pointMMText(p.AtM)),
		readout("probePlace."+p.ID, "Location", probeLocation(p.OnWall)),
	}
	values := probeValueFields(p.ID, f.study.Entry)
	fields = append(fields, values...)
	children := grid("probe."+p.ID, fields)
	if missing := f.probeMissingText(p.ID, len(values)); missing != "" {
		children = append(children, callout("probeMissing."+p.ID, "Not in the fluid", missing, types.CalloutWarning))
	}
	children = append(children, f.locked(client.PanelButton("removeView", "Remove", CommandRemoveView)))
	return wire.PanelControlSpec{
		Kind: types.PanelGroup, ID: "probeView." + p.ID, Title: cmp.Or(p.Name, p.ID), Children: children,
	}
}

func probeLocation(onWall bool) string {
	if onWall {
		return "Wall"
	}
	return "Fluid"
}

func (f form) probeMissingText(viewID string, valueCount int) string {
	if reason := f.study.MissingViews[viewID]; reason != "" {
		return reason
	}
	if valueCount == 0 && f.study.Entry.Run != nil && f.study.Entry.Run.Outcome.CanSample() && f.view.Pressure != PressureComes {
		return "not in the fluid"
	}
	return ""
}

func probeValueFields(viewID string, entry studybook.Entry) []field {
	if entry.Run == nil {
		return nil
	}
	prefix := "probe." + viewID + "."
	unit := pressureUnit(entry)
	var fields []field
	for _, v := range entry.Run.ViewValues {
		qty, ok := strings.CutPrefix(v.Name, prefix)
		if !ok {
			continue
		}
		fields = append(fields, readout("probeValue."+viewID+"."+qty, probeQuantityLabel(qty), shownValue(v, unit)))
	}
	return fields
}

func probeQuantityLabel(qty string) string {
	switch qty {
	case "pressure":
		return "Pressure"
	case "speed":
		return "Velocity"
	case "shear":
		return "Wall shear stress"
	}
	return qty
}

func probeTableName(rest string, probes []studybook.Probe) string {
	id, qty, _ := strings.Cut(rest, ".")
	label := id
	for _, p := range probes {
		if p.ID == id {
			label = cmp.Or(p.Name, p.ID)
			break
		}
	}
	switch qty {
	case "pressure":
		return label + ", p"
	case "speed":
		return label + ", U"
	case "shear":
		return label + ", shear"
	}
	return label
}

func editProbe(entry *studybook.Entry, e Edit) (bool, error) {
	viewID, isView := ViewOf(e.Control)
	if !isView || !strings.HasPrefix(e.Control, probeNamePrefix) {
		return false, nil
	}
	p, found := entry.Views.FindProbe(viewID)
	if !found {
		return false, nil
	}
	return true, editProbeName(p, e.Text)
}

func editProbeName(p *studybook.Probe, text string) error {
	name := strings.TrimSpace(text)
	if name == "" || len([]rune(name)) > LongestName {
		return fmt.Errorf("%q: expected a name of 1 to %d letters, for example Axis", text, LongestName)
	}
	p.Name = name
	return nil
}
