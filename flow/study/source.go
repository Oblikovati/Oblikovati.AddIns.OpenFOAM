// SPDX-License-Identifier: GPL-3.0-or-later

package study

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
