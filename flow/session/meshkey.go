// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"reflect"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/study"
)

// meshKeyCache avoids rebuilding mesh files on every view refresh while the study mesh
// inputs and runtime version stay unchanged.
type meshKeyCache struct {
	mesh      study.MeshRequest
	hasInside bool
	inside    [3]float64
	version   int
	key       string
	valid     bool
}

func (c *meshKeyCache) matches(s study.Study, version int) bool {
	if !c.valid || c.version != version || (s.InsidePointM != nil) != c.hasInside {
		return false
	}
	if c.hasInside && *s.InsidePointM != c.inside {
		return false
	}
	m := s.Mesh
	m.RefusedMesh = ""
	return reflect.DeepEqual(c.mesh, m)
}

func (c *meshKeyCache) store(s study.Study, version int, key string) {
	m := s.Mesh
	m.RefusedMesh = ""
	c.mesh, c.version, c.key, c.valid = m, version, key, true
	c.hasInside = s.InsidePointM != nil
	if c.hasInside {
		c.inside = *s.InsidePointM
	}
}

func (r reading) currentMeshKey(s study.Study, version int) string {
	if r.fingerprint == "" || r.surface == nil || version <= 0 || len(r.snap.Faces) == 0 {
		return ""
	}
	if r.meshKey != nil && r.meshKey.matches(s, version) {
		return r.meshKey.key
	}
	key := computeMeshKey(s, r.snap, r.smallestM(), version)
	if r.meshKey != nil {
		r.meshKey.store(s, version, key)
	}
	return key
}

func computeMeshKey(s study.Study, snap domain.Snapshot, smallestM float64, version int) string {
	withAll := withFaces(s, snap)
	surface, err := domain.Assemble(withAll, snap)
	if err != nil {
		return ""
	}
	size, err := casegen.Size(withAll, surface, smallestM)
	if err != nil {
		return ""
	}
	seeds, err := domain.FindSeeds(withAll, snap, size.SurfaceM)
	if err != nil {
		return ""
	}
	files, err := casegen.MeshFiles(casegen.Input{Study: withAll, Snapshot: snap, Surface: surface, Seeds: seeds, Ranks: 1}, size)
	if err != nil {
		return ""
	}
	return casegen.MeshKey(casegen.Case{Files: files}, version)
}
