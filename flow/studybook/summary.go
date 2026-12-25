// SPDX-License-Identifier: GPL-3.0-or-later

package studybook

import (
	"slices"
	"strconv"
	"strings"

	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/study"
)

// RunSummary is what the book keeps of the report of a run.
type RunSummary struct {
	StudyDigest  string                   `json:"studyDigest"`
	Fingerprint  string                   `json:"fingerprint"`
	RuntimeLabel string                   `json:"runtimeLabel"` // kind and version, no path
	Version      foamrun.Version          `json:"version"`
	Outcome      pipeline.Outcome         `json:"outcome"`
	Reason       string                   `json:"reason"`
	Source       *study.Source            `json:"source,omitempty"`
	Values       []pipeline.ReportedValue `json:"values,omitempty"`
	Warnings     []string                 `json:"warnings,omitempty"`
}

// Summarize takes from a report what can go into a document. Reason and source are
// those of the first stage with the outcome of the run.
//
//	entry.Run = new(studybook.Summarize(report))
func Summarize(r pipeline.Report) RunSummary {
	summary := RunSummary{
		StudyDigest: r.StudyDigest, Fingerprint: r.Fingerprint, Version: r.Version, Outcome: r.Outcome,
		RuntimeLabel: shareableLabel(r.RuntimeLabel, r.Version),
		Values:       append([]pipeline.ReportedValue(nil), r.Values...),
	}
	for _, warning := range r.Warnings {
		summary.Warnings = append(summary.Warnings, shareableText(warning))
	}
	i := slices.IndexFunc(r.Stages, func(s pipeline.StageReport) bool { return s.Outcome == r.Outcome })
	if i < 0 {
		return summary
	}
	summary.Reason = shareableReason(r.Stages[i])
	if source := r.Stages[i].Source; source != nil {
		summary.Source = new(*source)
	}
	return summary
}

// shareableLabel keeps the kind of a label such as "native 2612 /usr/lib/openfoam"
// and takes the version from the report.
func shareableLabel(label string, version foamrun.Version) string {
	kind, _, _ := strings.Cut(label, " ")
	return strings.TrimSpace(shareableText(kind) + " " + strconv.Itoa(version.API))
}
