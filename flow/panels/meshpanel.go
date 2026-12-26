// SPDX-License-Identifier: GPL-3.0-or-later

package panels

import (
	"fmt"
	"strings"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/foamlog"
	"oblikovati.org/flow/flow/pipeline"
	"oblikovati.org/flow/flow/studybook"
)

const (
	textMeshComes   = "Flow makes the picture of the mesh."
	textMeshPartial = "Showing part of the mesh (nearest 50 000 edges)."
)

// meshRunControls returns the quality readouts, failed-check callout, and view/override
// buttons for a study whose last run built a mesh. Older runs without a number omit that row.
func (f form) meshRunControls() ([]field, []wire.PanelControlSpec) {
	run := f.study.Entry.Run
	if run == nil || run.Mesh.Cells <= 0 {
		return nil, nil
	}
	fields := meshMetricFields(run.Mesh)
	below := f.meshActionControls(*run)
	return fields, below
}

func meshMetricFields(m foamlog.MeshReport) []field {
	fields := []field{readout("mesh.cells", "Mesh cells", countText(m.Cells))}
	if m.MaxNonOrthogonalityDeg > 0 {
		fields = append(fields, readout("mesh.maxNonOrtho", "Max non-orthogonality", readable(m.MaxNonOrthogonalityDeg)+"°"))
	}
	if m.MeanNonOrthogonalityDeg > 0 {
		fields = append(fields, readout("mesh.meanNonOrtho", "Mean non-orthogonality", readable(m.MeanNonOrthogonalityDeg)+"°"))
	}
	if m.SevereFaces > 0 {
		fields = append(fields, readout("mesh.severeFaces", "Severe faces (> 70°)", countText(m.SevereFaces)))
	}
	if m.MaxSkewness > 0 {
		fields = append(fields, readout("mesh.maxSkew", "Max skewness", readable(m.MaxSkewness)))
	}
	for _, row := range m.Layers {
		fields = append(fields, readout("mesh.layer."+row.Patch, "Layers, "+row.Patch, layerRowText(row)))
	}
	return fields
}

func layerRowText(row foamlog.LayerRow) string {
	return fmt.Sprintf("%s of %s (%s%%)", readable(row.Obtained), readable(row.Requested), readable(row.ThicknessPercent))
}

func (f form) meshActionControls(run studybook.RunSummary) []wire.PanelControlSpec {
	var controls []wire.PanelControlSpec
	if len(run.Mesh.FailedChecks) > 0 {
		controls = append(controls, callout("mesh.failedChecks", "Failed mesh checks", strings.Join(run.Mesh.FailedChecks, "\n"), types.CalloutError))
	}
	controls = append(controls, f.meshViewButtons(run)...)
	if isRefusedMesh(run) {
		controls = append(controls, f.locked(client.PanelButton("runRefusedMesh", "Run with this mesh", CommandRunRefusedMesh)))
	}
	return controls
}

func (f form) meshViewButtons(run studybook.RunSummary) []wire.PanelControlSpec {
	hide := client.PanelButton("hideMesh", "Hide mesh", CommandHideMesh)
	switch f.view.Mesh {
	case MeshShown:
		if f.view.MeshPartial {
			return []wire.PanelControlSpec{client.PanelLabel("meshPartial", textMeshPartial), hide}
		}
		return []wire.PanelControlSpec{hide}
	case MeshComes:
		return []wire.PanelControlSpec{client.PanelLabel("meshComes", textMeshComes), hide}
	default:
		label := "Show mesh"
		if isRefusedMesh(run) {
			label = "Show bad faces"
		}
		return []wire.PanelControlSpec{client.PanelButton("showMesh", label, CommandShowMesh)}
	}
}

func isRefusedMesh(run studybook.RunSummary) bool {
	return run.Mesh.Cells > 0 && !run.Mesh.OK && run.Outcome == pipeline.Failed
}
