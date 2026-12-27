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

	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

// LocalMeshTaskPanel is the ID of the task panel and multi-face pick for a local mesh size.
const LocalMeshTaskPanel = "flow.localMesh"

// ControlLocalMeshLevel is the level dropdown control of the local mesh task panel.
const ControlLocalMeshLevel = "level"

const (
	localMeshLevelPrefix   = "localMesh.level."
	maxLocalMeshLevel      = 6
	textClickLocalMeshFace = "Click one or more faces of the body."
)

// LocalMeshLevelControl returns the inspector control ID for a local mesh size's level.
//
//	id := panels.LocalMeshLevelControl("M1") // "localMesh.level.M1"
func LocalMeshLevelControl(id string) string { return localMeshLevelPrefix + id }

// LocalMeshDraft holds the state of the task panel for adding a local mesh size.
type LocalMeshDraft struct {
	Faces           []string
	SurfaceLevel    int
	Level           int
	BackgroundCellM float64
	Problem         string
}

// NewLocalMeshDraft returns the default draft for a new local mesh size.
//
//	draft := panels.NewLocalMeshDraft(1, 0.010/6)
func NewLocalMeshDraft(surfaceLevel int, backgroundCellM float64) LocalMeshDraft {
	level := min(max(1, surfaceLevel+1), maxLocalMeshLevel)
	return LocalMeshDraft{
		SurfaceLevel:    surfaceLevel,
		Level:           level,
		BackgroundCellM: backgroundCellM,
		Problem:         textClickLocalMeshFace,
	}
}

// EditLocalMeshDraft applies one control change to a local mesh draft without mutating its input.
//
//	draft = panels.EditLocalMeshDraft(draft, panels.ControlLocalMeshLevel, "3")
func EditLocalMeshDraft(d LocalMeshDraft, control, text string) LocalMeshDraft {
	if control != ControlLocalMeshLevel {
		return d
	}
	level, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || level < max(1, d.SurfaceLevel) || level > maxLocalMeshLevel {
		return d
	}
	d.Level = level
	return d
}

// LocalMeshProblem returns what the user must still enter before OK, or "".
//
//	draft.Problem = panels.LocalMeshProblem(draft)
func LocalMeshProblem(d LocalMeshDraft) string {
	if len(d.Faces) == 0 {
		return textClickLocalMeshFace
	}
	minLevel := max(1, d.SurfaceLevel)
	if d.Level < minLevel || d.Level > maxLocalMeshLevel {
		return fmt.Sprintf("Refinement level %d: give %d to %d.", d.Level, minLevel, maxLocalMeshLevel)
	}
	return ""
}

// LocalMeshPanel builds the task panel for adding a local mesh size on one or more faces.
//
//	_, err := link.Client().TaskPanels().Show(panels.LocalMeshPanel(draft))
func LocalMeshPanel(d LocalMeshDraft) wire.TaskPanelSpec {
	panel := wire.TaskPanelSpec{
		ID:         LocalMeshTaskPanel,
		Title:      "Add local mesh size",
		OKDisabled: d.Problem != "",
		Controls:   grid("localMeshDraft", localMeshDraftFields(d)),
	}
	if d.Problem != "" {
		panel.Controls = append(panel.Controls, localMeshProblemCallout(d.Problem))
	}
	return panel
}

func localMeshDraftFields(d LocalMeshDraft) []field {
	var fields []field
	if len(d.Faces) > 0 {
		fields = append(fields, readout("faces", "Faces", strings.Join(d.Faces, ", ")))
	}
	options := localLevelOptions(d.SurfaceLevel, d.Level)
	return append(fields,
		field{"Refinement level", client.PanelDropdown(ControlLocalMeshLevel, "", options, strconv.Itoa(d.Level))},
		readout("cellSize", "Cell size", localCellSizeText(d.BackgroundCellM, d.Level)),
	)
}

func localMeshProblemCallout(problem string) wire.PanelControlSpec {
	if problem == textClickLocalMeshFace {
		return callout("problem", "Next step", problem, types.CalloutInfo)
	}
	return callout("problem", "Not possible", problem, types.CalloutWarning)
}

// MemoryText formats a byte count cleanly in MB or GB, or "" when bytes is not positive.
//
//	text := panels.MemoryText(1_400_000_000) // "1.4 GB"
func MemoryText(bytes int64) string {
	if bytes <= 0 {
		return ""
	}
	megabytes := float64(bytes) / 1e6
	if megabytes < 1 {
		return fmt.Sprintf("%.1f MB", megabytes)
	}
	if megabytes < 1000 {
		return fmt.Sprintf("%.0f MB", megabytes)
	}
	return fmt.Sprintf("%.1f GB", megabytes/1000)
}

func memoryEstimateText(bytes int64) string {
	text := MemoryText(bytes)
	if text == "" {
		return notKnown
	}
	return "~" + text
}

func localLevelOptions(surfaceLevel, current int) []string {
	low := min(max(1, surfaceLevel+1), maxLocalMeshLevel)
	if current >= max(1, surfaceLevel) && current < low {
		low = current
	}
	options := make([]string, 0, maxLocalMeshLevel-low+1)
	for lvl := low; lvl <= maxLocalMeshLevel; lvl++ {
		options = append(options, strconv.Itoa(lvl))
	}
	return options
}

func localCellSizeText(backgroundCellM float64, level int) string {
	if !(backgroundCellM > 0) || math.IsInf(backgroundCellM, 0) {
		return notKnown
	}
	cellM := math.Ldexp(backgroundCellM, -level)
	return readable(cellM*mmPerMetre) + " mm"
}

func localMeshFaceList(patches []study.PatchID) string {
	labels := make([]string, len(patches))
	for i, p := range patches {
		labels[i] = cmp.Or(FaceLabel(p), string(p))
	}
	return strings.Join(labels, ", ")
}

func localMeshNodes(v View, s StudyView) []wire.BrowserNodeSpec {
	sizes := s.Entry.Study.Mesh.LocalSizes
	if len(sizes) == 0 {
		return nil
	}
	nodes := make([]wire.BrowserNodeSpec, len(sizes))
	for i, ls := range sizes {
		row := MeshSizeRow(s.Entry.Study.ID, ls.ID)
		nodes[i] = wire.BrowserNodeSpec{
			ID: row, Label: cmp.Or(ls.Name, ls.ID), IconSVG: iconMesh,
			Tooltip:  localMeshTooltip(ls, s.BackgroundCellM),
			Selected: v.Row == row,
			Menu:     []wire.BrowserMenuItem{{ID: MenuRemove, Label: "Remove", Disabled: v.ReadOnly != ""}},
		}
	}
	return nodes
}

func localMeshTooltip(ls study.LocalMeshSize, backgroundCellM float64) string {
	size := localCellSizeText(backgroundCellM, ls.Level)
	return fmt.Sprintf("Level %d (%s) on %s", ls.Level, size, localMeshFaceList(ls.Patches))
}

func (f form) localMeshControls() []wire.PanelControlSpec {
	var controls []wire.PanelControlSpec
	for _, ls := range f.study.Entry.Study.Mesh.LocalSizes {
		controls = append(controls, f.localMeshGroup(ls))
	}
	return append(controls, f.locked(client.PanelButton("addLocalMesh", "Add local size", CommandAddLocalMesh)))
}

func (f form) localMeshGroup(ls study.LocalMeshSize) wire.PanelControlSpec {
	mesh := f.study.Entry.Study.Mesh
	fields := []field{
		{"Faces", client.PanelLabel("localMesh.faces."+ls.ID, localMeshFaceList(ls.Patches))},
		{"Level", f.choice(LocalMeshLevelControl(ls.ID), localLevelOptions(mesh.SurfaceLevel, ls.Level), strconv.Itoa(ls.Level))},
		readout("localMesh.size."+ls.ID, "Cell size", localCellSizeText(f.study.BackgroundCellM, ls.Level)),
	}
	children := grid("localMesh."+ls.ID, fields)
	if f.view.Row == MeshSizeRow(f.study.Entry.Study.ID, ls.ID) {
		children = append(children, f.locked(client.PanelButton("removeLocalMesh."+ls.ID, "Remove", CommandRemoveLocalMesh)))
	}
	return wire.PanelControlSpec{
		Kind: types.PanelGroup, ID: "localMesh." + ls.ID, Title: cmp.Or(ls.Name, ls.ID), Children: children,
	}
}

func editLocalMesh(entry *studybook.Entry, e Edit) (bool, error) {
	id, ok := strings.CutPrefix(e.Control, localMeshLevelPrefix)
	if !ok {
		return false, nil
	}
	i := slices.IndexFunc(entry.Study.Mesh.LocalSizes, func(ls study.LocalMeshSize) bool { return ls.ID == id })
	if i < 0 {
		return false, nil
	}
	level, err := strconv.Atoi(strings.TrimSpace(e.Text))
	minLevel := max(1, entry.Study.Mesh.SurfaceLevel)
	if err != nil || level < minLevel || level > maxLocalMeshLevel {
		return true, fmt.Errorf("%q: expected a level from %d to %d", e.Text, minLevel, maxLocalMeshLevel)
	}
	entry.Study.Mesh.LocalSizes[i].Level = level
	return true, nil
}
