// SPDX-License-Identifier: GPL-3.0-or-later

package panels

import (
	"cmp"
	"strings"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/studybook"
)

const viewPrefix = resultsPart + "/"

// ViewRow is the ID of the tree row for one view under a study's Results node.
//
//	row := panels.ViewRow("SABC", "V0001") // "study/SABC/results/V0001"
func ViewRow(studyID, viewID string) string {
	return partRow(studyID, viewPrefix+viewID)
}

// ParseViewRow extracts the study and view IDs from a view row. It returns false
// for any row that is not a view under Results.
//
//	studyID, viewID, ok := panels.ParseViewRow("study/SABC/results/V0001")
func ParseViewRow(row string) (studyID, viewID string, isView bool) {
	rest, isStudy := strings.CutPrefix(row, studyRow)
	if !isStudy {
		return "", "", false
	}
	studyID, part, hasPart := strings.Cut(rest, "/")
	if !hasPart {
		return "", "", false
	}
	viewID, ok := strings.CutPrefix(part, viewPrefix)
	if !ok || viewID == "" {
		return "", "", false
	}
	return studyID, viewID, true
}

type viewItem struct {
	id, name, kind, icon string
	hiddenOnShear        bool
}

func viewItems(views studybook.Views) []viewItem {
	items := make([]viewItem, 0, len(views.Sections)+len(views.Streams)+len(views.Probes)+len(views.Forces))
	for _, s := range views.Sections {
		items = append(items, viewItem{s.ID, cmp.Or(s.Name, s.ID), "Section", iconSection, true})
	}
	for _, s := range views.Streams {
		items = append(items, viewItem{s.ID, cmp.Or(s.Name, s.ID), "Streamlines", iconStreams, true})
	}
	for _, p := range views.Probes {
		items = append(items, viewItem{p.ID, cmp.Or(p.Name, p.ID), "Probe", iconProbe, false})
	}
	for _, f := range views.Forces {
		items = append(items, viewItem{f.ID, cmp.Or(f.Name, f.ID), "Force", iconForce, false})
	}
	return items
}

func viewNodes(v View, s StudyView) []wire.BrowserNodeSpec {
	items := viewItems(s.Entry.Views)
	if len(items) == 0 {
		return nil
	}
	nodes := make([]wire.BrowserNodeSpec, len(items))
	for i, item := range items {
		row := ViewRow(s.Entry.Study.ID, item.id)
		node := wire.BrowserNodeSpec{
			ID: row, Label: item.name, IconSVG: item.icon, Selected: v.Row == row,
			Menu: []wire.BrowserMenuItem{{ID: MenuRemove, Label: "Remove", Disabled: v.ReadOnly != ""}},
		}
		if reason := s.MissingViews[item.id]; reason != "" {
			node.Status, node.BadgeText, node.Tooltip = types.BrowserStatusWarning, "Missing", reason
		}
		nodes[i] = node
	}
	return nodes
}
