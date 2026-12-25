// SPDX-License-Identifier: GPL-3.0-or-later

package panels

import (
	"fmt"
	"slices"
	"strings"

	"oblikovati.org/flow/flow/study"
)

// studyPart is the part of a study without a row of its own, for example the body.
const studyPart = ""

// controlParts gives the row of each control that names no condition.
var controlParts = map[string]string{
	"name": studyPart, "body": studyPart, "domain": studyPart,
	"fluid": fluidPart, "temperature": fluidPart, "density": fluidPart, "viscosity": fluidPart,
	"cells": meshPart, "layers": meshPart, "iterations": solvePart,
}

// missingByPart counts the findings and the drafts for each row. The row of all openings also
// has those of each opening, because the user can close it.
func missingByPart(s StudyView) map[string]int {
	counts := map[string]int{}
	add := func(part string) {
		counts[part]++
		if strings.HasPrefix(part, openingPrefix) {
			counts[openingsPart]++
		}
	}
	for _, f := range s.Findings {
		add(partOfTarget(f.Target, s.Entry.Study))
	}
	for control := range s.Drafts {
		add(partOfControl(control, s.Entry.Study))
	}
	return counts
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
	_, condition, isCondition := strings.Cut(control, ":")
	if isCondition {
		return partOfTarget(condition, s)
	}
	return controlParts[control]
}

// partOfPatch gives the row of all openings for an opening that the study does not have.
func partOfPatch(patch study.PatchID, s study.Study) string {
	if patch.Kind() == study.PatchFace {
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

func isInlet(kind study.ConditionKind) bool {
	return kind == study.ConditionFlowRateInlet || kind == study.ConditionVelocityInlet || kind == study.ConditionTotalPressureInlet
}

// openingNames numbers the inlets, the outlets, and the other openings in the order of the
// study, for example "Inlet 1". The user never sees a patch ID.
func openingNames(s StudyView) map[study.PatchID]string {
	names, counts := map[study.PatchID]string{}, map[string]int{}
	for _, o := range s.Openings {
		sort := "Opening"
		switch {
		case isInlet(o.Condition.Kind):
			sort = "Inlet"
		case o.Condition.Kind == study.ConditionPressureOutlet:
			sort = "Outlet"
		}
		counts[sort]++
		names[o.Patch] = fmt.Sprintf("%s %d", sort, counts[sort])
	}
	return names
}

func openingIcon(kind study.ConditionKind) string {
	if isInlet(kind) {
		return iconInlet
	}
	return iconOutlet
}
