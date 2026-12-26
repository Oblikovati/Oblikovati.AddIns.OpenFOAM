// SPDX-License-Identifier: GPL-3.0-or-later

// Package domain turns the facets of a CAD body into one surface with a named
// region for each CAD face and for each lid. The surface is closed only when the
// study has an opening for each hole through which fluid can pass. This package
// does not check that: the mesher finds a leak.
package domain

import (
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"slices"
)

// Point is a place in metres.
type Point [3]float64

// Face has the facets of one CAD face. Seen from outside the body, the corners
// of a triangle are counterclockwise.
type Face struct {
	Key       string
	Vertices  []Point
	Triangles [][3]int
	Axis      *Axis // of a cylinder or a cone, nil when it is not known
}

// Snapshot is the geometry of one CAD body at one time.
type Snapshot struct {
	BodyKey string
	Faces   []Face
}

// FromCentimetres makes a snapshot from facets in centimetres, the unit of the
// host. It shares no memory with faces.
//
//	snap := domain.FromCentimetres("body-1", hostFaces)
func FromCentimetres(bodyKey string, faces []Face) Snapshot {
	snap := Snapshot{BodyKey: bodyKey, Faces: make([]Face, len(faces))}
	for i, f := range faces {
		snap.Faces[i] = Face{Key: f.Key, Vertices: slices.Clone(f.Vertices), Triangles: slices.Clone(f.Triangles), Axis: f.Axis.fromCentimetres()}
		for j, v := range f.Vertices {
			snap.Faces[i].Vertices[j] = metres(v)
		}
	}
	return snap
}

func metres(centimetres Point) Point {
	return Point{centimetres[0] / 100, centimetres[1] / 100, centimetres[2] / 100}
}

// Fingerprint is the SHA-256 of the keys, vertices, and triangles in hex. The
// order of the faces has no effect, because the host does not promise one. The axes
// have no effect, because the mesh and the results come only from the facets.
//
//	stale := snap.Fingerprint() != report.Fingerprint
func (s Snapshot) Fingerprint() string {
	raw := appendText(nil, s.BodyKey)
	for _, f := range s.facesInKeyOrder() {
		raw = f.appendDigestInput(raw)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// facesInKeyOrder is the order for each output that contains all faces. An equal
// fingerprint then means equal files.
func (s Snapshot) facesInKeyOrder() []Face {
	faces := slices.Clone(s.Faces)
	slices.SortStableFunc(faces, func(a, b Face) int { return cmp.Compare(a.Key, b.Key) })
	return faces
}

// appendDigestInput writes each list after its length, so that two different
// faces cannot give equal bytes.
func (f Face) appendDigestInput(raw []byte) []byte {
	raw = appendText(raw, f.Key)
	raw = appendCount(raw, len(f.Vertices))
	for _, v := range f.Vertices {
		for _, c := range v {
			raw = binary.LittleEndian.AppendUint64(raw, math.Float64bits(positiveZero(c)))
		}
	}
	raw = appendCount(raw, len(f.Triangles))
	for _, t := range f.Triangles {
		raw = appendCount(appendCount(appendCount(raw, t[0]), t[1]), t[2])
	}
	return raw
}

func appendText(raw []byte, text string) []byte {
	return append(appendCount(raw, len(text)), text...)
}

func appendCount(raw []byte, n int) []byte {
	return binary.LittleEndian.AppendUint64(raw, uint64(n))
}

// positiveZero gives 0 for -0 and each other value unchanged. The two zeros are
// one place, but they have different bits and different text.
func positiveZero(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

// Area is the sum of the triangle areas of a face in m². It is 0 for facets that
// are not valid, as HydraulicDiameter is. BoundaryLoops gives the reason.
//
//	areaM2 := domain.Area(lid)
func Area(f Face) float64 {
	if f.check() != nil {
		return 0
	}
	sum := 0.0
	for _, t := range f.corners() {
		sum += triangleNormal(t).length() / 2
	}
	return sum
}

// PolygonArea is the area in m² of a closed polygon, in its mean plane.
//
//	areaM2 := domain.PolygonArea([]domain.Point{{0, 0, 0}, {1, 0, 0}, {1, 1, 0}, {0, 1, 0}}) // 1
func PolygonArea(corners []Point) float64 { return loopNormal(corners).length() / 2 }

// corners gives the triangles as points.
func (f Face) corners() [][3]Point {
	triangles := make([][3]Point, len(f.Triangles))
	for i, t := range f.Triangles {
		triangles[i] = [3]Point{f.Vertices[t[0]], f.Vertices[t[1]], f.Vertices[t[2]]}
	}
	return triangles
}

// check finds facets that the other functions cannot use.
func (f Face) check() error {
	if len(f.Triangles) == 0 {
		return errors.New("the face has no triangles, expected at least 1")
	}
	for i, v := range f.Vertices {
		if slices.ContainsFunc(v[:], func(c float64) bool { return math.IsNaN(c) || math.IsInf(c, 0) }) {
			return fmt.Errorf("vertex %d is %v, expected finite coordinates", i, v)
		}
	}
	for i, t := range f.Triangles {
		if min(t[0], t[1], t[2]) < 0 || max(t[0], t[1], t[2]) >= len(f.Vertices) {
			return fmt.Errorf("triangle %d is %v, expected vertex indices from 0 to %d", i, t, len(f.Vertices)-1)
		}
	}
	return nil
}

// triangleNormal has the length of two times the area.
func triangleNormal(t [3]Point) Point { return t[1].minus(t[0]).cross(t[2].minus(t[0])) }

func (p Point) plus(q Point) Point { return Point{p[0] + q[0], p[1] + q[1], p[2] + q[2]} }

func (p Point) minus(q Point) Point { return Point{p[0] - q[0], p[1] - q[1], p[2] - q[2]} }

func (p Point) times(k float64) Point {
	return Point{float64(p[0] * k), float64(p[1] * k), float64(p[2] * k)}
}

// The conversions in times, cross, and dot stop the compiler from joining a
// product and a sum to one operation. That operation has a different rounding,
// and only some processors have it.
func (p Point) cross(q Point) Point {
	return Point{
		float64(p[1]*q[2]) - float64(p[2]*q[1]),
		float64(p[2]*q[0]) - float64(p[0]*q[2]),
		float64(p[0]*q[1]) - float64(p[1]*q[0]),
	}
}

func (p Point) dot(q Point) float64 {
	return float64(p[0]*q[0]) + float64(p[1]*q[1]) + float64(p[2]*q[2])
}

// PlaneDistance is the distance of a point from a plane, on each side of it. The
// normal can have each length that is not 0.
//
//	metres := domain.PlaneDistance(corner, origin, domain.Point{1, 0, 0})
func PlaneDistance(p, origin, normal Point) float64 {
	return math.Abs(p.minus(origin).dot(normal.unit()))
}

func (p Point) length() float64 { return math.Sqrt(p.dot(p)) }

// unit has the length 1. A vector without a length stays zero.
func (p Point) unit() Point {
	length := p.length()
	if length == 0 {
		return Point{}
	}
	return Point{p[0] / length, p[1] / length, p[2] / length}
}
