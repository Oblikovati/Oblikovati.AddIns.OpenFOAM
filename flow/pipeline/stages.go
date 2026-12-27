// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/foamlog"
	"oblikovati.org/flow/flow/foamrun"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/vtp"
)

// The names of the stages, in the order of a run.
const (
	StageMesh      = "Mesh"
	StageDecompose = "Decompose"
	StageSolve     = "Solve"
	StageSample    = "Sample" // after a run, on request
)

// layerCoverage is the part of the layers and of their thickness that a wall must
// get. With less there is a warning (feature F06.2).
const layerCoverage = 0.8

type stage struct {
	name    string
	maximum int // iterations
	run     func(context.Context) StageReport
}

// stagesOfSolver is for a run whose number of ranks is known.
func (r *caseRun) stagesOfSolver() []stage {
	var stages []stage
	if r.ranks > 1 {
		stages = append(stages, stage{StageDecompose, 0, r.decompose})
	}
	return append(stages, stage{StageSolve, r.study.Stop.MaxIterations, r.solve})
}

func (r *caseRun) decompose(ctx context.Context) StageReport {
	step := casegen.DecomposePar
	if r.continueFrom != "" {
		step = casegen.DecomposeLatest
	}
	return r.judge(r.program(ctx, step))
}

// mesh stops at the first step that is not Complete.
func (r *caseRun) mesh(ctx context.Context) StageReport {
	report := r.judge(r.program(ctx, casegen.BlockMesh))
	for _, step := range []func(context.Context) StageReport{r.fitMesh, r.examineMesh, r.fitRanks} {
		if report.Outcome != Complete {
			return report
		}
		report = step(ctx)
	}
	return report
}

func (r *caseRun) fitMesh(ctx context.Context) StageReport {
	end := r.program(ctx, casegen.SnappyHexMesh)
	report := r.judge(end)
	if report.Outcome == Failed {
		return r.nameLeak(report, end.logPath)
	}
	if report.Outcome != Complete {
		return report
	}
	wet, err := r.wetPatches()
	if err != nil {
		return faulted("the patches of the mesh cannot be read", err)
	}
	r.listDryPatches(wet)
	if report = r.checkPatches(wet); report.Outcome == Complete {
		report = r.checkAreas()
	}
	if report.Outcome != Complete {
		return report
	}
	return r.checkLayers(end.logPath, wet)
}

// nameLeak gives the reason of a failure that is a leak: the file with the path from
// the fluid to the outside.
func (r *caseRun) nameLeak(report StageReport, logPath string) StageReport {
	leakFile, leaks := "", false
	err := readFile(logPath, func(log io.Reader) error {
		leakFile, leaks = foamlog.LeakPathFile(log)
		return nil
	})
	if err != nil || !leaks {
		return report
	}
	leakFile = foamrun.CaseRelative(leakFile, r.folder)
	if leakFile != leakPathFile {
		report.Reason = "leak: the path from the fluid to the outside is not at its place in the case"
		report.addDetail("leak path file " + leakFile)
		return report
	}
	return r.provenLeak(report, leakFile)
}

// provenLeak reads the points of the path only as a proof that a user can see it.
func (r *caseRun) provenLeak(report StageReport, leakFile string) StageReport {
	report.Reason = "leak: " + leakFile
	var leak vtp.PolyData
	err := readFile(filepath.Join(r.folder, filepath.FromSlash(leakFile)), func(file io.Reader) (err error) {
		leak, err = vtp.Read(file)
		return err
	})
	if err != nil || len(leak.Points) == 0 {
		report.Reason = fmt.Sprintf("leak: %s has %d points, expected points of a path", leakFile, len(leak.Points))
	}
	if err != nil {
		report.addDetail(err.Error())
	}
	return report
}

// wetPatches are the patches that have faces in the mesh.
func (r *caseRun) wetPatches() (map[study.PatchID]bool, error) {
	patches, err := r.meshPatches()
	wet := map[study.PatchID]bool{}
	for _, patch := range patches {
		wet[study.PatchID(patch.Name)] = patch.Faces > 0
	}
	return wet, err
}

func (r *caseRun) meshPatches() (patches []PatchCount, err error) {
	err = readFile(filepath.Join(r.folder, "constant", "polyMesh", "boundary"), func(boundary io.Reader) (err error) {
		patches, err = PatchCounts(boundary)
		return err
	})
	return patches, err
}

// listDryPatches finds the faces outside the fluid, which have no patch. That is no
// fault.
func (r *caseRun) listDryPatches(wet map[study.PatchID]bool) {
	for _, face := range r.study.Faces {
		if !wet[face.Patch] {
			r.report.DryPatches = append(r.report.DryPatches, face.Patch)
		}
	}
}

// checkPatches refuses a mesh without an opening or without a face that has a
// condition. The source is the first condition that has no effect.
func (r *caseRun) checkPatches(wet map[study.PatchID]bool) StageReport {
	missing := slices.DeleteFunc(r.expectedPatches(), func(patch study.PatchID) bool { return wet[patch] })
	if len(missing) == 0 {
		return StageReport{Outcome: Complete}
	}
	names := make([]string, len(missing))
	for i, patch := range missing {
		c, _ := r.study.ConditionOn(patch)
		names[i] = fmt.Sprintf("%s (condition %q)", patch, c.ID)
	}
	first, _ := r.study.ConditionOn(missing[0])
	return StageReport{Outcome: Failed, Source: conditionSource(first.ID),
		Reason: "the mesh has no faces on " + strings.Join(names, ", ") + ", expected faces on each opening and on each face with a condition"}
}

func (r *caseRun) expectedPatches() []study.PatchID {
	var patches []study.PatchID
	for _, o := range r.study.Openings {
		patches = append(patches, o.Patch)
	}
	for _, c := range r.study.Conditions {
		if !slices.Contains(patches, c.Patch) {
			patches = append(patches, c.Patch)
		}
	}
	return patches
}

// checkLayers adds a warning for each wall with few or thin layers. Some requests
// that study.Check permits, such as 12 layers with a growth of 2, give no layers.
func (r *caseRun) checkLayers(logPath string, wet map[study.PatchID]bool) StageReport {
	err := readFile(logPath, func(log io.Reader) (err error) {
		r.report.Mesh.Layers, err = foamlog.ReadLayers(log)
		return err
	})
	if err != nil {
		return faulted("the layer table of snappyHexMesh cannot be read", err)
	}
	for _, face := range r.study.Faces {
		if r.study.Mesh.Layers > 0 && wet[face.Patch] {
			r.warnOfLayers(string(face.Patch))
		}
	}
	return StageReport{Outcome: Complete}
}

// warnOfLayers treats a wall that is not in the table as a wall without layers.
func (r *caseRun) warnOfLayers(wall string) {
	requested := float64(r.study.Mesh.Layers)
	var row foamlog.LayerRow
	if i := slices.IndexFunc(r.report.Mesh.Layers, func(l foamlog.LayerRow) bool { return l.Patch == wall }); i >= 0 {
		row = r.report.Mesh.Layers[i]
	}
	if row.Obtained >= layerCoverage*requested && row.ThicknessPercent >= 100*layerCoverage {
		return
	}
	r.report.Warnings = append(r.report.Warnings, fmt.Sprintf("layers: the wall %s got %g of %g layers and %g %% of their thickness, expected %g %% or more of both",
		wall, row.Obtained, requested, row.ThicknessPercent, 100*layerCoverage))
}

// permittedBadMeshWarning records that the user explicitly accepted a checkMesh refusal.
const permittedBadMeshWarning = "checkMesh does not accept the mesh, and the user permitted this run"

// examineMesh accepts only a mesh that checkMesh accepts (feature F06.4), unless the user
// explicitly permitted this exact mesh by its MeshKey (ADR-0019).
func (r *caseRun) examineMesh(ctx context.Context) StageReport {
	end := r.program(ctx, casegen.CheckMesh)
	report := r.judge(end)
	if report.Outcome != Complete {
		return report
	}
	var mesh foamlog.MeshReport
	err := readFile(end.logPath, func(log io.Reader) (err error) {
		mesh, err = foamlog.ReadCheckMesh(log)
		return err
	})
	if err != nil {
		return faulted("the result of checkMesh cannot be read", err)
	}
	mesh.Layers = r.report.Mesh.Layers
	r.report.Mesh = mesh
	return r.checkMeshVerdict(mesh, report)
}

func (r *caseRun) checkMeshVerdict(mesh foamlog.MeshReport, report StageReport) StageReport {
	if mesh.OK {
		return report
	}
	if r.study.Mesh.RefusedMesh != "" && r.study.Mesh.RefusedMesh == r.report.MeshKey {
		r.report.Warnings = append(r.report.Warnings, permittedBadMeshWarning)
		return report
	}
	return refusedMesh(mesh.FailedChecks)
}

// refusedMesh has the lines of checkMesh as its detail.
func refusedMesh(checks []string) StageReport {
	report := failure("checkMesh does not accept the mesh")
	report.Detail = strings.Join(checks, "\n")
	return report
}
