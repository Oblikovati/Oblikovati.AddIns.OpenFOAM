// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/foamlog"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/study"
)

// ReportedValue is one number of a study. Definition tells how it was calculated,
// and Outcome tells how far it can be trusted.
type ReportedValue struct {
	Name       string  `json:"name"`
	Unit       string  `json:"unit"`
	Definition string  `json:"definition"`
	Value      float64 `json:"value"`
	Outcome    Outcome `json:"outcome"`
}

// StageReport is the outcome of one stage. Reason has only sentences of Flow with
// names of Flow, so it can go into a document. Detail is the text of a program, of its
// log, or of the system. It can have paths and user names, so keep it on the computer.
// Reason is empty only for Complete. It starts with a code for a fault that has one:
// "leak" or "regime.turbulent". Source is the condition, the patch, or the field of the
// study that repairs the fault, and it is nil when no part of the study is the cause.
// Fatal is the message of OpenFOAM.
type StageReport struct {
	Stage   string         `json:"stage"`
	Outcome Outcome        `json:"outcome"`
	Reason  string         `json:"reason"`
	Detail  string         `json:"detail"`
	Source  *study.Source  `json:"source"`
	Fatal   *foamlog.Fatal `json:"fatal"`
}

// Text is the reason with the detail, for the user of this computer.
//
//	fmt.Println(stage.Stage, stage.Text())
func (s StageReport) Text() string {
	if s.Reason == "" || s.Detail == "" {
		return s.Reason + s.Detail
	}
	return s.Reason + ": " + s.Detail
}

// addDetail puts a further line into the detail.
func (s *StageReport) addDetail(line string) {
	if s.Detail != "" && line != "" {
		s.Detail += "\n"
	}
	s.Detail += line
}

// ReportFormat is the number of the present form of a report. It changes when an
// older reader or an older file does not fit.
const ReportFormat = 1

// Report is the result of a run. Its outcome is that of the last stage. DryPatches
// are the faces that are not in the fluid, and Warnings are facts that do not change
// the outcome. Fingerprint is empty for a run that got no snapshot. SurfaceCellM is
// that of the case. The JSON names are a contract for scripts and for the add-in.
type Report struct {
	Format       int                `json:"format"`
	StudyDigest  string             `json:"studyDigest"`
	Fingerprint  string             `json:"fingerprint"`
	RuntimeLabel string             `json:"runtimeLabel"`
	Version      foamrun.Version    `json:"version"`
	Stages       []StageReport      `json:"stages"`
	Values       []ReportedValue    `json:"values"`
	Mesh         foamlog.MeshReport `json:"mesh"`
	SurfaceCellM float64            `json:"surfaceCellM"`
	DryPatches   []study.PatchID    `json:"dryPatches"`
	Warnings     []string           `json:"warnings"`
	Outcome      Outcome            `json:"outcome"`
}

// MarshalJSON writes each list as an array, also a list without entries, so that
// a reader never gets null for it.
//
//	raw, err := json.Marshal(report)
func (r Report) MarshalJSON() ([]byte, error) {
	type fields Report // without this method
	listed := fields(r)
	listed.Stages, listed.Values = orEmpty(r.Stages), orEmpty(r.Values)
	listed.DryPatches, listed.Warnings = orEmpty(r.DryPatches), orEmpty(r.Warnings)
	listed.Mesh.FailedChecks, listed.Mesh.Layers = orEmpty(r.Mesh.FailedChecks), orEmpty(r.Mesh.Layers)
	return json.Marshal(listed)
}

// reportFile is in the case folder. A new run replaces the folder, thus the file is
// always from the run that made the results beside it. It is absent when this process
// ended during the run.
const reportFile = "flowReport.json"

// keepReport writes the report beside the results. The run itself is correct when
// this fails, so the fault is a warning.
func keepReport(folder string, report Report) Report {
	raw, err := json.Marshal(report)
	if err == nil {
		err = os.WriteFile(filepath.Join(folder, reportFile), raw, 0o600)
	}
	if err != nil {
		report.Warnings = append(report.Warnings, "the report cannot be written, so this result cannot be sampled")
		addFaultToLastStage(report.Stages, err)
	}
	return report
}

// addFaultToLastStage keeps the cause of a warning, which has no detail of its own.
func addFaultToLastStage(stages []StageReport, fault error) {
	if len(stages) > 0 {
		stages[len(stages)-1].addDetail(fault.Error())
	}
}

// LastReport reads the report of the last run of a study that came to its end. It is false when
// the store has none, and it makes no folder. The root is that of OpenStore.
//
//	report, found, err := pipeline.LastReport(root, s.ID)
func LastReport(root, studyID string) (report Report, found bool, err error) {
	folder, err := Store{root: root}.CaseFolder(studyID)
	if err != nil {
		return Report{}, false, err
	}
	report, err = readReport(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return Report{}, false, nil
	}
	return report, err == nil, err
}

func readReport(folder string) (Report, error) {
	path := filepath.Join(folder, reportFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		return Report{}, fmt.Errorf("the study has no result of a run that came to its end, expected its report: %w", err)
	}
	report, err := decodeReport(raw)
	if err != nil {
		return Report{}, fmt.Errorf("report %s: %w, run the study again", path, err)
	}
	return report, nil
}

// decodeReport looks at the format first, because another format can also have other
// types in its members.
func decodeReport(raw []byte) (Report, error) {
	var stored struct {
		Format int `json:"format"`
	}
	if err := json.Unmarshal(raw, &stored); err != nil {
		return Report{}, fmt.Errorf("%w: expected the JSON of a report", err)
	}
	if stored.Format != ReportFormat {
		return Report{}, fmt.Errorf("the report has the format %d, expected %d", stored.Format, ReportFormat)
	}
	var report Report
	if err := json.Unmarshal(raw, &report); err != nil {
		return Report{}, fmt.Errorf("%w: expected the JSON of a report", err)
	}
	return report, nil
}

func orEmpty[E comparable](list []E) []E {
	if list == nil {
		return []E{}
	}
	return list
}

// reportedValues gives the values of the last iteration. A number that is not
// finite is not a value, and JSON cannot have it.
func reportedValues(s study.Study, referencePa float64, ev SolveEvidence, outcome Outcome) []ReportedValue {
	var values []ReportedValue
	for _, o := range s.Openings {
		values = append(values, openingValues(s, o.Patch, referencePa, ev)...)
	}
	values = append(values, pressureDrop(s, ev)...)
	values = append(values, massBalance(s, ev)...)
	if len(values) > 0 { // without results there is nothing to add it to
		values = append(values, referencePressure(referencePa))
	}
	values = slices.DeleteFunc(values, func(v ReportedValue) bool { return !isFinite(v.Value) })
	for i := range values {
		values[i].Outcome = outcome
	}
	return values
}

func openingValues(s study.Study, patch study.PatchID, referencePa float64, ev SolveEvidence) []ReportedValue {
	var values []ReportedValue
	id := string(patch)
	name := fmt.Sprintf("%s (condition %q)", id, conditionOn(s, patch).ID)
	if rows := ev.Pressures[id]; hasValue(rows) {
		values = append(values, ReportedValue{Name: "meanPressure." + id, Unit: "Pa", Value: casegen.StudyPressurePa(lastValue(rows), s.Fluid.DensityKgM3, referencePa),
			Definition: "area mean of the static pressure on the opening " + name})
	}
	if rows := ev.Flows[id]; hasValue(rows) {
		values = append(values, ReportedValue{Name: "volumeFlow." + id, Unit: "m3/s", Value: lastValue(rows),
			Definition: "volume flow through the opening " + name + ", above 0 for fluid that leaves"})
	}
	return values
}

// referencePressure is a value of its own, because the fields and the surfaces of a
// run have relative pressures.
func referencePressure(pa float64) ReportedValue {
	return ReportedValue{Name: "referencePressure", Unit: "Pa", Value: pa,
		Definition: "pressure that is 0 in the case: add it to each pressure of the result files, after the multiplication with the density"}
}

func pressureDrop(s study.Study, ev SolveEvidence) []ReportedValue {
	inlet, outlet, single := singlePath(s)
	if !single || !hasValue(ev.Pressures[inlet]) || !hasValue(ev.Pressures[outlet]) {
		return nil
	}
	drop := lastValue(ev.Pressures[inlet]) - lastValue(ev.Pressures[outlet])
	return []ReportedValue{{Name: "pressureDrop", Unit: "Pa", Value: casegen.PressurePa(drop, s.Fluid.DensityKgM3),
		Definition: fmt.Sprintf("area mean of the static pressure on the inlet %s minus that on the outlet %s", inlet, outlet)}}
}

// massBalance is absent when a flow is not known. Without an inflow it is not finite,
// and thus also no value.
func massBalance(s study.Study, ev SolveEvidence) []ReportedValue {
	for _, o := range s.Openings {
		if !hasValue(ev.Flows[string(o.Patch)]) {
			return nil
		}
	}
	inflow, net := flowTotals(ev.Flows)
	return []ReportedValue{{Name: "massBalance", Unit: "%", Value: 100 * math.Abs(net) / inflow,
		Definition: "difference between the volume flows into and out of all openings, as a percentage of the inflow"}}
}

func hasValue(rows []foamlog.Row) bool {
	return len(rows) > 0 && len(rows[len(rows)-1].Values) > 0
}

// conditionOn gives an empty condition for a patch without one.
func conditionOn(s study.Study, patch study.PatchID) study.Condition {
	i := slices.IndexFunc(s.Conditions, func(c study.Condition) bool { return c.Patch == patch })
	if i < 0 {
		return study.Condition{}
	}
	return s.Conditions[i]
}

// conditionSource gives nil for a patch without a condition, whose ID is empty.
func conditionSource(id string) *study.Source {
	if id == "" {
		return nil
	}
	return &study.Source{Kind: study.SourceCondition, ID: id}
}

// singlePath finds the inlet and the outlet of a study that has one of each.
func singlePath(s study.Study) (inlet, outlet string, single bool) {
	inlets, outlets := 0, 0
	for _, o := range s.Openings {
		if conditionOn(s, o.Patch).Kind == study.ConditionPressureOutlet {
			outlet = string(o.Patch)
			outlets++
			continue
		}
		inlet = string(o.Patch)
		inlets++
	}
	return inlet, outlet, inlets == 1 && outlets == 1
}
