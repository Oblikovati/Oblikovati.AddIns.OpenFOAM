// SPDX-License-Identifier: GPL-3.0-or-later

package hosttest

import (
	"fmt"
	"math"
	"slices"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
)

const (
	solidBody           = "solid"
	surfaceBody         = "surface"
	centimetresPerMetre = 100
	// sameLength is the largest difference of two equal lengths, as a part of the size.
	sameLength = 1e-6
)

// deskBody has its faces in centimetres.
type deskBody struct {
	kind, key string
	faces     []domain.Face
}

func newBody(kind string, snap domain.Snapshot) deskBody {
	body := deskBody{kind: kind, key: snap.BodyKey, faces: make([]domain.Face, len(snap.Faces))}
	for i, f := range snap.Faces {
		body.faces[i] = domain.Face{Key: f.Key, Vertices: make([]domain.Point, len(f.Vertices)), Triangles: slices.Clone(f.Triangles)}
		for j, v := range f.Vertices {
			body.faces[i].Vertices[j] = centimetres(v)
		}
		if f.Axis != nil {
			body.faces[i].Axis = &domain.Axis{Origin: centimetres(f.Axis.Origin), Direction: f.Axis.Direction}
		}
	}
	return body
}

func centimetres(metres domain.Point) domain.Point {
	return domain.Point{metres[0] * centimetresPerMetre, metres[1] * centimetresPerMetre, metres[2] * centimetresPerMetre}
}

// ReplaceGeometry changes the solid of a part, as an edit of the user does. The snapshot is
// in metres. The host sends model.changed. It panics for an unknown document.
//
//	desk.ReplaceGeometry(id, flowtest.PipeSnapshot(0.012, 0.014, 0.100, 64))
func (d *Desk) ReplaceGeometry(document uint64, snap domain.Snapshot) {
	d.change(func() {
		part := d.mustOpen(document)
		i := slices.IndexFunc(part.bodies, func(b deskBody) bool { return b.kind == solidBody })
		part.bodies[i] = newBody(solidBody, snap)
		d.announceChange(part)
	})
}

// AddSolid puts one more solid after the bodies of a part.
//
//	desk.AddSolid(id, flowtest.FluidCylinder(0.010, 0.100, 16))
func (d *Desk) AddSolid(document uint64, snap domain.Snapshot) {
	d.change(func() {
		part := d.mustOpen(document)
		part.bodies = append(part.bodies, newBody(solidBody, snap))
		d.announceChange(part)
	})
}

// Recolor is a change of a part that keeps its geometry and all records of the add-ins.
//
//	desk.Recolor(id)
func (d *Desk) Recolor(document uint64) {
	d.change(func() { d.announceChange(d.mustOpen(document)) })
}

// AddSurfaceBody puts a body without a volume before the other bodies of a part. The host
// counts such a body in most methods, but not in body.faceGeometry.
//
//	desk.AddSurfaceBody(id, domain.Snapshot{BodyKey: "sheet", Faces: faces})
func (d *Desk) AddSurfaceBody(document uint64, snap domain.Snapshot) {
	d.change(func() {
		part := d.mustOpen(document)
		part.bodies = slices.Insert(part.bodies, 0, newBody(surfaceBody, snap))
		d.announceChange(part)
	})
}

// listBodies leaves out the edges, which no part of Flow reads.
func (d *Desk) listBodies(noArguments) (wire.BodyListResult, error) {
	part, err := d.activePart()
	if err != nil {
		return wire.BodyListResult{}, err
	}
	var listed []wire.BodyInfo
	for i, b := range part.bodies {
		name := "Srf"
		if b.kind == solidBody {
			name = "Solid"
		}
		listed = append(listed, wire.BodyInfo{
			Index: i, Name: fmt.Sprint(name, i+1), Key: b.key, Kind: b.kind, Solid: b.kind == solidBody,
			Visible: true, Shells: 1, Faces: len(b.faces), FaceKeys: b.faceKeys(),
		})
	}
	return wire.BodyListResult{Bodies: listed}, nil
}

func (b deskBody) faceKeys() []string {
	keys := make([]string, len(b.faces))
	for i, f := range b.faces {
		keys[i] = f.Key
	}
	return keys
}

// bodyAt counts all bodies.
func (d *Desk) bodyAt(index int) (deskBody, error) {
	part, err := d.activePart()
	if err != nil {
		return deskBody{}, err
	}
	if index < 0 {
		return deskBody{}, fmt.Errorf("bodyIndex: expected non-negative index, got %d", index)
	}
	if index >= len(part.bodies) {
		return deskBody{}, fmt.Errorf("bodyIndex: expected existing body index %d", index)
	}
	return part.bodies[index], nil
}

func (d *Desk) rangeBox(args wire.BodyRangeBoxArgs) (wire.BodyRangeBoxResult, error) {
	body, err := d.bodyAt(args.BodyIndex)
	if err != nil {
		return wire.BodyRangeBoxResult{}, err
	}
	var vertices []domain.Point
	for _, f := range body.faces {
		vertices = append(vertices, f.Vertices...)
	}
	if len(vertices) == 0 {
		return wire.BodyRangeBoxResult{}, fmt.Errorf("body %q has no vertices, expected a snapshot with facets", body.key)
	}
	low, high := vertices[0], vertices[0]
	for _, v := range vertices {
		for axis := range v {
			low[axis], high[axis] = min(low[axis], v[axis]), max(high[axis], v[axis])
		}
	}
	return wire.BodyRangeBoxResult{Min: low[:], Max: high[:]}, nil
}

// calculateFacets always gives the facets of the snapshot, for each valid tolerance. As in
// the live host, two triangles share no vertex. The normals are left out.
func (d *Desk) calculateFacets(args wire.CalculateFacetsArgs) (wire.FacetSetResult, error) {
	body, err := d.bodyAt(args.BodyIndex)
	if err != nil {
		return wire.FacetSetResult{}, err
	}
	if !(args.Tolerance > 0) {
		return wire.FacetSetResult{}, fmt.Errorf("expected facet tolerance %g: expected a finite positive length", args.Tolerance)
	}
	var set wire.FacetSetResult
	for _, f := range body.faces {
		appendFacets(&set, f)
	}
	set.VertexCount, set.FacetCount = len(set.VertexIndices), len(set.VertexIndices)/3
	return set, nil
}

func appendFacets(set *wire.FacetSetResult, f domain.Face) {
	for _, t := range f.Triangles {
		for _, corner := range t {
			set.VertexIndices = append(set.VertexIndices, len(set.VertexIndices))
			set.VertexCoordinates = append(set.VertexCoordinates, f.Vertices[corner][:]...)
		}
	}
	set.IndexCountPerFace = append(set.IndexCountPerFace, 3*len(f.Triangles))
}

// faceGeometry does not count surface bodies, and it does not read the body key.
func (d *Desk) faceGeometry(args wire.BodyFaceGeometryArgs) (wire.BodyFaceGeometryResult, error) {
	part, err := d.activePart()
	if err != nil {
		return wire.BodyFaceGeometryResult{}, err
	}
	counted := slices.DeleteFunc(slices.Clone(part.bodies), func(b deskBody) bool { return b.kind == surfaceBody })
	if args.BodyIndex < 0 || args.BodyIndex >= len(counted) {
		return wire.BodyFaceGeometryResult{}, fmt.Errorf("body index %d: expected 0 <= index < %d", args.BodyIndex, len(counted))
	}
	faces := counted[args.BodyIndex].faces
	i := slices.IndexFunc(faces, func(f domain.Face) bool { return f.Key == args.FaceKey })
	if i < 0 {
		return wire.BodyFaceGeometryResult{}, fmt.Errorf("body_face_geometry: expected no face with key %q on body", args.FaceKey)
	}
	return wire.BodyFaceGeometryResult{Surface: surfaceOf(faces[i])}, nil
}

// surfaceOf gives the kind "bspline" to a curved face without an axis, because the snapshot
// does not tell more. A curved face with an axis is a cylinder when all vertices have one
// distance from the axis. The cone has no half angle.
func surfaceOf(f domain.Face) types.BrepSurfaceDef {
	if normal, flat := planeNormal(f); flat {
		return types.BrepSurfaceDef{Kind: "plane", Origin: f.Vertices[0][:], Normal: normal[:]}
	}
	if f.Axis == nil {
		return types.BrepSurfaceDef{Kind: "bspline"}
	}
	nearest, farthest := math.Inf(1), 0.0
	for _, v := range f.Vertices {
		radius := axisDistance(*f.Axis, v)
		nearest, farthest = min(nearest, radius), max(farthest, radius)
	}
	surface := types.BrepSurfaceDef{Kind: "cylinder", Origin: f.Axis.Origin[:], Axis: f.Axis.Direction[:], Radius: farthest}
	if farthest-nearest > sameLength*farthest {
		surface.Kind = "cone"
	}
	return surface
}

// planeNormal gives the normal with the length 1, and false when a vertex is not in the
// plane of the others.
func planeNormal(f domain.Face) (domain.Point, bool) {
	var sum domain.Point
	for _, t := range f.Triangles {
		a, b, c := f.Vertices[t[0]], f.Vertices[t[1]], f.Vertices[t[2]]
		for i := range sum {
			j, k := (i+1)%3, (i+2)%3
			sum[i] += (b[j]-a[j])*(c[k]-a[k]) - (b[k]-a[k])*(c[j]-a[j])
		}
	}
	size := math.Hypot(math.Hypot(sum[0], sum[1]), sum[2])
	if size == 0 {
		return domain.Point{}, false
	}
	normal := domain.Point{sum[0] / size, sum[1] / size, sum[2] / size}
	limit := sameLength * math.Sqrt(size)
	outside := func(v domain.Point) bool { return math.Abs(domain.PlaneDistance(v, f.Vertices[0], normal)) > limit }
	return normal, !slices.ContainsFunc(f.Vertices, outside)
}

func axisDistance(axis domain.Axis, p domain.Point) float64 {
	along, square, size := 0.0, 0.0, 0.0
	for i, direction := range axis.Direction {
		arm := p[i] - axis.Origin[i]
		along += arm * direction
		square += arm * arm
		size += direction * direction
	}
	return math.Sqrt(max(0, square-along*along/size))
}
