// SPDX-License-Identifier: GPL-3.0-or-later

package panels

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/studybook"
)

// StreamTaskPanel is the ID of the task panel and pick for streamlines from a point or a line.
const StreamTaskPanel = "flow.stream"

const (
	streamNamePrefix  = "stream.name."
	streamCountPrefix = "stream.count."

	maxStreamSeeds = 1000
)

// StreamNameControl returns the inspector control ID for a streamline set's name.
//
//	id := panels.StreamNameControl("V0002") // "stream.name.V0002"
func StreamNameControl(viewID string) string { return streamNamePrefix + viewID }

// StreamCountControl returns the inspector control ID for a streamline set's seed count.
//
//	id := panels.StreamCountControl("V0002") // "stream.count.V0002"
func StreamCountControl(viewID string) string { return streamCountPrefix + viewID }

// StreamDraft is a streamline set being placed by clicks on a section before OK.
type StreamDraft struct {
	PointsM [][3]float64 // 0, 1, or 2 points in metres
	Problem string       // refusal from the last click, or ""
}

// StreamPanel returns the task panel for placing streamlines from a point or a line on a section.
//
//	_, err := link.Client().TaskPanels().Show(panels.StreamPanel(draft))
func StreamPanel(d StreamDraft) wire.TaskPanelSpec {
	panel := wire.TaskPanelSpec{
		ID:         StreamTaskPanel,
		Title:      "Streamlines from point",
		OKDisabled: len(d.PointsM) == 0,
	}
	panel.Controls = streamDraftControls(d)
	if d.Problem != "" {
		panel.Controls = append(panel.Controls, callout("problem", "Not possible", d.Problem, types.CalloutWarning))
	}
	return panel
}

func streamDraftControls(d StreamDraft) []wire.PanelControlSpec {
	switch len(d.PointsM) {
	case 0:
		return []wire.PanelControlSpec{callout("hint", "Next step", "Click a section to place a start point.", types.CalloutInfo)}
	case 1:
		fields := []field{
			readout("start", "Start, mm", pointMMText(d.PointsM[0])),
			readout("count", "Points", "1"),
		}
		hint := callout("hint", "Next step", "Click OK for 1 streamline, or click a second point on a section for a line of 20 streamlines.", types.CalloutInfo)
		return append(grid("streamDraft", fields), hint)
	default:
		fields := []field{
			readout("start", "Start, mm", pointMMText(d.PointsM[0])),
			readout("end", "End, mm", pointMMText(d.PointsM[1])),
			readout("count", "Points", "20"),
		}
		return grid("streamDraft", fields)
	}
}

func (f form) streamPanel(st studybook.Stream) wire.PanelControlSpec {
	fields := []field{
		{"Name", f.typed(client.PanelTextBox(StreamNameControl(st.ID), "", st.Name))},
		readout("streamStart."+st.ID, "Start", streamStartText(st, f.study)),
	}
	if len(st.PointsM) == 1 {
		fields = append(fields, readout("streamCount."+st.ID, "Points", "1"))
	} else {
		fields = append(fields, field{"Points", f.number(StreamCountControl(st.ID), strconv.Itoa(st.Count))})
	}
	children := grid("stream."+st.ID, fields)
	if warnings := cleanedStreamWarnings(st.ID, f.study.ViewWarnings[st.ID]); len(warnings) > 0 {
		children = append(children, callout("streamWarnings."+st.ID, "Check these streamlines", strings.Join(warnings, "\n"), types.CalloutWarning))
	}
	children = append(children, f.locked(client.PanelButton("removeView", "Remove", CommandRemoveView)))
	return wire.PanelControlSpec{
		Kind: types.PanelGroup, ID: "streamView." + st.ID, Title: cmp.Or(st.Name, st.ID), Children: children,
	}
}

func streamStartText(st studybook.Stream, s StudyView) string {
	if st.Opening != "" {
		return cmp.Or(openingNames(s)[st.Opening], "Removed opening")
	}
	if len(st.PointsM) == 1 {
		return "Point " + pointMMText(st.PointsM[0]) + " mm"
	}
	if len(st.PointsM) == 2 {
		return "Line " + pointMMText(st.PointsM[0]) + " to " + pointMMText(st.PointsM[1]) + " mm"
	}
	return notKnown
}

func pointMMText(p [3]float64) string {
	return fmt.Sprintf("(%s, %s, %s)", readable(p[0]*mmPerMetre), readable(p[1]*mmPerMetre), readable(p[2]*mmPerMetre))
}

func cleanedStreamWarnings(viewID string, raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	prefix := fmt.Sprintf("streamlines %q: ", viewID)
	cleaned := make([]string, len(raw))
	for i, w := range raw {
		cleaned[i] = strings.TrimPrefix(w, prefix)
	}
	return cleaned
}

func editStream(entry *studybook.Entry, e Edit) (bool, error) {
	viewID, isView := ViewOf(e.Control)
	if !isView {
		return false, nil
	}
	st, found := entry.Views.FindStream(viewID)
	if !found {
		return false, nil
	}
	switch {
	case strings.HasPrefix(e.Control, streamNamePrefix):
		return true, editStreamName(st, e.Text)
	case strings.HasPrefix(e.Control, streamCountPrefix):
		return true, editStreamCount(st, e.Text)
	}
	return false, nil
}

func editStreamName(st *studybook.Stream, text string) error {
	name := strings.TrimSpace(text)
	if name == "" || len([]rune(name)) > LongestName {
		return fmt.Errorf("%q: expected a name of 1 to %d letters, for example From Inlet 1", text, LongestName)
	}
	st.Name = name
	return nil
}

func editStreamCount(st *studybook.Stream, text string) error {
	count, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return fmt.Errorf("%q: expected a whole number of points, for example 20", text)
	}
	low, high := streamCountRange(*st)
	if count < low || count > high {
		return fmt.Errorf("%q: expected %d to %d points", text, low, high)
	}
	st.Count = count
	return nil
}

func streamCountRange(st studybook.Stream) (low, high int) {
	if len(st.PointsM) == 1 {
		return 1, 1
	}
	if len(st.PointsM) == 2 {
		return 2, maxStreamSeeds
	}
	return 1, maxStreamSeeds
}
