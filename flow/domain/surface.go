// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import (
	"errors"
	"fmt"

	"oblikovati.org/flow/flow/study"
)

// Region is the part of the surface that becomes one flow patch.
type Region struct {
	Patch     study.PatchID
	Triangles [][3]Point
	AreaM2    float64
}

// Surface is the boundary of the flow domain and its box. It is closed only when
// the study has all openings of the domain. Assemble does not check that.
type Surface struct {
	Regions  []Region
	Min, Max Point
}

// loopSource is a loop of a CAD face. Loop 0 is the face itself.
type loopSource struct {
	faceKey string
	loop    int
}

// Assemble gives one region for each CAD face and for each opening, in the order
// of the study. A face that is itself an opening has only the region of the
// opening. A face without a patch ID is an error, because the surface would
// have a hole there.
//
//	surface, err := domain.Assemble(s, snap)
func Assemble(s study.Study, snap Snapshot) (Surface, error) {
	faces, err := facesByKey(snap)
	if err != nil {
		return Surface{}, err
	}
	sources := regionSources(s)
	if err := checkSources(snap, sources); err != nil {
		return Surface{}, err
	}
	surface := Surface{Regions: make([]Region, len(sources))}
	for i, source := range sources {
		if surface.Regions[i], err = regionOf(faces, source); err != nil {
			return Surface{}, fmt.Errorf("patch %s: %w", source.Patch, err)
		}
	}
	surface.Min, surface.Max = box(surface.Regions)
	return surface, nil
}

func facesByKey(snap Snapshot) (map[string]Face, error) {
	if len(snap.Faces) == 0 {
		return nil, errors.New("the snapshot has no faces, expected the facets of a body")
	}
	faces := make(map[string]Face, len(snap.Faces))
	for _, f := range snap.Faces {
		if _, known := faces[f.Key]; known {
			return nil, fmt.Errorf("the face key %q is in the snapshot again, expected each key one time", f.Key)
		}
		faces[f.Key] = f
	}
	return faces, nil
}

// regionSources gives the faces that are not an opening, then the openings. A
// face has the same form as an opening with loop 0.
func regionSources(s study.Study) []study.Opening {
	isOpening := map[string]bool{}
	for _, o := range s.Openings {
		isOpening[o.FaceKey] = isOpening[o.FaceKey] || o.Loop == 0
	}
	var sources []study.Opening
	for _, b := range s.Faces {
		if !isOpening[b.FaceKey] {
			sources = append(sources, study.Opening{Patch: b.Patch, FaceKey: b.FaceKey})
		}
	}
	return append(sources, s.Openings...)
}

// checkSources makes sure that each face has one region, and each region one
// name.
func checkSources(snap Snapshot, sources []study.Opening) error {
	owners := make(map[loopSource]study.PatchID, len(sources))
	used := make(map[study.PatchID]bool, len(sources))
	for _, s := range sources {
		at := loopSource{s.FaceKey, s.Loop}
		if owner, taken := owners[at]; taken {
			return fmt.Errorf("loop %d of face %q has the patches %s and %s, expected one patch", s.Loop, s.FaceKey, owner, s.Patch)
		}
		if used[s.Patch] {
			return fmt.Errorf("the patch ID %s is in the study again, expected each ID one time", s.Patch)
		}
		owners[at], used[s.Patch] = s.Patch, true
	}
	for _, f := range snap.Faces {
		if _, bound := owners[loopSource{f.Key, 0}]; !bound {
			return fmt.Errorf("the face %q has no patch ID, expected a binding or an opening in the study", f.Key)
		}
	}
	return nil
}

func regionOf(faces map[string]Face, source study.Opening) (Region, error) {
	face, known := faces[source.FaceKey]
	if !known {
		return Region{}, fmt.Errorf("the face key %q is not in the snapshot, expected a face of the body", source.FaceKey)
	}
	facets, err := LidForLoop(face, source.Loop)
	if err != nil {
		return Region{}, err
	}
	return Region{Patch: source.Patch, Triangles: facets.corners(), AreaM2: Area(facets)}, nil
}

func box(regions []Region) (low, high Point) {
	low = regions[0].Triangles[0][0]
	high = low
	for _, r := range regions {
		for _, t := range r.Triangles {
			low, high = boxWith(low, high, t)
		}
	}
	return low, high
}

func boxWith(low, high Point, t [3]Point) (newLow, newHigh Point) {
	for axis := range low {
		low[axis] = min(low[axis], t[0][axis], t[1][axis], t[2][axis])
		high[axis] = max(high[axis], t[0][axis], t[1][axis], t[2][axis])
	}
	return low, high
}
