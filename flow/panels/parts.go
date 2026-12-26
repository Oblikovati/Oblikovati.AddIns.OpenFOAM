// SPDX-License-Identifier: GPL-3.0-or-later

package panels

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"oblikovati.org/flow/flow/study"
)

// studyPart is the part of a study without a row of its own, for example the body.
const studyPart = ""

// typedFields gives the row and the name of each typed control that names no condition.
var typedFields = map[string]struct{ part, name string }{
	"name":               {studyPart, "Name"},
	ControlInsideX:       {studyPart, "Inside point X"},
	ControlInsideY:       {studyPart, "Inside point Y"},
	ControlInsideZ:       {studyPart, "Inside point Z"},
	"temperature":        {fluidPart, "Temperature"},
	"density":            {fluidPart, "Density"},
	"viscosity":          {fluidPart, "Viscosity"},
	"cells":              {meshPart, "Cells across the opening"},
	"layers":             {meshPart, "Layers at the walls"},
	"layerGrowth":        {meshPart, "Layer growth"},
	"iterations":         {solvePart, "Iterations"},
	"velocityRelaxation": {solvePart, "Velocity relaxation"},
}

// shortcoming is one thing that a run still needs. The list has one line for it, and each
// count has it one time, so the user finds as many lines as the number says.
type shortcoming struct{ part, text string }

// shortcomings has the findings in their order, and then the texts that the user must correct.
func shortcomings(s StudyView) []shortcoming {
	var all []shortcoming
	names := openingNames(s)
	add := func(part, field, text string) {
		one := shortcoming{part, shortcomingText(part, field, text, names)}
		if !slices.Contains(all, one) {
			all = append(all, one)
		}
	}
	for _, f := range s.Findings {
		add(partOfTarget(f.Target, s.Entry.Study), "", findingText(f))
	}
	for _, control := range slices.Sorted(maps.Keys(s.Drafts)) {
		if _, isView := ViewOf(control); !isView {
			add(partOfControl(control, s.Entry.Study), typedFields[control].name, textDraft)
		}
	}
	return all
}

func shortcomingText(part, field, text string, names map[study.PatchID]string) string {
	if patch, isOpening := strings.CutPrefix(part, openingPrefix); isOpening {
		field = names[study.PatchID(patch)]
	}
	if patch, isWall := strings.CutPrefix(part, wallPrefix); isWall {
		field = wallConditionTitle(study.PatchID(patch))
	}
	if field != "" {
		return field + ": " + text
	}
	return text
}

// FirstMissing gives the row where the user repairs the first thing that a run needs, and its
// text from Missing. It is false for a study that is ready.
//
//	row, text, found := panels.FirstMissing(view.Studies[0])
func FirstMissing(s StudyView) (row, text string, found bool) {
	all := shortcomings(s)
	if len(all) == 0 {
		return "", "", false
	}
	return rowOfPart(s.Entry.Study.ID, all[0].part), all[0].text, true
}

// missingByPart gives the count of each row. The row of all openings also has those of each
// opening, because the user can close it.
func missingByPart(s StudyView) map[string]int {
	counts := map[string]int{}
	for _, one := range shortcomings(s) {
		counts[one.part]++
		if strings.HasPrefix(one.part, openingPrefix) {
			counts[openingsPart]++
		}
		if strings.HasPrefix(one.part, wallPrefix) {
			counts[wallsPart]++
		}
	}
	return counts
}

// noticeOf gives the text for an opening, or "".
func (s StudyView) noticeOf(patch study.PatchID) string {
	i := slices.IndexFunc(s.Notices, func(f study.Finding) bool { return f.Target == string(patch) })
	if i < 0 {
		return ""
	}
	return findingText(s.Notices[i])
}

// partOfTarget reads the target of a finding. A target is a field of the study, a patch, or a
// condition.
func partOfTarget(target string, s study.Study) string {
	field, _, _ := strings.Cut(target, ".")
	switch field {
	case "domain":
		return studyPart
	case "fluid":
		return fluidPart
	case "openings":
		return openingsPart
	case "mesh":
		return meshPart
	case "stop":
		return solvePart
	}
	if i := conditionIndex(s, target); i >= 0 {
		return partOfPatch(s.Conditions[i].Patch, s)
	}
	return partOfPatch(study.PatchID(target), s)
}

func partOfControl(control string, s study.Study) string {
	if condition, isOfOne := ConditionOf(control); isOfOne {
		return partOfTarget(condition, s)
	}
	return typedFields[control].part
}

// ConditionOf gives the ID of the condition that a control changes. The other controls are for
// the full study.
//
//	id, isOfOne := panels.ConditionOf("value:C1") // "C1", true
func ConditionOf(control string) (id string, isOfOne bool) {
	_, id, isOfOne = strings.Cut(control, ":")
	return id, isOfOne
}

// partOfPatch gives the row of all openings for an opening that the study does not have.
func partOfPatch(patch study.PatchID, s study.Study) string {
	if patch.Kind() == study.PatchFace {
		if hasWallCondition(s, patch) {
			return wallPrefix + string(patch)
		}
		return wallsPart
	}
	if slices.ContainsFunc(s.Openings, func(o study.Opening) bool { return o.Patch == patch }) {
		return openingPrefix + string(patch)
	}
	return openingsPart
}

func conditionIndex(s study.Study, id string) int {
	return slices.IndexFunc(s.Conditions, func(c study.Condition) bool { return c.ID == id })
}

// openingNames numbers the inlets, the outlets, and the other openings in the order of the
// study, for example "Inlet 1". The user never sees a patch ID.
func openingNames(s StudyView) map[study.PatchID]string {
	names, counts := map[study.PatchID]string{}, map[string]int{}
	for _, o := range s.Openings {
		sort := "Opening"
		switch {
		case o.Condition.Kind.IsInlet():
			sort = "Inlet"
		case o.Condition.Kind.IsOutlet():
			sort = "Outlet"
		}
		counts[sort]++
		names[o.Patch] = fmt.Sprintf("%s %d", sort, counts[sort])
	}
	return names
}

func openingIcon(kind study.ConditionKind) string {
	if kind.IsInlet() {
		return iconInlet
	}
	return iconOutlet
}
