// SPDX-License-Identifier: GPL-3.0-or-later

package study

import "slices"

// SourceKind tells which sort of thing of a study a Source names.
type SourceKind string

// The kinds of sources.
const (
	SourceCondition SourceKind = "condition"
	SourcePatch     SourceKind = "patch"
	SourceField     SourceKind = "field" // a part of the study, for example "mesh" or "stop.maxIterations"
)

// Source is the thing of a study that is the cause of a fault. The kind keeps apart
// equal IDs, for example a condition with the ID "mesh" and the field "mesh".
type Source struct {
	Kind SourceKind `json:"kind"`
	ID   string     `json:"id"`
}

// RegimeSource gives the source of a finding of CheckRegime. The target of
// regime.noGeometry is a patch ID, and the target of the other findings is a
// condition ID. An ID of a condition can have the form of a patch ID, so only the
// code decides. The source is nil for a finding without a target.
//
//	source := s.RegimeSource(study.CheckRegime(s, diameters, areas)[0])
func (s Study) RegimeSource(f Finding) *Source {
	if f.Target == "" {
		return nil
	}
	if f.Code != CodeRegimeNoGeometry {
		return &Source{Kind: SourceCondition, ID: f.Target}
	}
	return s.patchSource(PatchID(f.Target))
}

// patchSource gives the condition on a patch, or the patch when it has none.
func (s Study) patchSource(patch PatchID) *Source {
	i := slices.IndexFunc(s.Conditions, func(c Condition) bool { return c.Patch == patch })
	if i < 0 {
		return &Source{Kind: SourcePatch, ID: string(patch)}
	}
	return &Source{Kind: SourceCondition, ID: s.Conditions[i].ID}
}
