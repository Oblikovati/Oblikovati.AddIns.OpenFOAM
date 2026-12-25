// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"cmp"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"slices"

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
// part of their area in the mesh, so there is no value to compare with.
func (r *caseRun) checkAreas() StageReport {
	areas, err := r.meshAreas()
	if err != nil {
		return failure(withFault("the areas of the patches cannot be read", err))
	}
	regions, err := r.surfaceRegions()
	if err != nil {
		return failure(withFault("the areas of the CAD faces cannot be read", err))
	}
	r.warnOfAreas(areaFaults(areas, regions))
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

// areaFaults has the worst patch first. The test for a face that goes through an
// opening is only for the patches with a difference, because it is slow.
func areaFaults(areas map[study.PatchID]float64, regions []domain.Region) []areaFault {
	var faults []areaFault
	for _, region := range regions {
		fault := areaFault{region.Patch, areas[region.Patch], region.AreaM2}
		if fault.meshM2 == 0 || math.Abs(fault.difference()) <= areaTolerance || region.IsCut(regions) {
			continue
		}
		faults = append(faults, fault)
	}
	slices.SortStableFunc(faults, func(a, b areaFault) int {
		return cmp.Compare(math.Abs(b.difference()), math.Abs(a.difference()))
	})
	return faults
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
