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

// loopSource is a loop of a CAD face.
type loopSource struct {
	faceKey string
	loop    int
}

// regionSource is a CAD face, or an opening at a loop of a face.
type regionSource struct {
	patch  study.PatchID
	at     loopSource
	isFace bool // the region has the facets of the face, and loop is 0
}

// Assemble gives one region for each CAD face and for each opening, in the order
// of the study. A face that is itself an opening has only the region of the
// opening. A face without a patch ID is an error, because the surface would
// have a hole there.
//
//	surface, err := domain.Assemble(s, snap)
func Assemble(s study.Study, snap Snapshot) (Surface, error) {
	if _, err := facesByKey(snap); err != nil {
		return Surface{}, err
	}
	sources := regionSources(s)
	if err := checkSources(snap, sources); err != nil {
		return Surface{}, err
	}
	surface := Surface{Regions: make([]Region, len(sources))}
	var err error
	for i, source := range sources {
		if surface.Regions[i], err = regionOf(snap, source, s.Domain); err != nil {
			return Surface{}, fmt.Errorf("patch %s: %w", source.patch, err)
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

// regionSources gives the faces that are not an opening, then the openings. Only a body that is
// the fluid has a face that is an opening as a whole. A bore stays a wall when an opening is at
// its outline.
func regionSources(s study.Study) []regionSource {
	isOpening := map[string]bool{}
	var openings []regionSource
	for _, o := range s.Openings {
		isFace := s.IsWholeFace(o)
		isOpening[o.FaceKey] = isOpening[o.FaceKey] || isFace
		openings = append(openings, regionSource{o.Patch, loopSource{o.FaceKey, o.Loop}, isFace})
	}
	var sources []regionSource
	for _, b := range s.Faces {
		if !isOpening[b.FaceKey] {
			sources = append(sources, regionSource{b.Patch, loopSource{b.FaceKey, 0}, true})
		}
	}
	return append(sources, openings...)
}

// checkSources makes sure that each face has one region, and each region one
// name.
func checkSources(snap Snapshot, sources []regionSource) error {
	owners := make(map[regionSource]study.PatchID, len(sources))
	used := make(map[study.PatchID]bool, len(sources))
	for _, s := range sources {
		unnamed := regionSource{at: s.at, isFace: s.isFace}
		if owner, taken := owners[unnamed]; taken {
			return fmt.Errorf("loop %d of face %q has the patches %s and %s, expected one patch", s.at.loop, s.at.faceKey, owner, s.patch)
		}
		if used[s.patch] {
			return fmt.Errorf("the patch ID %s is in the study again, expected each ID one time", s.patch)
		}
		owners[unnamed], used[s.patch] = s.patch, true
	}
	for _, f := range snap.Faces {
		if _, bound := owners[regionSource{at: loopSource{f.Key, 0}, isFace: true}]; !bound {
			return fmt.Errorf("the face %q has no patch ID, expected a binding or an opening in the study", f.Key)
		}
	}
	return nil
}

// regionOf gives the facets of a face, or the lid of an opening. The opening of a body that is
// the fluid can be the face itself, and LidForOpening then gives the face.
func regionOf(snap Snapshot, source regionSource, kind study.DomainKind) (Region, error) {
	if source.isFace {
		kind = study.DomainFluidBody
	}
	facets, err := LidForOpening(snap, study.Opening{FaceKey: source.at.faceKey, Loop: source.at.loop}, kind)
	if err != nil {
		return Region{}, err
	}
	return Region{Patch: source.patch, Triangles: facets.corners(), AreaM2: Area(facets)}, nil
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
