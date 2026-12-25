// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"cmp"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/study"
)

const (
	// areaTolerance is the difference between the area of a patch and that of its CAD
	// face that gives a warning, as a part of the CAD area.
	areaTolerance = 0.05
	// listedAreas is the largest number of patches with a line of their own.
	listedAreas = 10
)

// areaFault is a patch that does not have the area of its CAD face.
type areaFault struct {
	patch         study.PatchID
	meshM2, cadM2 float64
}

func (f areaFault) difference() float64 { return (f.meshM2 - f.cadM2) / f.cadM2 }

// checkAreas compares the patches with the CAD model, because a patch can get cells of
// its neighbour, and the values on it are then those of a different face. The two areas
// are the sum of the mesh faces of the patch, and the sum of the facets of its region
// in the surface of the case.
//
// It compares each opening and each face that is complete at the fluid. A face without
// mesh faces is dry. A face that goes through an opening, and that opening, have only a
// part of their area in the mesh, so there is no value to compare with, and the report
// names them.
func (r *caseRun) checkAreas() StageReport {
	areas, err := r.meshAreas()
	if err != nil {
		return failure(withFault("the areas of the patches cannot be read", err))
	}
	regions, err := r.surfaceRegions()
	if err != nil {
		return failure(withFault("the areas of the CAD faces cannot be read", err))
	}
	compared := compareAreas(areas, regions)
	r.warnOfAreas(compared.faults)
	r.warnOfPartialPatches(compared.partial)
	return StageReport{Outcome: Complete}
}

func (r *caseRun) meshAreas() (areas map[study.PatchID]float64, err error) {
	patches, err := r.meshPatches()
	if err != nil {
		return nil, err
	}
	mesh := filepath.Join(r.folder, "constant", "polyMesh")
	err = readFile(filepath.Join(mesh, "faces"), func(faces io.Reader) error {
		return readFile(filepath.Join(mesh, "points"), func(points io.Reader) (err error) {
			areas, err = patchAreas(patches, faces, points)
			return err
		})
	})
	return areas, err
}

// areaComparison has the patches with a wrong area, the worst first, and the patches
// that have no value to compare with.
type areaComparison struct {
	faults  []areaFault
	partial []study.PatchID
}

// compareAreas tests only the patches with a difference for a face that goes through an
// opening, because the test is slow.
func compareAreas(areas map[study.PatchID]float64, regions []domain.Region) areaComparison {
	var compared areaComparison
	for _, region := range regions {
		fault := areaFault{region.Patch, areas[region.Patch], region.AreaM2}
		if fault.meshM2 == 0 || math.Abs(fault.difference()) <= areaTolerance {
			continue
		}
		if region.IsCut(regions) {
			compared.partial = append(compared.partial, region.Patch)
			continue
		}
		compared.faults = append(compared.faults, fault)
	}
	slices.SortStableFunc(compared.faults, func(a, b areaFault) int {
		return cmp.Compare(math.Abs(b.difference()), math.Abs(a.difference()))
	})
	return compared
}

func (r *caseRun) warnOfPartialPatches(partial []study.PatchID) {
	if len(partial) == 0 {
		return
	}
	names := make([]string, len(partial))
	for i, patch := range partial {
		names[i] = string(patch) + faceOf(r.study, patch)
	}
	r.report.Warnings = append(r.report.Warnings, "patch area: "+strings.Join(names, ", ")+" were not compared with the CAD model, "+
		"because a face goes through an opening: only a part of the face and of the opening is at the fluid")
}

func (r *caseRun) warnOfAreas(faults []areaFault) {
	for _, f := range faults[:min(len(faults), listedAreas)] {
		r.report.Warnings = append(r.report.Warnings, fmt.Sprintf("patch area: %s%s has %.4g m2 in the mesh and %.4g m2 in the CAD model, a difference of %+.1f %%, expected %g %% or less",
			f.patch, faceOf(r.study, f.patch), f.meshM2, f.cadM2, 100*f.difference(), 100*areaTolerance))
	}
	if len(faults) > listedAreas {
		r.report.Warnings = append(r.report.Warnings, fmt.Sprintf("patch area: %d patches have a difference of more than %g %%, and the %d worst are in this list",
			len(faults), 100*areaTolerance, listedAreas))
	}
}

// faceOf names the CAD face of a patch, or is "" for a patch without one.
func faceOf(s study.Study, patch study.PatchID) string {
	for _, face := range s.Faces {
		if face.Patch == patch {
			return fmt.Sprintf(" (CAD face %q)", face.FaceKey)
		}
	}
	for _, o := range s.Openings {
		if o.Patch == patch && o.Loop == 0 {
			return fmt.Sprintf(" (CAD face %q)", o.FaceKey)
		}
		if o.Patch == patch {
			return fmt.Sprintf(" (loop %d of the CAD face %q)", o.Loop, o.FaceKey)
		}
	}
	return ""
}
