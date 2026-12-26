// SPDX-License-Identifier: GPL-3.0-or-later

package casegen

import (
	"fmt"
	"math"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/foamdict"
)

func seedSampleSet(s StreamlineSample) foamdict.Dict {
	switch {
	case s.Line != nil:
		return entryType("uniform").
			With("axis", foamdict.Word("x")).
			With("start", foamdict.Vector(withoutNegativeZero(s.Line[0]))).
			With("end", foamdict.Vector(withoutNegativeZero(s.Line[1]))).
			With("nPoints", foamdict.Integer(s.Count))
	case s.At != nil:
		return entryType("cloud").
			With("axis", foamdict.Word("x")).
			With("points", foamdict.List{foamdict.Vector(withoutNegativeZero(*s.At))})
	default:
		return entryType("patchSeed").
			With("patches", foamdict.List{foamdict.Word(s.FromPatch)}).
			With("axis", foamdict.Word("x")).
			With("maxPoints", foamdict.Integer(s.Count))
	}
}

func checkStreamlines(s StreamlineSample, mesh SampledMesh) error {
	starts := countStarts(s)
	if starts != 1 {
		return fmt.Errorf("streamlines %q: got %d starts (patch %q, line %v, point %v), expected exactly one of FromPatch, Line, or At",
			s.Name, starts, s.FromPatch, s.Line != nil, s.At != nil)
	}
	if mesh.Cells < 1 {
		return fmt.Errorf("streamlines %q: the mesh has %d cells, expected 1 or more", s.Name, mesh.Cells)
	}
	switch {
	case s.Line != nil:
		return checkLineSeeds(s)
	case s.At != nil:
		return checkPointSeed(s)
	default:
		return checkPatchSeeds(s, mesh)
	}
}

func countStarts(s StreamlineSample) int {
	starts := 0
	if s.FromPatch != "" {
		starts++
	}
	if s.Line != nil {
		starts++
	}
	if s.At != nil {
		starts++
	}
	return starts
}

func checkPatchSeeds(s StreamlineSample, mesh SampledMesh) error {
	if s.Count < 1 || s.Count > maxSeeds {
		return fmt.Errorf("streamlines %q: got %d points, expected 1 to %d", s.Name, s.Count, maxSeeds)
	}
	if mesh.Openings[s.FromPatch].Faces < 1 {
		return fmt.Errorf("streamlines %q start on the patch %q, expected an opening of the case: %s", s.Name, s.FromPatch, patchNames(mesh.openingIDs()))
	}
	return nil
}

func checkLineSeeds(s StreamlineSample) error {
	if s.Count < 2 || s.Count > maxSeeds {
		return fmt.Errorf("streamlines %q: got %d points for a line, expected 2 to %d", s.Name, s.Count, maxSeeds)
	}
	if !pointIsFinite(s.Line[0]) || !pointIsFinite(s.Line[1]) {
		return fmt.Errorf("streamlines %q: line %v to %v m, expected finite coordinates", s.Name, s.Line[0], s.Line[1])
	}
	if s.Line[0] == s.Line[1] {
		return fmt.Errorf("streamlines %q: start and end are both %v m, expected two distinct points", s.Name, s.Line[0])
	}
	return nil
}

func checkPointSeed(s StreamlineSample) error {
	if s.Count != 1 {
		return fmt.Errorf("streamlines %q: got %d points for a single start point, expected 1", s.Name, s.Count)
	}
	if !pointIsFinite(*s.At) {
		return fmt.Errorf("streamlines %q: point %v m, expected finite coordinates", s.Name, *s.At)
	}
	return nil
}

func pointIsFinite(p domain.Point) bool {
	for _, v := range p {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}
