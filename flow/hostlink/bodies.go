// SPDX-License-Identifier: GPL-3.0-or-later

package hostlink

import (
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"strings"

	"oblikovati.org/api/wire"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/study"
)

const (
	// facetError is the largest distance of a facet from the CAD surface, as a part of the
	// size of the body or of the smallest opening.
	facetError          = 0.0005
	centimetresPerMetre = 100
	surfaceBody         = "surface" // the kind of a body without a volume
	facePrefix          = "face:"
)

// Body is one solid of the active part. Most methods of the host count all bodies. The
// method for the geometry of a face does not count the surface bodies, and it needs the
// GeometryIndex.
type Body struct {
	Key, Name     string
	Index         int
	GeometryIndex int
	FaceKeys      []string // in the order of the facets
}

// FaceKey gives the key of a face from a selection of the window, "face:<hex>", or from
// a pick, "<hex>". It is false for each other object, for example an edge.
//
//	key, ok := hostlink.FaceKey("face:0a1b2c") // "0a1b2c", true
func FaceKey(reference string) (string, bool) {
	key := strings.TrimPrefix(reference, facePrefix)
	if raw, err := hex.DecodeString(key); err != nil || len(raw) == 0 {
		return "", false
	}
	return key, true
}

// FaceReference is the form of a face key in a selection and in a highlight set.
//
//	reference := hostlink.FaceReference("0a1b2c") // "face:0a1b2c"
func FaceReference(key string) string { return facePrefix + key }

// SolidBodies gives the solids of the active part in the order of the host.
//
//	bodies, err := link.SolidBodies()
func (l Link) SolidBodies() ([]Body, error) {
	listed, err := l.host.Body().List()
	if err != nil {
		return nil, fmt.Errorf("list the bodies: %w", err)
	}
	var solids []Body
	geometryIndex := 0
	for _, b := range listed.Bodies {
		if b.Solid {
			solids = append(solids, Body{Key: b.Key, Name: b.Name, Index: b.Index, GeometryIndex: geometryIndex, FaceKeys: b.FaceKeys})
		}
		if b.Kind != surfaceBody {
			geometryIndex++
		}
	}
	return solids, nil
}

func (l Link) solidBody(key string) (Body, error) {
	solids, err := l.SolidBodies()
	if err != nil {
		return Body{}, err
	}
	i := slices.IndexFunc(solids, func(b Body) bool { return b.Key == key })
	if i < 0 {
		return Body{}, fmt.Errorf("the part has no solid with the key %q, expected one of its %d solids", key, len(solids))
	}
	return solids[i], nil
}

// ReadFacets gives the facets of a body with the axes of its cylinders and cones, in
// metres. The tolerance is the largest distance from the CAD surface in centimetres.
//
//	snap, err := link.ReadFacets(body, 0.01)
func (l Link) ReadFacets(b Body, toleranceCM float64) (domain.Snapshot, error) {
	faces, err := l.facets(b, toleranceCM)
	if err != nil {
		return domain.Snapshot{}, err
	}
	return l.withAxes(b, faces, b.FaceKeys)
}

// ReadForStudy gives the facets that are fine enough for the smallest opening of a study.
// The size of an opening comes from a first reading with a tolerance for the full body. Only
// the walls that move get their axes.
// An opening that the part does not have now gives no size, and domain.Assemble names it
// later. The same part and study always give the same fingerprint.
//
//	snap, err := link.ReadForStudy(s, body.Key)
func (l Link) ReadForStudy(s study.Study, bodyKey string) (domain.Snapshot, error) {
	b, err := l.solidBody(bodyKey)
	if err != nil {
		return domain.Snapshot{}, err
	}
	faces, err := l.facesForStudy(s, b)
	if err != nil {
		return domain.Snapshot{}, err
	}
	return l.withAxes(b, faces, movingFaces(s))
}

// movingFaces gives the keys of the walls that move. Only the check of their direction needs
// an axis, and the live host needs a frame of its window for each one: 20 s for 300 faces.
func movingFaces(s study.Study) []string {
	var keys []string
	for _, f := range s.Faces {
		if slices.ContainsFunc(s.Conditions, func(c study.Condition) bool { return c.Kind == study.ConditionMovingWall && c.Patch == f.Patch }) {
			keys = append(keys, f.FaceKey)
		}
	}
	return keys
}

// ReadShape gives the snapshot of ReadForStudy without the axes, and with the same
// fingerprint. It is for the check after each change of the part.
//
//	snap, err := link.ReadShape(s, body)
func (l Link) ReadShape(s study.Study, b Body) (domain.Snapshot, error) {
	faces, err := l.facesForStudy(s, b)
	if err != nil {
		return domain.Snapshot{}, err
	}
	return domain.FromCentimetres(b.Key, faces), nil
}

// ReadFaceAxes returns the CAD axis in metres for each cylindrical or conical face among
// faceKeys on bodyKey. Faces without a round axis or not on the body are omitted.
//
//	axes, err := link.ReadFaceAxes("pipe", []string{"bore"})
func (l Link) ReadFaceAxes(bodyKey string, faceKeys []string) (map[string]domain.Axis, error) {
	if len(faceKeys) == 0 {
		return nil, nil
	}
	b, err := l.solidBody(bodyKey)
	if err != nil {
		return nil, err
	}
	axes := map[string]domain.Axis{}
	for _, key := range slices.Compact(slices.Sorted(slices.Values(faceKeys))) {
		if !slices.Contains(b.FaceKeys, key) {
			continue
		}
		if err := l.addFaceAxis(b, key, axes); err != nil {
			return nil, err
		}
	}
	return axes, nil
}

func (l Link) addFaceAxis(b Body, key string, axes map[string]domain.Axis) error {
	axis, err := l.axis(b, key)
	if err != nil {
		return fmt.Errorf("read the geometry of face %q of body %q: %w", key, b.Name, err)
	}
	if axis == nil {
		return nil
	}
	axes[key] = domain.Axis{
		Origin:    domain.Point{axis.Origin[0] / centimetresPerMetre, axis.Origin[1] / centimetresPerMetre, axis.Origin[2] / centimetresPerMetre},
		Direction: axis.Direction,
	}
	return nil
}

func (l Link) facesForStudy(s study.Study, b Body) ([]domain.Face, error) {
	diagonal, err := l.diagonalCM(b)
	if err != nil {
		return nil, err
	}
	faces, err := l.facets(b, facetError*diagonal)
	if err != nil {
		return nil, err
	}
	if diameterM := smallestOpening(s, domain.FromCentimetres(b.Key, faces)); diameterM > 0 {
		return l.facets(b, facetError*diameterM*centimetresPerMetre)
	}
	return faces, nil
}

// diagonalCM does not come from facets, so it does not depend on an earlier tolerance.
func (l Link) diagonalCM(b Body) (float64, error) {
	box, err := l.host.Body().RangeBox(wire.BodyRangeBoxArgs{BodyIndex: b.Index})
	if err != nil {
		return 0, fmt.Errorf("read the box of body %q: %w", b.Name, err)
	}
	low, lowOK := place(box.Min)
	high, highOK := place(box.Max)
	diagonal := math.Hypot(math.Hypot(high[0]-low[0], high[1]-low[1]), high[2]-low[2])
	if !lowOK || !highOK || !(diagonal > 0) {
		return 0, fmt.Errorf("the box of body %q is from %v to %v cm, expected two different corners with 3 coordinates", b.Name, box.Min, box.Max)
	}
	return diagonal, nil
}

// smallestOpening is the smallest hydraulic diameter in metres, or 0 when the snapshot has
// no opening of the study.
func smallestOpening(s study.Study, snap domain.Snapshot) float64 {
	smallest := 0.0
	for _, o := range s.Openings {
		if d := openingDiameter(snap, o, s.Domain); d > 0 && (smallest == 0 || d < smallest) {
			smallest = d
		}
	}
	return smallest
}

func openingDiameter(snap domain.Snapshot, o study.Opening, kind study.DomainKind) float64 {
	lid, err := domain.LidForOpening(snap, o, kind)
	if err != nil {
		return 0
	}
	return domain.HydraulicDiameter(lid)
}

// withAxes takes the faces in centimetres, and the keys of those that get an axis.
func (l Link) withAxes(b Body, faces []domain.Face, keys []string) (domain.Snapshot, error) {
	for i := range faces {
		if !slices.Contains(keys, faces[i].Key) {
			continue
		}
		axis, err := l.axis(b, faces[i].Key)
		if err != nil {
			return domain.Snapshot{}, fmt.Errorf("read the geometry of face %q of body %q: %w", faces[i].Key, b.Name, err)
		}
		faces[i].Axis = axis
	}
	return domain.FromCentimetres(b.Key, faces), nil
}

// axis is nil only for a face that is no cylinder and no cone. The host has an answer for
// each kind of surface, so an error is never a normal "no axis". Without the axis, the check
// of a moving wall would use the facets, which is less exact, and nobody would know.
func (l Link) axis(b Body, faceKey string) (*domain.Axis, error) {
	read, err := l.host.Body().FaceGeometry(wire.BodyFaceGeometryArgs{BodyIndex: b.GeometryIndex, BodyKey: b.Key, FaceKey: faceKey})
	if err != nil {
		return nil, err
	}
	surface := read.Surface
	if surface.Kind != "cylinder" && surface.Kind != "cone" {
		return nil, nil
	}
	origin, originOK := place(surface.Origin)
	direction, directionOK := place(surface.Axis)
	if !originOK || !directionOK {
		return nil, fmt.Errorf("the %s has the origin %v and the axis %v, expected 3 numbers for each", surface.Kind, surface.Origin, surface.Axis)
	}
	return &domain.Axis{Origin: origin, Direction: direction}, nil
}

func place(coordinates []float64) (domain.Point, bool) {
	if len(coordinates) != 3 {
		return domain.Point{}, false
	}
	return domain.Point(coordinates), true
}

// facets gives the faces of a body in centimetres, in the order of its keys. The host makes
// the facets of all faces in one call. Only then do neighbours have equal points on their
// common edge.
func (l Link) facets(b Body, toleranceCM float64) ([]domain.Face, error) {
	set, err := l.host.Body().CalculateFacets(wire.CalculateFacetsArgs{BodyIndex: b.Index, Tolerance: toleranceCM})
	if err != nil {
		return nil, fmt.Errorf("read the facets of body %q with the tolerance %g cm: %w", b.Name, toleranceCM, err)
	}
	faces, err := divideFacets(b.FaceKeys, set)
	if err != nil {
		return nil, fmt.Errorf("the facets of body %q: %w", b.Name, err)
	}
	return faces, nil
}

func checkFacetSizes(keys []string, set wire.FacetSetResult) error {
	if len(set.IndexCountPerFace) != len(keys) {
		return fmt.Errorf("the host gives %d counts for %d faces, expected one for each face", len(set.IndexCountPerFace), len(keys))
	}
	if len(set.VertexCoordinates)%3 != 0 {
		return fmt.Errorf("the host gives %d coordinates, expected 3 for each vertex", len(set.VertexCoordinates))
	}
	return nil
}

func divideFacets(keys []string, set wire.FacetSetResult) ([]domain.Face, error) {
	if err := checkFacetSizes(keys, set); err != nil {
		return nil, err
	}
	faces, rest := make([]domain.Face, len(keys)), set.VertexIndices
	for i, count := range set.IndexCountPerFace {
		if count < 0 || count%3 != 0 || count > len(rest) {
			return nil, fmt.Errorf("face %q has %d vertex indices of the last %d, expected 3 for each triangle", keys[i], count, len(rest))
		}
		face, err := weldedFace(keys[i], set.VertexCoordinates, rest[:count])
		if err != nil {
			return nil, err
		}
		faces[i], rest = face, rest[count:]
	}
	if len(rest) != 0 {
		return nil, fmt.Errorf("%d vertex indices are in no face, expected 0", len(rest))
	}
	return faces, nil
}

func cornerPoints(coordinates []float64, indices []int) ([]domain.Point, error) {
	corners := make([]domain.Point, len(indices))
	for i, vertex := range indices {
		if vertex < 0 || vertex >= len(coordinates)/3 {
			return nil, fmt.Errorf("vertex index %d, expected 0 to %d", vertex, len(coordinates)/3-1)
		}
		corners[i] = domain.Point(coordinates[3*vertex : 3*vertex+3])
	}
	return corners, nil
}

// weldedFace makes a face from 3 indices for each triangle. Equal points become one vertex.
// The host does not promise an order of the vertices or the triangles, and the fingerprint
// depends on both. They are thus sorted, and equal triangles give equal fingerprints.
func weldedFace(key string, coordinates []float64, indices []int) (domain.Face, error) {
	corners, err := cornerPoints(coordinates, indices)
	if err != nil {
		return domain.Face{}, fmt.Errorf("face %q: %w", key, err)
	}
	vertices := slices.Clone(corners)
	slices.SortFunc(vertices, comparePoints)
	vertices = slices.Compact(vertices)
	at := func(corner int) int {
		i, _ := slices.BinarySearchFunc(vertices, corners[corner], comparePoints)
		return i
	}
	triangles := make([][3]int, len(corners)/3)
	for i := range triangles {
		triangles[i] = lowestTurn([3]int{at(3 * i), at(3*i + 1), at(3*i + 2)})
	}
	slices.SortFunc(triangles, compareTriangles)
	return domain.Face{Key: key, Vertices: vertices, Triangles: triangles}, nil
}

// lowestTurn is the same triangle with a different first corner. The normal stays.
func lowestTurn(t [3]int) [3]int {
	return slices.MinFunc([][3]int{t, {t[1], t[2], t[0]}, {t[2], t[0], t[1]}}, compareTriangles)
}

func comparePoints(a, b domain.Point) int { return slices.Compare(a[:], b[:]) }

func compareTriangles(a, b [3]int) int { return slices.Compare(a[:], b[:]) }
