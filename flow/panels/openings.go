// SPDX-License-Identifier: GPL-3.0-or-later

package panels

import (
	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/study"
)

const mmPerMetre = 1000

func (f form) openings() wire.PanelControlSpec {
	var groups []wire.PanelControlSpec
	if len(f.study.Openings) == 0 {
		groups = append(groups, client.PanelLabel("noOpenings", textNoOpenings))
	}
	names := openingNames(f.study)
	for _, o := range f.study.Openings {
		groups = append(groups, f.opening(o, names[o.Patch]))
	}
	return section("openings", "Openings", nil, append(groups, addButtons(), client.PanelLabel("walls", textWalls))...)
}

// addButtons has the places of two commands that do not exist yet.
func addButtons() wire.PanelControlSpec {
	buttons := wire.PanelControlSpec{
		Kind: types.PanelGrid, ID: "grid.add", ColumnGap: 6,
		Columns: []types.GridTrack{{Kind: types.GridTrackFraction, Value: 1}, {Kind: types.GridTrackFraction, Value: 1}},
		Children: []wire.PanelControlSpec{
			client.PanelButton("addInlet", "Add inlet", CommandAddInlet),
			client.PanelButton("addOutlet", "Add outlet", CommandAddOutlet),
		},
	}
	for i := range buttons.Children {
		buttons.Children[i].Enabled = new(false)
	}
	return buttons
}

func (f form) opening(o OpeningView, name string) wire.PanelControlSpec {
	id := string(o.Patch)
	group := wire.PanelControlSpec{Kind: types.PanelGroup, ID: "opening." + id, Title: name}
	if o.Condition.ID == "" {
		group.Children = append(group.Children, client.PanelLabel("noCondition."+id, findingTexts[study.CodeConditionMissing]))
		return group
	}
	c := o.Condition
	group.Children = grid("opening."+id, append([]field{
		{"Condition", f.choice(controlKind+c.ID, flowKindNames(), kindText(c.Kind))},
		{"Value", f.number(controlValue+c.ID, numberText(c.Value.Value, -1))},
		{"Unit", f.choice(controlUnit+c.ID, study.Units(c.Kind), c.Value.Unit)},
	}, measures(o)...))
	return group
}

// measures shows the Reynolds number with the two values that it comes from. The speed in an
// outlet is a result, so an outlet without a known speed has only its diameter.
func measures(o OpeningView) []field {
	id := string(o.Patch)
	diameter, speed, reynolds := notKnown, notKnown, notKnown
	if o.DiameterM > 0 {
		diameter = readable(o.DiameterM*mmPerMetre) + " mm"
	}
	size := readout("diameter."+id, "Diameter", diameter)
	if !o.Known && !isInlet(o.Condition.Kind) {
		return []field{size}
	}
	if o.Known {
		speed, reynolds = readable(o.SpeedMS*mmPerMetre)+" mm/s", readable(o.Reynolds)
	}
	return []field{
		size,
		readout("speed."+id, "Speed", speed),
		readout("reynolds."+id, "Reynolds number", reynolds),
	}
}
