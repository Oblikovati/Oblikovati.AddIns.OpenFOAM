// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"math/big"
	"slices"
	"strings"

	"oblikovati.org/flow/flow/study"
)

// Seeds are the two points that tell the mesher which cells to keep. Inside is
// in the fluid, and Outside is outside the part.
type Seeds struct{ Inside, Outside Point }

// insideWinding is the winding number of the CAD faces around a point in the
// fluid. The body of an internal domain is the solid around the fluid.
var insideWinding = map[study.DomainKind]float64{study.DomainInternal: 0, study.DomainFluidBody: 1}

// seedDepths are the distances from the lid to try, in hydraulic diameters.
var seedDepths = []float64{0.25, 0.5, 1}

// seedOffset moves a point away from the round coordinates that cell faces have,
// as a part of the surface cell.
var seedOffset = Point{0.0137, 0.0211, 0.0173}

// centerTolerance is the largest distance of the center of a lid from the lid,
// as a part of the surface cell. A flat lid has only rounding errors there.
const centerTolerance = 0.1

// FindSeeds gives one point that is proven to be in the fluid and one that is
// proven to be outside. The inside point is behind the first opening, by patch
// ID, that has a free path to such a point. cellM is the edge of a surface cell
// in metres.
//
//	seeds, err := domain.FindSeeds(s, snap, 0.0008)
func FindSeeds(s study.Study, snap Snapshot, cellM float64) (Seeds, error) {
	if !(cellM > 0) || math.IsInf(cellM, 0) { // the negated form also refuses NaN
		return Seeds{}, fmt.Errorf("the surface cell is %g m, expected a finite length above 0", cellM)
	}
	surface, err := Assemble(s, snap)
	if err != nil {
		return Seeds{}, err
	}
	inside, err := findInside(s, snap, surface, cellM)
	if err != nil {
		return Seeds{}, err
	}
	outside, err := findOutside(snap, surface, math.Ldexp(cellM, s.Mesh.SurfaceLevel))
	return Seeds{Inside: inside, Outside: outside}, err
}

// insideSearch has the facts that prove an inside point.
type insideSearch struct {
	faces   []Face
	surface Surface
	cellM   float64
	winding float64
}

func findInside(s study.Study, snap Snapshot, surface Surface, cellM float64) (Point, error) {
	winding, known := insideWinding[s.Domain]
	if !known {
		return Point{}, fmt.Errorf("the domain is %q, expected %s or %s", s.Domain, study.DomainInternal, study.DomainFluidBody)
	}
	if len(s.Openings) == 0 {
		return Point{}, errors.New("the study has no opening, expected at least 1 to find the fluid behind it")
	}
	search := insideSearch{snap.Faces, surface, cellM, winding}
	openings := slices.Clone(s.Openings)
	slices.SortFunc(openings, func(a, b study.Opening) int { return cmp.Compare(a.Patch, b.Patch) })
	refusals := make([]string, len(openings))
	for i, o := range openings {
		p, err := search.behindLid(o.Patch)
		if err == nil {
			return p, nil
		}
		refusals[i] = fmt.Sprintf("%s (face %q, loop %d): %v", o.Patch, o.FaceKey, o.Loop, err)
	}
	return Point{}, fmt.Errorf("no inside point found, expected one behind at least 1 opening: %s", strings.Join(refusals, "; "))
}

// behindLid gives the first valid point on the normal through the lid center.
func (s insideSearch) behindLid(patch study.PatchID) (Point, error) {
	lid := s.surface.Regions[slices.IndexFunc(s.surface.Regions, func(r Region) bool { return r.Patch == patch })]
	center, outward := lid.centerAndNormal()
	// A point behind a center in a gap of the lid can be in a different space.
	if gap := lid.distance(center); !(gap <= centerTolerance*s.cellM) {
		return Point{}, fmt.Errorf("the center %v is %.3g m from the lid, expected a flat lid without a gap at its center", center, gap)
	}
	diameter := lid.hydraulicDiameter()
	refusals := make([]string, len(seedDepths))
	for i, part := range seedDepths {
		depth := part * diameter
		p := center.minus(outward.times(depth)).plus(seedOffset.times(s.cellM))
		err := s.check(p, center, patch)
		if err == nil {
			return p, nil
		}
		refusals[i] = fmt.Sprintf("at %.3g m %v", depth, err)
	}
	return Point{}, errors.New(strings.Join(refusals, ", "))
}

// check proves that p is in the fluid behind the lid with this center. The other
// lids also stop the path, because the space behind them is not in the domain.
func (s insideSearch) check(p, center Point, patch study.PatchID) error {
	for _, r := range s.surface.Regions {
		if r.Patch != patch && r.touches(center, p) {
			return fmt.Errorf("the patch %s is between the lid and the point, expected a free path", r.Patch)
		}
		if gap := r.distance(p); !(gap >= s.cellM) {
			return fmt.Errorf("the patch %s is %.3g m from the point, expected at least one cell of %.3g m", r.Patch, gap, s.cellM)
		}
	}
	if !s.surface.boxHas(p) {
		return fmt.Errorf("the point %v is outside the box of the part, expected a point from %v to %v", p, s.surface.Min, s.surface.Max)
	}
	if w := WindingNumber(p, s.faces); !(math.Abs(w-s.winding) < 0.5) {
		return fmt.Errorf("the winding number is %.3g, expected %g", w, s.winding)
	}
	return nil
}

// findOutside goes 1.5 background cells away from the lowest corner of the box.
func findOutside(snap Snapshot, surface Surface, backgroundM float64) (Point, error) {
	step := 1.5 * backgroundM
	p := surface.Min.minus(Point{step, step, step})
	for axis := range p {
		if !(p[axis] < surface.Min[axis]) || math.IsInf(p[axis], 0) {
			return Point{}, fmt.Errorf("the outside point %v is not below the corner %v of the box, expected a background cell that fits the part, got %g m",
				p, surface.Min, backgroundM)
		}
	}
	if w := WindingNumber(p, snap.Faces); !(math.Abs(w) < 0.5) {
		return Point{}, fmt.Errorf("the winding number at the outside point %v is %.3g, expected 0 for a closed body", p, w)
	}
	return p, nil
}

// WindingNumber tells how many times the faces go around p: 1 in a closed body,
// 0 outside it, and a part of 1 for faces that are not closed. It is NaN for
// facets that are not valid, so that no comparison with it can prove a point.
//
//	inSolid := domain.WindingNumber(p, snap.Faces) > 0.5
func WindingNumber(p Point, faces []Face) float64 {
	halfAngles := 0.0
	for _, f := range faces {
		if f.check() != nil {
			return math.NaN()
		}
		for _, t := range f.corners() {
			halfAngles += halfSolidAngle(p, t)
		}
	}
	return halfAngles / (2 * math.Pi)
}

// halfSolidAngle is half the solid angle of a triangle seen from p, by the
// formula of Van Oosterom and Strackee (1983). It is positive behind the triangle.
func halfSolidAngle(p Point, t [3]Point) float64 {
	a, b, c := t[0].minus(p), t[1].minus(p), t[2].minus(p)
	la, lb, lc := a.length(), b.length(), c.length()
	return math.Atan2(a.dot(b.cross(c)), la*lb*lc+a.dot(b)*lc+b.dot(c)*la+c.dot(a)*lb)
}

func (s Surface) boxHas(p Point) bool {
	for axis := range p {
		if p[axis] < s.Min[axis] || p[axis] > s.Max[axis] {
			return false
		}
	}
	return true
}

// centerAndNormal gives the center of the area and the mean normal of length 1.
func (r Region) centerAndNormal() (center, normal Point) {
	area := 0.0
	for _, t := range r.Triangles {
		n := triangleNormal(t)
		weight := n.length()
		center = center.plus(t[0].plus(t[1]).plus(t[2]).times(weight / 3))
		normal = normal.plus(n)
		area += weight
	}
	return center.times(1 / area), normal.unit()
}

// hydraulicDiameter joins the triangles to one face again, because
// HydraulicDiameter finds common edges by equal coordinates.
func (r Region) hydraulicDiameter() float64 {
	var f Face
	for i, t := range r.Triangles {
		f.Vertices = append(f.Vertices, t[:]...)
		f.Triangles = append(f.Triangles, [3]int{3 * i, 3*i + 1, 3*i + 2})
	}
	return HydraulicDiameter(f)
}

func (r Region) distance(p Point) float64 {
	nearest := math.Inf(1)
	for _, t := range r.Triangles {
		nearest = min(nearest, triangleDistance(p, t))
	}
	return nearest
}

// triangleDistance is the distance to the plane if p is above or below the
// triangle, and otherwise the distance to the nearest edge.
func triangleDistance(p Point, t [3]Point) float64 {
	normal := triangleNormal(t).unit()
	above := normal != Point{}
	nearest := math.Inf(1)
	for i, from := range t {
		edge, arm := t[(i+1)%3].minus(from), p.minus(from)
		above = above && normal.dot(edge.cross(arm)) >= 0
		nearest = min(nearest, edgeDistance(arm, edge))
	}
	if above {
		return math.Abs(normal.dot(p.minus(t[0])))
	}
	return nearest
}

// edgeDistance is the distance from arm to the line from the origin to edge.
func edgeDistance(arm, edge Point) float64 {
	square := edge.dot(edge)
	if square == 0 {
		return arm.length()
	}
	along := min(max(arm.dot(edge)/square, 0), 1)
	return arm.minus(edge.times(along)).length()
}

func (r Region) touches(from, to Point) bool {
	return slices.ContainsFunc(r.Triangles, func(t [3]Point) bool { return triangleTouches(t, from, to) })
}

// triangleTouches tells if the line between two points has a point in common
// with the triangle. The signs are exact and an edge belongs to its triangle, so
// a line cannot go between two adjacent triangles. A line in the plane of the
// triangle does not touch it: it only goes along the surface, and a line that
// goes into a body there also touches an adjacent triangle.
func triangleTouches(t [3]Point, from, to Point) bool {
	ab, bc, ca := volumeSign(from, to, t[0], t[1]), volumeSign(from, to, t[1], t[2]), volumeSign(from, to, t[2], t[0])
	if min(ab, bc, ca) < 0 && max(ab, bc, ca) > 0 {
		return false
	}
	start, end := volumeSign(t[0], t[1], t[2], from), volumeSign(t[0], t[1], t[2], to)
	return start != end
}

// volumeErrorBound is the largest rounding error of the sum in volumeSign, as a
// part of the sum of its absolute products. Each product has at most 8 roundings
// on its way into the sum, and the sum of the absolute products has as many.
// With the unit roundoff u = 2^-53 this gives 16u.
const volumeErrorBound = 16.0 / (1 << 53)

// volumeSign is the exact sign of the volume of the tetrahedron a, b, c, d: 1
// when a, b, c is counterclockwise seen from d, and 0 for four points in one
// plane. As orientation, it uses the rounded value only when
// the rounding error cannot change the sign.
func volumeSign(a, b, c, d Point) int {
	u, v, w := b.minus(a), c.minus(a), d.minus(a)
	volume, size := 0.0, 0.0
	for i := range u {
		j, k := (i+1)%3, (i+2)%3
		left, right := float64(v[j]*w[k]), float64(v[k]*w[j])
		volume += float64(u[i] * (left - right))
		size += float64(math.Abs(u[i]) * (math.Abs(left) + math.Abs(right)))
	}
	if math.Abs(volume) > volumeErrorBound*size {
		return cmp.Compare(volume, 0)
	}
	return exactVolumeSign(a, b, c, d)
}

func exactVolumeSign(a, b, c, d Point) int {
	var u, v, w [3]*big.Rat
	for i := range a {
		u[i], v[i], w[i] = exactDifference(b[i], a[i]), exactDifference(c[i], a[i]), exactDifference(d[i], a[i])
	}
	volume := new(big.Rat)
	for i := range u {
		j, k := (i+1)%3, (i+2)%3
		left, right := new(big.Rat).Mul(v[j], w[k]), new(big.Rat).Mul(v[k], w[j])
		volume.Add(volume, left.Mul(u[i], left.Sub(left, right)))
	}
	return volume.Sign()
}
