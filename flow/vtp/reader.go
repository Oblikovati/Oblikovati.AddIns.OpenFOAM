// SPDX-License-Identifier: GPL-3.0-or-later

// Package vtp reads the VTK XML PolyData files that the OpenFOAM function
// objects write: sampled surfaces, streamlines, and leak paths.
package vtp

import (
	"cmp"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
)

// Field is one value set of a file. Values holds Components numbers for each
// point, or for each triangle when OnCells is true. Non-finite values stay.
type Field struct {
	Name       string
	Components int
	Values     []float64
	OnCells    bool
}

// PolyData is the content of one file. Lengths have the unit of the file
// (metres for OpenFOAM). Indices in Triangles, Edges, and Lines refer to Points.
type PolyData struct {
	Points    [][3]float64
	Triangles [][3]int
	Edges     [][2]int
	Lines     [][]int
	Fields    []Field
}

type vtkFile struct {
	XMLName    xml.Name     `xml:"VTKFile"`
	Type       string       `xml:"type,attr"`
	ByteOrder  string       `xml:"byte_order,attr"`
	HeaderType string       `xml:"header_type,attr"`
	Compressor string       `xml:"compressor,attr"`
	Pieces     []vtkPiece   `xml:"PolyData>Piece"`
	Appended   *vtkAppended `xml:"AppendedData"`
}

type vtkAppended struct {
	Encoding string `xml:"encoding,attr"`
	Text     string `xml:",chardata"`
}

type vtkPiece struct {
	PointCount string    `xml:"NumberOfPoints,attr"`
	VertCount  string    `xml:"NumberOfVerts,attr"`
	LineCount  string    `xml:"NumberOfLines,attr"`
	StripCount string    `xml:"NumberOfStrips,attr"`
	PolyCount  string    `xml:"NumberOfPolys,attr"`
	Points     vtkArrays `xml:"Points"`
	Verts      vtkArrays `xml:"Verts"`
	Strips     vtkArrays `xml:"Strips"`
	Lines      vtkArrays `xml:"Lines"`
	Polys      vtkArrays `xml:"Polys"`
	PointData  vtkArrays `xml:"PointData"`
	CellData   vtkArrays `xml:"CellData"`
}

type vtkArrays struct {
	Arrays []vtkArray `xml:"DataArray"`
}

type vtkArray struct {
	Type       string `xml:"type,attr"`
	Name       string `xml:"Name,attr"`
	Components string `xml:"NumberOfComponents,attr"`
	Format     string `xml:"format,attr"`
	Offset     string `xml:"offset,attr"`
	Text       string `xml:",chardata"`
}

type pieceCounts struct{ points, verts, lines, strips, polys int }

// Read reads a PolyData file with ASCII, inline base64, or appended base64
// arrays. All pieces are joined. On an error the result is empty.
//
//	poly, err := vtp.Read(file)
func Read(r io.Reader) (PolyData, error) {
	var file vtkFile
	if err := xml.NewDecoder(r).Decode(&file); err != nil {
		return PolyData{}, fmt.Errorf("vtp: the file is not a complete VTKFile XML document: %w", err)
	}
	poly, err := assemble(file)
	if err != nil {
		return PolyData{}, fmt.Errorf("vtp: %w", err)
	}
	return poly, nil
}

func assemble(file vtkFile) (PolyData, error) {
	c, err := newCodec(file)
	if err != nil {
		return PolyData{}, err
	}
	var all PolyData
	for i, piece := range file.Pieces {
		part, err := c.piece(piece)
		if err == nil {
			err = all.join(part, i == 0)
		}
		if err != nil {
			return PolyData{}, fmt.Errorf("piece %d: %w", i, err)
		}
	}
	return all, nil
}

func checkFile(file vtkFile) error {
	if file.Type != "PolyData" {
		return fmt.Errorf("VTKFile type %q, expected PolyData", file.Type)
	}
	if file.Compressor != "" {
		return fmt.Errorf("compressor %q, expected a file without compression", file.Compressor)
	}
	if len(file.Pieces) == 0 {
		return fmt.Errorf("0 Piece elements, expected at least 1")
	}
	return nil
}

func parseCounts(p vtkPiece) (pieceCounts, error) {
	var n pieceCounts
	if p.PointCount == "" {
		return n, fmt.Errorf("the Piece has no NumberOfPoints, expected a count")
	}
	for _, c := range []struct {
		attribute, text string
		target          *int
	}{
		{"NumberOfPoints", p.PointCount, &n.points}, {"NumberOfVerts", p.VertCount, &n.verts},
		{"NumberOfLines", p.LineCount, &n.lines}, {"NumberOfStrips", p.StripCount, &n.strips},
		{"NumberOfPolys", p.PolyCount, &n.polys},
	} {
		if err := parseCount(c.attribute, c.text, c.target); err != nil {
			return n, err
		}
	}
	if n.strips > 0 {
		return n, fmt.Errorf("%d triangle strips, expected only lines and polygons", n.strips)
	}
	return n, nil
}

// parseCount reads one count attribute of a Piece; an absent one is 0.
func parseCount(attribute, text string, target *int) error {
	value, err := strconv.Atoi(cmp.Or(text, "0"))
	if err != nil || value < 0 {
		return fmt.Errorf("%s %q of the Piece, expected an integer of 0 or more", attribute, text)
	}
	*target = value
	return nil
}

func (c codec) piece(p vtkPiece) (PolyData, error) {
	n, err := parseCounts(p)
	if err != nil {
		return PolyData{}, err
	}
	if err := c.uncounted(p, n); err != nil {
		return PolyData{}, err
	}
	part, owners, err := c.geometry(p, n)
	if err != nil {
		return part, err
	}
	part.Fields, err = c.fields(p, n, owners)
	return part, err
}

// uncounted refuses values in an element whose count is 0 or absent, because
// the reader does not decode that element and would drop them.
func (c codec) uncounted(p vtkPiece, n pieceCounts) error {
	elements := []struct {
		attribute string
		count     int
		set       vtkArrays
	}{
		{"NumberOfPoints", n.points, p.Points}, {"NumberOfVerts", n.verts, p.Verts},
		{"NumberOfLines", n.lines, p.Lines}, {"NumberOfStrips", n.strips, p.Strips},
		{"NumberOfPolys", n.polys, p.Polys},
	}
	for _, e := range elements {
		if e.count > 0 {
			continue
		}
		if err := c.noValues(e.set); err != nil {
			return fmt.Errorf("%s is 0 or absent: %w", e.attribute, err)
		}
	}
	return nil
}

func (c codec) noValues(set vtkArrays) error {
	for _, a := range set.Arrays {
		// An empty inline element has not even a block header.
		if a.Format != "appended" && withoutSpace(a.Text) == "" {
			continue
		}
		values, err := c.numbers(a)
		if err != nil {
			return fmt.Errorf("array %s: %w", a.Name, err)
		}
		if len(values) > 0 {
			return fmt.Errorf("array %s has %d values, expected none", a.Name, len(values))
		}
	}
	return nil
}

// geometry reads the points and cells; owners gives the polygon of each triangle.
func (c codec) geometry(p vtkPiece, n pieceCounts) (part PolyData, owners []int, err error) {
	if part.Points, err = c.points(p.Points, n.points); err != nil {
		return part, nil, err
	}
	if n.verts > 0 && len(p.Verts.Arrays) > 0 {
		if _, err = c.cells(p.Verts, n.verts, n.points, 1); err != nil {
			return part, nil, fmt.Errorf("vertices: %w", err)
		}
	}
	if part.Lines, err = c.cells(p.Lines, n.lines, n.points, 0); err != nil {
		return part, nil, fmt.Errorf("lines: %w", err)
	}
	polygons, err := c.cells(p.Polys, n.polys, n.points, 3)
	if err != nil {
		return part, nil, fmt.Errorf("polygons: %w", err)
	}
	part.Triangles, owners = fan(polygons)
	part.Edges = polygonEdges(polygons)
	return part, owners, nil
}

func (c codec) points(set vtkArrays, count int) ([][3]float64, error) {
	if count == 0 {
		return nil, nil
	}
	if len(set.Arrays) != 1 || set.Arrays[0].Components != "3" {
		return nil, fmt.Errorf("the Points element has %d arrays, expected 1 with 3 components", len(set.Arrays))
	}
	values, err := c.tuples(set.Arrays[0], count, 3)
	if err != nil {
		return nil, err
	}
	points := make([][3]float64, count)
	for i, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("coordinate %v of point %d, expected a finite number", v, i/3)
		}
		points[i/3][i%3] = v
	}
	return points, nil
}

// cells reads the offsets and connectivity arrays of count cells. Each cell
// must have at least minSize points.
func (c codec) cells(set vtkArrays, count, points, minSize int) ([][]int, error) {
	if count == 0 {
		return nil, nil
	}
	offsets, err := c.integers(set, "offsets", count)
	if err != nil {
		return nil, err
	}
	connectivity, err := c.integers(set, "connectivity", offsets[count-1])
	if err != nil {
		return nil, err
	}
	for _, index := range connectivity {
		if index < 0 || index >= points {
			return nil, fmt.Errorf("point index %d, expected 0 to %d", index, points-1)
		}
	}
	return split(connectivity, offsets, minSize)
}

func split(connectivity, offsets []int, minSize int) ([][]int, error) {
	cells := make([][]int, len(offsets))
	start := 0
	for i, end := range offsets {
		if end < start || end > len(connectivity) {
			return nil, fmt.Errorf("offset %d of cell %d, expected %d to %d", end, i, start, len(connectivity))
		}
		if end-start < minSize {
			return nil, fmt.Errorf("cell %d has %d points, expected at least %d", i, end-start, minSize)
		}
		cells[i] = connectivity[start:end]
		start = end
	}
	return cells, nil
}

// integers reads the array of a cell set that has the given name.
func (c codec) integers(set vtkArrays, name string, count int) ([]int, error) {
	i := slices.IndexFunc(set.Arrays, func(a vtkArray) bool { return a.Name == name })
	if i < 0 {
		return nil, fmt.Errorf("no %s array, expected one DataArray with this name", name)
	}
	values, err := c.tuples(set.Arrays[i], count, 1)
	if err != nil {
		return nil, err
	}
	out := make([]int, len(values))
	for j, v := range values {
		if v != math.Trunc(v) || math.Abs(v) > math.MaxInt32 {
			return nil, fmt.Errorf("%s value %v, expected an integer", name, v)
		}
		out[j] = int(v)
	}
	return out, nil
}

// fan divides each polygon into triangles from its first point and records
// the polygon of each triangle. This is exact for planar convex polygons; a
// concave or warped polygon gives triangles that overlap or leave its surface.
func fan(polygons [][]int) (triangles [][3]int, owners []int) {
	for owner, polygon := range polygons {
		for i := 2; i < len(polygon); i++ {
			triangles = append(triangles, [3]int{polygon[0], polygon[i-1], polygon[i]})
			owners = append(owners, owner)
		}
	}
	return triangles, owners
}

func (c codec) fields(p vtkPiece, n pieceCounts, owners []int) ([]Field, error) {
	// VTK orders cell data as vertices, lines, polygons. OpenFOAM writes it
	// only for surfaces, so a mix has no place in PolyData and is refused.
	if len(p.CellData.Arrays) > 0 && n.verts+n.lines > 0 {
		return nil, fmt.Errorf("cell data with %d vertices and %d lines, expected polygons only", n.verts, n.lines)
	}
	fields, err := c.decodeFields(p.PointData, n.points)
	if err != nil {
		return nil, err
	}
	onCells, err := c.decodeFields(p.CellData, n.polys)
	if err != nil {
		return nil, err
	}
	for _, field := range onCells {
		fields = append(fields, field.onTriangles(owners))
	}
	return fields, uniqueNames(fields)
}

// decodeFields decodes each array of set as a field of count tuples.
func (c codec) decodeFields(set vtkArrays, count int) ([]Field, error) {
	var fields []Field
	for _, a := range set.Arrays {
		field, err := c.field(a, count)
		if err != nil {
			return nil, err
		}
		fields = append(fields, field)
	}
	return fields, nil
}

func (c codec) field(a vtkArray, count int) (Field, error) {
	components, err := strconv.Atoi(cmp.Or(a.Components, "1"))
	if err != nil || components < 1 {
		return Field{}, fmt.Errorf("NumberOfComponents %q of %s, expected 1 or more", a.Components, a.Name)
	}
	values, err := c.tuples(a, count, components)
	return Field{Name: a.Name, Components: components, Values: values}, err
}

func (f Field) onTriangles(owners []int) Field {
	values := make([]float64, 0, len(owners)*f.Components)
	for _, owner := range owners {
		values = append(values, f.Values[owner*f.Components:(owner+1)*f.Components]...)
	}
	f.Values, f.OnCells = values, true
	return f
}

func uniqueNames(fields []Field) error {
	seen := map[string]bool{}
	for _, f := range fields {
		if seen[f.Name] {
			return fmt.Errorf("field %q occurs two times, expected unique names", f.Name)
		}
		seen[f.Name] = true
	}
	return nil
}

// join appends a piece and shifts its point indices.
func (p *PolyData) join(part PolyData, first bool) error {
	if first {
		*p = part
		return nil
	}
	if err := p.joinFields(part.Fields); err != nil {
		return err
	}
	shift := len(p.Points)
	p.Points = append(p.Points, part.Points...)
	for _, t := range part.Triangles {
		p.Triangles = append(p.Triangles, [3]int{t[0] + shift, t[1] + shift, t[2] + shift})
	}
	p.Edges = appendShiftedEdges(p.Edges, part.Edges, shift)
	p.Lines = appendShiftedLines(p.Lines, part.Lines, shift)
	return nil
}

func (p *PolyData) joinFields(fields []Field) error {
	if len(fields) != len(p.Fields) {
		return fmt.Errorf("%d fields, expected the %d fields of the first piece", len(fields), len(p.Fields))
	}
	for _, f := range fields {
		i := slices.IndexFunc(p.Fields, func(have Field) bool {
			return have.Name == f.Name && have.Components == f.Components && have.OnCells == f.OnCells
		})
		if i < 0 {
			return fmt.Errorf("field %q does not agree with the first piece, expected equal name, components, and place", f.Name)
		}
		p.Fields[i].Values = append(p.Fields[i].Values, f.Values...)
	}
	return nil
}
