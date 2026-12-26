// SPDX-License-Identifier: GPL-3.0-or-later

package panels

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

// outcomeSeverity has no entry for an outcome that this Flow does not know. Only Complete is a
// success (ADR-0009).
var outcomeSeverity = map[pipeline.Outcome]types.CalloutSeverity{
	pipeline.Complete:     types.CalloutSuccess,
	pipeline.NotConverged: types.CalloutWarning,
	pipeline.Stopped:      types.CalloutWarning,
	pipeline.Diverged:     types.CalloutError,
	pipeline.Failed:       types.CalloutError,
}

// Results gives the last run of a study: a callout with the outcome, a table of the values, and
// a list of the warnings. It is empty for a study without a run.
//
//	controls := panels.Results(entry, entry.Freshness(fingerprint))
func Results(e studybook.Entry, f studybook.Freshness) []wire.PanelControlSpec {
	if e.Run == nil {
		return nil
	}
	names := userNames{e.Study, openingNames(openingsOf(e.Study))}
	controls := []wire.PanelControlSpec{outcomeCallout(*e.Run, f, names)}
	if isLeakRun(*e.Run) {
		controls = append(controls, leakButtons())
	}
	if row, found := CauseRow(e); found {
		controls = append(controls, client.PanelButton("cause", "Select "+rowName(row, names.openings), CommandShowCause))
	}
	if rows := valueRows(e, f, names.openings); len(rows) != 0 {
		controls = append(controls, wire.PanelControlSpec{
			Kind: types.PanelTable, ID: ControlValues, TableColumns: []string{"Result", "Value", "State"}, TableRows: rows,
		})
	}
	return append(controls, warningList(e.Run.Warnings, names)...)
}

func isLeakRun(run studybook.RunSummary) bool {
	return run.Outcome == pipeline.Failed && strings.HasPrefix(run.Reason, "leak")
}

func leakButtons() wire.PanelControlSpec {
	return wire.PanelControlSpec{
		Kind: types.PanelGrid, ID: "grid.leakAdd", ColumnGap: 6,
		Columns: []types.GridTrack{{Kind: types.GridTrackFraction, Value: 1}, {Kind: types.GridTrackFraction, Value: 1}},
		Children: []wire.PanelControlSpec{
			client.PanelButton("leak.addInlet", "Add inlet", CommandAddInlet),
			client.PanelButton("leak.addOutlet", "Add outlet", CommandAddOutlet),
		},
	}
}

// openingsOf is for a study without its measured sizes.
func openingsOf(s study.Study) StudyView {
	view := StudyView{Entry: studybook.Entry{Study: s}}
	for _, o := range s.Openings {
		opening := OpeningView{Patch: o.Patch}
		opening.Condition, _ = s.ConditionOn(o.Patch)
		view.Openings = append(view.Openings, opening)
	}
	return view
}

func outcomeCallout(run studybook.RunSummary, f studybook.Freshness, names userNames) wire.PanelControlSpec {
	severity, known := outcomeSeverity[run.Outcome]
	if !known {
		severity = types.CalloutError
	}
	title, text := OutcomeText(run.Outcome), engineSentence(run.Reason, names)
	if run.Outcome == pipeline.Stopped { // the reason tells only how the program got its end
		text = textStopped
	}
	if doubt := freshnessTexts[f]; doubt != "" {
		title += ", " + FreshnessText(f)
		severity = doubtfulSeverity(severity, f)
		text = strings.TrimSpace(text + " " + doubt)
	}
	return callout("outcome", title, cmp.Or(text, textComplete), severity)
}

// freshnessTexts are the sentences below the words of FreshnessText.
var freshnessTexts = map[studybook.Freshness]string{
	studybook.Stale: textStale, studybook.Checking: textChecking, studybook.Unknown: textUnknown,
}

// doubtfulSeverity never gives a success. A check takes only a moment, so it is no warning.
func doubtfulSeverity(of types.CalloutSeverity, f studybook.Freshness) types.CalloutSeverity {
	if f != studybook.Checking {
		return max(of, types.CalloutWarning)
	}
	if of == types.CalloutSuccess {
		return types.CalloutInfo
	}
	return of
}

// OutcomeText is the word for an outcome in each text of Flow.
//
//	word := panels.OutcomeText(pipeline.NotConverged) // Not converged
func OutcomeText(o pipeline.Outcome) string { return cmp.Or(outcomeMarks[o].badge, "Not known") }

func warningList(warnings []string, names userNames) []wire.PanelControlSpec {
	if len(warnings) == 0 {
		return nil
	}
	lines := make([]string, len(warnings))
	for i, warning := range warnings {
		lines[i] = engineSentence(warning, names)
	}
	return []wire.PanelControlSpec{callout("warnings", warningCount(len(warnings)), strings.Join(lines, "\n"), types.CalloutWarning)}
}

func warningCount(count int) string {
	if count == 1 {
		return "1 warning"
	}
	return fmt.Sprintf("%d warnings", count)
}

// valueRows has the pressure drop first, because the user asks for it first. The reference
// pressure is only for a person who reads the files of the case.
func valueRows(e studybook.Entry, f studybook.Freshness, names map[study.PatchID]string) []wire.TableRow {
	combined := slices.Concat(e.Run.Values, e.Run.ViewValues)
	shown := slices.DeleteFunc(combined, func(v pipeline.ReportedValue) bool { return v.Name == "referencePressure" })
	slices.SortStableFunc(shown, func(a, b pipeline.ReportedValue) int { return cmp.Compare(rankOf(a), rankOf(b)) })
	rows, unit := make([]wire.TableRow, len(shown)), pressureUnit(e)
	for i, v := range shown {
		rows[i] = wire.TableRow{Key: v.Name, Cells: []string{valueName(v, names, e.Views), shownValue(v, unit), stateOf(v.Outcome, f)}}
	}
	return rows
}

// stateOf matches outcomeCallout: outcome first, then freshness when doubtful.
func stateOf(o pipeline.Outcome, f studybook.Freshness) string {
	doubt := FreshnessText(f)
	if doubt == "" {
		return OutcomeText(o)
	}
	if o == pipeline.Complete {
		return doubt
	}
	return OutcomeText(o) + ", " + doubt
}

func rankOf(v pipeline.ReportedValue) int {
	if v.Name == "pressureDrop" {
		return 0
	}
	return 1
}

// valueName keeps the name of a value that this Flow does not know. The three columns have the
// same width, approximately 14 letters, and the host cuts a longer text. The unit in the next
// column thus tells the pressure from the flow.
func valueName(v pipeline.ReportedValue, names map[study.PatchID]string, views studybook.Views) string {
	sort, rest, _ := strings.Cut(v.Name, ".")
	opening := cmp.Or(names[study.PatchID(rest)], "earlier opening")
	switch sort {
	case "pressureDrop":
		return "Pressure drop"
	case "massBalance":
		return "Flow error"
	case "meanPressure":
		return "At " + opening
	case "volumeFlow":
		if v.Value < 0 {
			return "In, " + opening
		}
		return "Out, " + opening
	case "probe":
		return probeTableName(rest, views.Probes)
	case "force":
		return forceTableName(rest, views.Forces)
	}
	return v.Name
}

func valueDefinitionControl(e studybook.Entry, selectedKey string) (wire.PanelControlSpec, bool) {
	if e.Run == nil || selectedKey == "" {
		return wire.PanelControlSpec{}, false
	}
	combined := slices.Concat(e.Run.Values, e.Run.ViewValues)
	i := slices.IndexFunc(combined, func(v pipeline.ReportedValue) bool { return v.Name == selectedKey })
	if i < 0 || combined[i].Definition == "" {
		return wire.PanelControlSpec{}, false
	}
	names := userNames{e.Study, openingNames(openingsOf(e.Study))}
	return client.PanelLabel("valueDefinition", engineSentence(combined[i].Definition, names)), true
}

// CauseRow gives the row of the tree where the user can repair the fault of the last run. It is
// false when no part of the study is the cause.
//
//	row, found := panels.CauseRow(entry) // "study/SABC/opening/L0001", true
func CauseRow(e studybook.Entry) (row string, found bool) {
	if e.Run == nil || e.Run.Source == nil {
		return "", false
	}
	return rowOfPart(e.Study.ID, partOfTarget(e.Run.Source.ID, e.Study)), true
}

func rowOfPart(studyID, part string) string {
	if part == studyPart {
		return StudyRow(studyID)
	}
	return partRow(studyID, part)
}

// partLabels are the names of the rows below a study.
var partLabels = map[string]string{
	fluidPart: "Fluid", openingsPart: "Openings", wallsPart: "Walls", meshPart: "Mesh", solvePart: "Solve", resultsPart: "Results",
}

func rowName(row string, names map[study.PatchID]string) string {
	if _, patch := ParseRow(row); patch != "" {
		return names[patch]
	}
	if _, patch, isWall := ParseWallRow(row); isWall {
		return wallConditionTitle(patch)
	}
	return cmp.Or(partLabels[row[strings.LastIndex(row, "/")+1:]], "the study")
}
