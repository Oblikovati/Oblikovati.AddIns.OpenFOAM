// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import (
	"fmt"
	"math"

	"oblikovati.org/flow/flow/study"
)

// lateralRays is the number of directions in the plane perpendicular to a lid
// normal used to test whether front space is enclosed by solid walls (ADR-0020).
const lateralRays = 16

// CheckInsidePoint verifies that point is finite, lies inside surface's bounding
// box, is at least cellM from every region of surface, and has the winding number
// required by s.Domain (0 for internal flow, 1 for a fluid body).
//
//	err := domain.CheckInsidePoint(s, snap, surface, 0.0008, domain.Point{0.05, 0, 0})
func CheckInsidePoint(s study.Study, snap Snapshot, surface Surface, cellM float64, point Point) error {
	if !(cellM > 0) || math.IsInf(cellM, 0) {
		return fmt.Errorf("the surface cell is %g m, expected a finite length above 0", cellM)
	}
	winding, known := insideWinding[s.Domain]
	if !known {
		return fmt.Errorf("the domain is %q, expected %s or %s", s.Domain, study.DomainInternal, study.DomainFluidBody)
	}
	if !pointIsFinite(point) {
		return fmt.Errorf("the inside point %v is not finite, expected 3 finite coordinates in metres", point)
	}
	return checkInsideGeometry(snap.Faces, surface, cellM, winding, point)
}

func checkInsideGeometry(faces []Face, surface Surface, cellM, winding float64, point Point) error {
	if !surface.boxHas(point) {
		return fmt.Errorf("the inside point %v is outside the box of the part, expected a point from %v to %v", point, surface.Min, surface.Max)
	}
	for _, r := range surface.Regions {
		if gap := r.distance(point); !(gap >= cellM) {
			return fmt.Errorf("the inside point %v is %.3g m from patch %s, expected at least one cell of %.3g m", point, gap, r.Patch, cellM)
		}
	}
	if w := WindingNumber(point, faces); !(math.Abs(w-winding) < 0.5) {
		return fmt.Errorf("the inside point %v has winding number %.3g, expected %g for a point in the fluid", point, w, winding)
	}
	return nil
}

func pointIsFinite(p Point) bool {
	for _, c := range p {
		if math.IsNaN(c) || math.IsInf(c, 0) {
			return false
		}
	}
	return true
}

// isLaterallyEnclosed reports whether every ray from p in the plane perpendicular
// to normal hits a CAD face of faces. The frame is anchored to the lid's own normal
// and first rim edge so rigid rotations of the part yield identical results (ADR-0020).
func isLaterallyEnclosed(faces []Face, lid Face, p, normal Point, diameterM float64) bool {
	u, v, ok := lateralFrame(lid, normal)
	if !ok {
		return false
	}
	reach := lateralReach(faces, p, diameterM)
	for k := range lateralRays {
		sine, cosine := math.Sincos(2 * math.Pi * float64(k) / lateralRays)
		dir := u.times(cosine).plus(v.times(sine))
		if !hitsAnyFace(faces, p, p.plus(dir.times(reach))) {
			return false
		}
	}
	return true
}

// lateralFrame builds a right-handed unit frame (u, v) perpendicular to normal,
// anchored to the first non-degenerate chord of lid.Vertices.
func lateralFrame(lid Face, normal Point) (u, v Point, ok bool) {
	n := normal.unit()
	if n == (Point{}) || len(lid.Vertices) < 2 {
		return Point{}, Point{}, false
	}
	origin := lid.Vertices[0]
	for _, vertex := range lid.Vertices[1:] {
		edge := vertex.minus(origin)
		proj := edge.minus(n.times(edge.dot(n)))
		if proj.length() > 0 {
			u = proj.unit()
			return u, n.cross(u), true
		}
	}
	return Point{}, Point{}, false
}

// lateralReach is a rotation-invariant distance strictly beyond every vertex of faces.
func lateralReach(faces []Face, from Point, diameterM float64) float64 {
	far := diameterM
	for _, f := range faces {
		for _, v := range f.Vertices {
			far = max(far, v.minus(from).length())
		}
	}
	return far + diameterM
}

func hitsAnyFace(faces []Face, from, to Point) bool {
	for _, f := range faces {
		if _, hit := firstTouch(f.corners(), from, to); hit {
			return true
		}
	}
	return false
}
