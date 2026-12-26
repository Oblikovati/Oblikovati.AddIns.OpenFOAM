// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import (
	"bufio"
	"io"
	"strconv"
)

// WriteSTL writes the surface as ASCII STL in metres, with one solid for each
// region. Coordinates have all their digits, so equal vertices stay equal.
//
//	err := domain.WriteSTL(file, surface)
func WriteSTL(w io.Writer, s Surface) error {
	out := bufio.NewWriter(w) // keeps the first error for Flush
	for _, r := range s.Regions {
		writeLine(out, "solid "+string(r.Patch))
		for _, t := range r.Triangles {
			writeFacet(out, t)
		}
		writeLine(out, "endsolid "+string(r.Patch))
	}
	return out.Flush()
}

func writeFacet(out *bufio.Writer, t [3]Point) {
	writeLine(out, "facet normal"+pointText(triangleNormal(t).unit()))
	writeLine(out, "outer loop")
	for _, p := range t {
		writeLine(out, "vertex"+pointText(p))
	}
	writeLine(out, "endloop")
	writeLine(out, "endfacet")
}

// writeLine drops the error, because out reports it again in Flush.
func writeLine(out *bufio.Writer, text string) { _, _ = out.WriteString(text + "\n") }

// pointText gives each coordinate after a space, in the shortest exact form.
func pointText(p Point) string {
	var text []byte
	for _, c := range p {
		text = strconv.AppendFloat(append(text, ' '), positiveZero(c), 'g', -1, 64)
	}
	return string(text)
}

// WriteFeatureOBJ writes the boundary loops of all faces as OBJ lines in metres.
// Two faces share an edge, but it is written one time. snappyHexMesh makes a
// corner of each point with more than 2 edges, so a second copy of the edges
// would make a corner of each point on a smooth rim. The order of the faces in
// the snapshot has no effect.
//
//	err := domain.WriteFeatureOBJ(file, snap)
func WriteFeatureOBJ(w io.Writer, snap Snapshot) error {
	features := featureLines{out: bufio.NewWriter(w), numbers: map[Point]int{}, written: map[directedEdge]bool{}}
	for _, f := range snap.facesInKeyOrder() {
		loops, err := BoundaryLoops(f)
		if err != nil {
			return err
		}
		for _, loop := range loops {
			features.writeLoop(loopPoints(f, loop))
		}
	}
	return features.out.Flush()
}

// featureLines knows the points and edges that are in the file.
type featureLines struct {
	out     *bufio.Writer
	numbers map[Point]int
	written map[directedEdge]bool
}

func (l featureLines) writeLoop(points []Point) {
	ends := make([]int, len(points))
	for i, p := range points {
		ends[i] = l.number(p)
	}
	for i, from := range ends {
		l.writeEdge(directedEdge{from, ends[(i+1)%len(ends)]})
	}
}

// number gives the OBJ number of a point, and writes a point that is new.
func (l featureLines) number(p Point) int {
	if n, known := l.numbers[p]; known {
		return n
	}
	l.numbers[p] = len(l.numbers) + 1
	writeLine(l.out, "v"+pointText(p))
	return l.numbers[p]
}

func (l featureLines) writeEdge(e directedEdge) {
	if l.written[e] || l.written[e.reversed()] {
		return
	}
	l.written[e] = true
	writeLine(l.out, "l "+strconv.Itoa(e.from)+" "+strconv.Itoa(e.to))
}
