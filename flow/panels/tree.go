// SPDX-License-Identifier: GPL-3.0-or-later

package panels

import (
	"fmt"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/studybook"
)

// mark is the state of a row. The text says the same as the color.
type mark struct {
	status types.BrowserNodeStatus
	badge  string
}

var (
	ready     = mark{types.BrowserStatusValid, "Ready"}
	notRunYet = mark{types.BrowserStatusSuppressed, "No run"}
	waiting   = mark{types.BrowserStatusActive, "Waiting"}
)

// freshnessMarks are for a result that is not surely for the study and the part as they are now.
var freshnessMarks = map[studybook.Freshness]mark{
	studybook.Stale:    {types.BrowserStatusStale, "Stale"},
	studybook.Checking: {types.BrowserStatusActive, "Checking"},
	studybook.Unknown:  {types.BrowserStatusWarning, "Not checked"},
}

// FreshnessText is the word that goes with the outcome of a result in each text of Flow. It is
// empty for a result of the study and the part as they are now.
//
//	word := panels.FreshnessText(studybook.Stale) // Stale
func FreshnessText(f studybook.Freshness) string { return freshnessMarks[f].badge }

var outcomeMarks = map[pipeline.Outcome]mark{
	pipeline.Complete:     {types.BrowserStatusValid, "Complete"},
	pipeline.NotConverged: {types.BrowserStatusWarning, "Not converged"},
	pipeline.Diverged:     {types.BrowserStatusError, "Diverged"},
	pipeline.Stopped:      {types.BrowserStatusWarning, "Stopped"},
	pipeline.Failed:       {types.BrowserStatusError, "Failed"},
}

func missing(count int) mark {
	if count == 0 {
		return ready
	}
	return mark{types.BrowserStatusWarning, fmt.Sprintf("%d missing", count)}
}

// openingMark is for the rows of the openings. What a run still needs goes before what the user
// must only know.
func openingMark(missingCount, notices int) mark {
	if missingCount != 0 || notices == 0 {
		return missing(missingCount)
	}
	return mark{types.BrowserStatusWarning, warningCount(notices)}
}

// Tree gives the pane with the runtime and all studies of the document.
//
//	_, err := link.Client().Browser().SetPane(panels.Tree(view))
func Tree(v View) wire.BrowserPaneSpec {
	root := wire.BrowserNodeSpec{
		ID: RootRow, Label: "Flow", IconSVG: iconFlow, Tooltip: rootTooltip(v), Selected: v.Row == RootRow, Expanded: true,
		Menu: []wire.BrowserMenuItem{
			{ID: MenuNew, Label: "New study", Disabled: v.ReadOnly != "" || v.Document == ""},
			{ID: MenuFinish, Label: "Finish Flow"},
		},
		Children: []wire.BrowserNodeSpec{runtimeNode(v)},
	}
	if v.ReadOnly != "" {
		root.Status, root.BadgeText = types.BrowserStatusWarning, "Read only"
	}
	for _, s := range v.Studies {
		root.Children = append(root.Children, studyNode(v, s))
	}
	if len(v.Studies) == 0 {
		root.Children = append(root.Children, wire.BrowserNodeSpec{ID: emptyRow, Label: emptyLabel(v), Status: types.BrowserStatusSuppressed})
	}
	return wire.BrowserPaneSpec{ID: TreePane, Title: "Flow", Nodes: []wire.BrowserNodeSpec{root}}
}

func emptyLabel(v View) string {
	if v.Document == "" {
		return textNoPart
	}
	return "No study yet"
}

func rootTooltip(v View) string {
	if v.ReadOnly != "" || v.Document == "" {
		return v.ReadOnly
	}
	return "The flow studies of " + v.Document
}

// runtimeNode tells which program solves. The text OpenFOAM is only here, because it is the
// name of the installed program.
func runtimeNode(v View) wire.BrowserNodeSpec {
	node := wire.BrowserNodeSpec{ID: runtimeRow, Label: "OpenFOAM", IconSVG: iconProgram, Selected: v.Row == runtimeRow}
	switch {
	case v.Runtime != "":
		node.Status, node.BadgeText, node.Tooltip = ready.status, ready.badge, v.Runtime
	case v.Searching:
		node.Status, node.BadgeText = types.BrowserStatusActive, "Searching"
	case v.Problem != "":
		node.Status, node.BadgeText, node.Tooltip = types.BrowserStatusWarning, "Not supported", v.Problem
	default:
		node.Status, node.BadgeText, node.Tooltip = types.BrowserStatusWarning, "Not found", textNoRuntime
	}
	return node
}

func studyNode(v View, s StudyView) wire.BrowserNodeSpec {
	id, state := s.Entry.Study.ID, studyMark(v, s)
	row := StudyRow(id)
	return wire.BrowserNodeSpec{
		ID: row, Label: s.Entry.Study.Name, IconSVG: iconStudy, Status: state.status, BadgeText: state.badge,
		Selected: v.Row == row, Expanded: true,
		Menu: []wire.BrowserMenuItem{
			{ID: MenuCopy, Label: "Copy", Disabled: v.ReadOnly != ""},
			{ID: MenuDelete, Label: "Delete", Disabled: v.ReadOnly != ""},
		},
		Children: partNodes(v, s),
	}
}

func studyMark(v View, s StudyView) mark {
	if v.Run.StudyID == s.Entry.Study.ID {
		return mark{types.BrowserStatusActive, stageText(v.Run.Stage)}
	}
	if v.Run.isWaiting(s.Entry.Study.ID) {
		return waiting
	}
	if count := len(shortcomings(s)); count != 0 {
		return missing(count)
	}
	if s.Entry.Run == nil {
		return ready
	}
	return runMark(s)
}

func runMark(s StudyView) mark {
	if s.Entry.Run == nil {
		return notRunYet
	}
	if doubt, isThere := freshnessMarks[s.Freshness]; isThere {
		return doubt
	}
	return outcomeMarks[s.Entry.Run.Outcome]
}

func partNodes(v View, s StudyView) []wire.BrowserNodeSpec {
	counts := missingByPart(s)
	part := func(part, icon string, state mark) wire.BrowserNodeSpec {
		row := partRow(s.Entry.Study.ID, part)
		return wire.BrowserNodeSpec{ID: row, Label: partLabels[part], IconSVG: icon, Status: state.status, BadgeText: state.badge, Selected: v.Row == row}
	}
	openings := part(openingsPart, iconOpenings, openingMark(counts[openingsPart], len(s.Notices)))
	openings.Expanded, openings.Children = true, openingNodes(v, s, counts)
	results := part(resultsPart, iconResults, runMark(s))
	results.Children = viewNodes(v, s)
	results.Expanded = len(results.Children) > 0
	return []wire.BrowserNodeSpec{
		part(fluidPart, iconFluid, missing(counts[fluidPart])),
		openings,
		wallsPartNode(v, s, counts),
		meshPartNode(v, s, counts),
		part(solvePart, iconSolve, missing(counts[solvePart])),
		results,
	}
}

func meshPartNode(v View, s StudyView, counts map[string]int) wire.BrowserNodeSpec {
	row := partRow(s.Entry.Study.ID, meshPart)
	state := missing(counts[meshPart])
	children := localMeshNodes(v, s)
	return wire.BrowserNodeSpec{
		ID: row, Label: partLabels[meshPart], IconSVG: iconMesh,
		Status: state.status, BadgeText: state.badge,
		Selected: v.Row == row, Expanded: len(children) > 0, Children: children,
	}
}

func wallsPartNode(v View, s StudyView, counts map[string]int) wire.BrowserNodeSpec {
	row := WallsRow(s.Entry.Study.ID)
	state := missing(counts[wallsPart])
	children := wallNodes(v, s, counts)
	return wire.BrowserNodeSpec{
		ID: row, Label: wallsNodeLabel(s), IconSVG: iconWalls,
		Status: state.status, BadgeText: state.badge, Tooltip: wallsSummaryText(s),
		Selected: v.Row == row, Expanded: len(children) > 0, Children: children,
	}
}

func openingNodes(v View, s StudyView, counts map[string]int) []wire.BrowserNodeSpec {
	names := openingNames(s)
	var nodes []wire.BrowserNodeSpec
	for _, o := range s.Openings {
		row, notice := OpeningRow(s.Entry.Study.ID, o.Patch), s.noticeOf(o.Patch)
		state := openingMark(counts[openingPrefix+string(o.Patch)], min(len(notice), 1))
		nodes = append(nodes, wire.BrowserNodeSpec{
			ID: row, Label: names[o.Patch], IconSVG: openingIcon(o.Condition.Kind), Status: state.status, BadgeText: state.badge, Tooltip: notice,
			Selected: v.Row == row, Menu: []wire.BrowserMenuItem{{ID: MenuRemove, Label: "Remove", Disabled: v.ReadOnly != ""}},
		})
	}
	return nodes
}
