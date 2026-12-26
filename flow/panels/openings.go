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
	return section("openings", "Openings", nil, append(groups, f.addButtons(), client.PanelLabel("walls", textWalls))...)
}

func (f form) addButtons() wire.PanelControlSpec {
	return wire.PanelControlSpec{
		Kind: types.PanelGrid, ID: "grid.add", ColumnGap: 6,
		Columns: []types.GridTrack{{Kind: types.GridTrackFraction, Value: 1}, {Kind: types.GridTrackFraction, Value: 1}},
		Children: []wire.PanelControlSpec{
			f.locked(client.PanelButton("addInlet", "Add inlet", CommandAddInlet)),
			f.locked(client.PanelButton("addOutlet", "Add outlet", CommandAddOutlet)),
		},
	}
}

func (f form) opening(o OpeningView, name string) wire.PanelControlSpec {
	id := string(o.Patch)
	group := wire.PanelControlSpec{Kind: types.PanelGroup, ID: "opening." + id, Title: name}
	group.Children = f.condition(o)
	if notice := f.study.noticeOf(o.Patch); notice != "" {
		group.Children = append(group.Children, noticeCallout("notice."+id, notice))
	}
	return group
}

// noticeCallout is a text that the user must know and that stops nothing.
func noticeCallout(id, text string) wire.PanelControlSpec {
	return callout(id, "Examine this opening", text, types.CalloutWarning)
}

func (f form) condition(o OpeningView) []wire.PanelControlSpec {
	id, c := string(o.Patch), o.Condition
	if c.ID == "" {
		return []wire.PanelControlSpec{client.PanelLabel("noCondition."+id, findingTexts[study.CodeConditionMissing])}
	}
	return grid("opening."+id, append([]field{
		{"Condition", f.choice(controlKind+c.ID, flowKindNames(), kindText(c.Kind))},
		{"Value", f.number(controlValue+c.ID, numberText(c.Value.Value, -1))},
		{"Unit", f.choice(controlUnit+c.ID, study.Units(c.Kind), c.Value.Unit)},
	}, measures(o)...))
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
	if !o.Known && !o.Condition.Kind.IsInlet() {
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
