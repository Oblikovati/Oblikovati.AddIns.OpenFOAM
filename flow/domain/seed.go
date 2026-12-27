// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import (
	"cmp"
	"errors"
	"fmt"
	"math"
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

// seedDepths are the distances from the lid to try, in hydraulic diameters. The
// smallest is the last, because it is only for a domain that is shallow there.
var seedDepths = []float64{0.25, 0.5, 1, 0.125}

// seedOffset moves a point away from the round coordinates that cell faces have,
// as a part of the surface cell.
var seedOffset = Point{0.0137, 0.0211, 0.0173}

// pathMargin is a length as a part of the surface cell. It is far above the
// rounding errors of a point on a lid, and far below each gap that has a cell.
const pathMargin = 1e-6

// FindSeeds gives one point that is proven to be in the fluid and one that is
// proven to be outside. The inside point is behind the first opening, by patch
// ID, that has a free path to such a point. An opening with a CAD face nearer
// than one surface cell behind it is an error, also when another opening is free,
// because the mesher cannot fill that gap. cellM is the edge of a surface cell in
// metres.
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
	inside, err := findInsideOrCustom(s, snap, surface, cellM)
	if err != nil {
		return Seeds{}, err
	}
	outside, err := findOutside(snap, surface, math.Ldexp(cellM, s.Mesh.SurfaceLevel))
	if err != nil {
		return Seeds{}, err
	}
	return Seeds{Inside: inside, Outside: outside}, nil
}

func findInsideOrCustom(s study.Study, snap Snapshot, surface Surface, cellM float64) (Point, error) {
	if s.InsidePointM == nil {
		return findInside(s, snap, surface, cellM)
	}
	point := Point(*s.InsidePointM)
	if err := CheckInsidePoint(s, snap, surface, cellM, point); err != nil {
		return Point{}, err
	}
	return point, nil
}

// insideSearch has the facts that prove an inside point.
type insideSearch struct {
	faces   []Face
	surface Surface
	cellM   float64
	winding float64
	isBody  bool // the body is the fluid, so loop 0 is the face itself
}

func findInside(s study.Study, snap Snapshot, surface Surface, cellM float64) (Point, error) {
	winding, known := insideWinding[s.Domain]
	if !known {
		return Point{}, fmt.Errorf("the domain is %q, expected %s or %s", s.Domain, study.DomainInternal, study.DomainFluidBody)
	}
	if len(s.Openings) == 0 {
		return Point{}, errors.New("the study has no opening, expected at least 1 to find the fluid behind it")
	}
	paths, err := inwardPaths(s.Openings, surface, pathMargin*cellM)
	if err != nil {
		return Point{}, err
	}
	search := insideSearch{snap.Faces, surface, cellM, winding, s.Domain == study.DomainFluidBody}
	if err := search.checkNotBlocked(paths); err != nil {
		return Point{}, err
	}
	return search.firstInside(paths)
}

// inwardPath goes from a point on a lid into the domain, along the normal.
type inwardPath struct {
	opening               study.Opening
	start, inward         Point
	marginM, lidDiameterM float64
}

// inwardPaths gives one path for each opening, in the order of the patch IDs.
func inwardPaths(openings []study.Opening, surface Surface, marginM float64) ([]inwardPath, error) {
	openings = slices.Clone(openings)
	slices.SortFunc(openings, func(a, b study.Opening) int { return cmp.Compare(a.Patch, b.Patch) })
	paths := make([]inwardPath, len(openings))
	for i, o := range openings {
		lid := surface.Regions[slices.IndexFunc(surface.Regions, func(r Region) bool { return r.Patch == o.Patch })]
		p := inwardPath{opening: o, marginM: marginM, lidDiameterM: HydraulicDiameter(lid.face())}
		if !(p.lidDiameterM > 0) {
			return nil, fmt.Errorf("opening %s has the hydraulic diameter %g m, expected a lid with a rim and an area", p.name(), p.lidDiameterM)
		}
		p.start, p.inward = lid.startPoint(marginM)
		paths[i] = p
	}
	return paths, nil
}

func (p inwardPath) name() string {
	return fmt.Sprintf("%s (face %q, loop %d)", p.opening.Patch, p.opening.FaceKey, p.opening.Loop)
}

func (p inwardPath) at(depthM float64) Point { return p.start.plus(p.inward.times(depthM)) }

// origin is where a test of the path starts. For other surfaces it is before the
// lid, so that the test also finds a surface that is on the lid. For the lid
// itself it is behind the lid.
func (p inwardPath) origin(isOwnLid bool) Point {
	if isOwnLid {
		return p.at(p.marginM)
	}
	return p.at(-p.marginM)
}

// checkNotBlocked names all openings that have a CAD face nearer than one cell
// behind them.
func (s insideSearch) checkNotBlocked(paths []inwardPath) error {
	var blocked []string
	for _, p := range paths {
		if key, gap := s.nearestBehind(p); gap < s.cellM {
			blocked = append(blocked, fmt.Sprintf("opening %s is blocked: the face %q is %.3g m behind it", p.name(), key, gap))
		}
	}
	if len(blocked) == 0 {
		return nil
	}
	return fmt.Errorf("%s, expected at least one cell of %.3g m", strings.Join(blocked, "; "), s.cellM)
}

// nearestBehind gives the first CAD face on the first cell of the path.
func (s insideSearch) nearestBehind(p inwardPath) (key string, gapM float64) {
	gapM = math.Inf(1)
	for _, f := range s.faces {
		isOwnLid := s.isBody && p.opening.Loop == 0 && f.Key == p.opening.FaceKey
		depth, found := firstTouch(f.corners(), p.origin(isOwnLid), p.at(s.cellM))
		if gap := max(depth-p.marginM, 0); found && gap < gapM {
			key, gapM = f.Key, gap
		}
	}
	return key, gapM
}

func (s insideSearch) firstInside(paths []inwardPath) (Point, error) {
	refusals := make([]string, len(paths))
	for i, path := range paths {
		p, err := s.pointOn(path)
		if err == nil {
			return p, nil
		}
		refusals[i] = fmt.Sprintf("%s: %v", path.name(), err)
	}
	return Point{}, fmt.Errorf("no inside point found, expected one behind at least 1 opening: %s", strings.Join(refusals, "; "))
}

// pointOn gives the first valid point near the path.
func (s insideSearch) pointOn(path inwardPath) (Point, error) {
	refusals := make([]string, len(seedDepths))
	for i, part := range seedDepths {
		depth := part * path.lidDiameterM
		p := path.at(depth).plus(seedOffset.times(s.cellM))
		err := s.check(p, path)
		if err == nil {
			return p, nil
		}
		refusals[i] = fmt.Sprintf("at %.3g m %v", depth, err)
	}
	return Point{}, errors.New(strings.Join(refusals, ", "))
}

// check proves that p is in the fluid behind the lid of the path. The other lids
// also stop the path, because the space behind them is not in the domain.
func (s insideSearch) check(p Point, path inwardPath) error {
	for _, r := range s.surface.Regions {
		if _, found := firstTouch(r.Triangles, path.origin(r.Patch == path.opening.Patch), p); found {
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

// startPoint gives the point of the lid at its center, and the direction into the
// domain. The center of an annular or C-shaped lid is not on the lid, or it is on
// the rim, where the wall begins. The start is then in the largest triangle, and
// in the first of equal ones.
func (r Region) startPoint(marginM float64) (start, inward Point) {
	center, outward := r.centerAndNormal()
	inward = outward.times(-1)
	top := center.plus(outward.times(r.reach(center)))
	if depth, found := firstTouch(r.Triangles, top, center.plus(inward.times(r.reach(center)))); found {
		start = top.plus(inward.times(depth))
		if r.rimDistance(start) > marginM {
			return start, inward
		}
	}
	largest := slices.MaxFunc(r.Triangles, func(a, b [3]Point) int {
		return cmp.Compare(triangleNormal(a).length(), triangleNormal(b).length())
	})
	return largest[0].plus(largest[1]).plus(largest[2]).times(1.0 / 3), inward
}

// reach is the distance to the farthest corner.
func (r Region) reach(from Point) float64 {
	farthest := 0.0
	for _, t := range r.Triangles {
		farthest = max(farthest, t[0].minus(from).length(), t[1].minus(from).length(), t[2].minus(from).length())
	}
	return farthest
}

// rimDistance is the distance to the nearest edge that only one triangle uses.
func (r Region) rimDistance(p Point) float64 {
	lid := r.face()
	rim, err := boundaryEdges(lid)
	if err != nil {
		return 0
	}
	nearest := math.Inf(1)
	for _, e := range rim {
		from := lid.Vertices[e.from]
		nearest = min(nearest, edgeDistance(p.minus(from), lid.Vertices[e.to].minus(from)))
	}
	return nearest
}

// face joins the triangles to one face again. The functions for a face find
// common edges by equal coordinates.
func (r Region) face() Face {
	var f Face
	for i, t := range r.Triangles {
		f.Vertices = append(f.Vertices, t[:]...)
		f.Triangles = append(f.Triangles, [3]int{3 * i, 3*i + 1, 3*i + 2})
	}
	return f
}

func (r Region) distance(p Point) float64 {
	nearest := math.Inf(1)
	for _, t := range r.Triangles {
		nearest = min(nearest, triangleDistance(p, t))
	}
	return nearest
}
