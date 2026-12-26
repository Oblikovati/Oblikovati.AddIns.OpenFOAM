// SPDX-License-Identifier: GPL-3.0-or-later

package studybook

import (
	"slices"
	"strconv"
	"strings"

	"oblikovati.org/flow/flow/foamlog"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

// RunSummary is what the book keeps of the report of a run. The values are in the units of the
// engine, thus each pressure is in Pa. PressureUnit is only for the display: the unit of the
// study at the time of the run, which the legend also has. It is "" for a run of an older book.
type RunSummary struct {
	StudyDigest  string                   `json:"studyDigest"`
	Fingerprint  string                   `json:"fingerprint"`
	RuntimeLabel string                   `json:"runtimeLabel"` // kind and version, no path
	Version      foamrun.Version          `json:"version"`
	Outcome      pipeline.Outcome         `json:"outcome"`
	PressureUnit string                   `json:"pressureUnit,omitempty"`
	Reason       string                   `json:"reason"`
	Source       *study.Source            `json:"source,omitempty"`
	Values       []pipeline.ReportedValue `json:"values,omitempty"`
	ViewValues   []pipeline.ReportedValue `json:"viewValues,omitempty"`
	Warnings     []string                 `json:"warnings,omitempty"`
	Mesh         foamlog.MeshReport       `json:"mesh,omitempty"`
	MeshKey      string                   `json:"meshKey,omitempty"`
}

// Summarize takes from a report what can go into a document: no detail of a stage,
// which can have paths and text of logs. Reason and source are those of the first
// stage with the outcome of the run. The study is that of the run.
//
//	entry.Run = new(studybook.Summarize(report, s))
func Summarize(r pipeline.Report, of study.Study) RunSummary {
	summary := RunSummary{
		PressureUnit: of.PressureUnit(),
		StudyDigest:  r.StudyDigest, Fingerprint: r.Fingerprint, Version: r.Version, Outcome: r.Outcome,
		RuntimeLabel: shareableLabel(r.RuntimeLabel, r.Version),
		Values:       append([]pipeline.ReportedValue(nil), r.Values...),
		Warnings:     append([]string(nil), r.Warnings...),
		Mesh:         cloneMeshReport(r.Mesh),
		MeshKey:      r.MeshKey,
	}
	i := slices.IndexFunc(r.Stages, func(s pipeline.StageReport) bool { return s.Outcome == r.Outcome })
	if i < 0 {
		return summary
	}
	summary.Reason = r.Stages[i].Reason
	if source := r.Stages[i].Source; source != nil {
		summary.Source = new(*source)
	}
	return summary
}

func cloneMeshReport(m foamlog.MeshReport) foamlog.MeshReport {
	m.FailedChecks = append([]string(nil), m.FailedChecks...)
	m.Layers = append([]foamlog.LayerRow(nil), m.Layers...)
	return m
}

// shareableLabel keeps the kind of a label such as "native 2612 /usr/lib/openfoam"
// and takes the version from the report.
func shareableLabel(label string, version foamrun.Version) string {
	kind, _, _ := strings.Cut(label, " ")
	return strings.TrimSpace(kind + " " + strconv.Itoa(version.API))
}
