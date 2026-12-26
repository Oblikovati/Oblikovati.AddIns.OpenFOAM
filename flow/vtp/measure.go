// SPDX-License-Identifier: GPL-3.0-or-later

package vtp

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// Field returns the field with the given name. The error names the fields
// that the file has.
//
//	pressure, err := poly.Field("p")
func (p PolyData) Field(name string) (Field, error) {
	i := slices.IndexFunc(p.Fields, func(f Field) bool { return f.Name == name })
	if i >= 0 {
		return p.Fields[i], nil
	}
	present := make([]string, len(p.Fields))
	for j, f := range p.Fields {
		present[j] = f.Name
	}
	return Field{}, fmt.Errorf("vtp: no field %q, expected one of the fields in the file: [%s]",
		name, strings.Join(present, ", "))
}

// AreaMean returns the mean of a scalar field over the triangles, weighted by
// area. A point field counts with the mean of the three corners, a cell field
// with its triangle value. A non-finite value gives a non-finite mean.
//
// The area of a triangle is the magnitude of its vector area. For a concave
// polygon, which Read divides as a fan, the sum of these magnitudes is larger
// than the polygon, so the mean is then only approximate.
//
//	mean, err := plane.AreaMean("p")
func (p PolyData) AreaMean(name string) (float64, error) {
	field, err := p.Field(name)
	if err != nil {
		return 0, err
	}
	if field.Components != 1 {
		return 0, fmt.Errorf("vtp: field %q has %d components, expected a scalar field", name, field.Components)
	}
	sum, total := 0.0, 0.0
	for i, triangle := range p.Triangles {
		area := p.area(triangle)
		sum += area * field.onTriangle(i, triangle)
		total += area
	}
	if total == 0 {
		return 0, fmt.Errorf("vtp: area 0 of %d triangles for field %q, expected a positive area", len(p.Triangles), name)
	}
	return sum / total, nil
}

// onTriangle gives the value of a scalar field on triangle number i.
func (f Field) onTriangle(i int, corners [3]int) float64 {
	if f.OnCells {
		return f.Values[i]
	}
	return (f.Values[corners[0]] + f.Values[corners[1]] + f.Values[corners[2]]) / 3
}

// Area returns the sum of the areas of all triangles, in the square of the unit of
// the points (m² for OpenFOAM). For a file with concave polygons it is too large, for
// the reason that AreaMean gives.
//
//	squareMetres := plane.Area()
func (p PolyData) Area() float64 {
	total := 0.0
	for _, triangle := range p.Triangles {
		total += p.area(triangle)
	}
	return total
}

// Magnitude returns the lengths of the vectors of a field as a scalar field with
// the name mag(<name>). For a scalar field these are the absolute values.
//
//	speed, err := plane.Magnitude("U")
func (p PolyData) Magnitude(name string) (Field, error) {
	field, err := p.Field(name)
	if err != nil {
		return Field{}, err
	}
	lengths := Field{Name: "mag(" + name + ")", Components: 1, OnCells: field.OnCells}
	for vector := range slices.Chunk(field.Values, field.Components) {
		length := 0.0
		for _, component := range vector {
			length = math.Hypot(length, component)
		}
		lengths.Values = append(lengths.Values, length)
	}
	return lengths, nil
}

func (p PolyData) area(t [3]int) float64 {
	a, b := difference(p.Points[t[1]], p.Points[t[0]]), difference(p.Points[t[2]], p.Points[t[0]])
	cross := [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
	return magnitude(cross) / 2
}

// LineLength returns the sum of the lengths of all lines, in the unit of the
// points (metres for OpenFOAM).
//
//	metres := tracks.LineLength()
func (p PolyData) LineLength() float64 {
	total := 0.0
	for _, length := range p.LineLengths() {
		total += length
	}
	return total
}

// LineLengths returns the length of each line in the order of Lines. A line with
// one point has the length 0.
//
//	longest := slices.Max(tracks.LineLengths())
func (p PolyData) LineLengths() []float64 {
	lengths := make([]float64, len(p.Lines))
	for i, line := range p.Lines {
		for j := 1; j < len(line); j++ {
			lengths[i] += magnitude(difference(p.Points[line[j]], p.Points[line[j-1]]))
		}
	}
	return lengths
}

func difference(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func magnitude(v [3]float64) float64 {
	return math.Hypot(math.Hypot(v[0], v[1]), v[2])
}
