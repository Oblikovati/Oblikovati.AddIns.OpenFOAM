// SPDX-License-Identifier: GPL-3.0-or-later

package vtp_test

import (
	"reflect"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/vtp"
)

func TestEdgesOfAPolygonAreThereOneTime(t *testing.T) {
	// Two adjacent squares sharing edge (1, 2): 7 unique edges and no triangulation diagonal.
	text := onePiece("NumberOfPoints='6' NumberOfPolys='2'",
		points("0 0 0 1 0 0 1 1 0 0 1 0 2 0 0 2 1 0")+
			cells("Polys", "4 8", "0 1 2 3 1 4 5 2"))
	poly := read(t, text)
	want := [][2]int{{0, 1}, {1, 2}, {2, 3}, {0, 3}, {1, 4}, {4, 5}, {2, 5}}
	if !reflect.DeepEqual(poly.Edges, want) {
		t.Fatalf("got edges %v, want %v", poly.Edges, want)
	}
	// Multi-piece files shift edge point indices when joining pieces.
	piece := "<Piece NumberOfPoints='4' NumberOfPolys='1'>" +
		points(squarePoints) + cells("Polys", "4", "0 1 2 3") + "</Piece>"
	two := read(t, "<VTKFile type='PolyData'><PolyData>"+piece+piece+"</PolyData></VTKFile>")
	wantTwo := [][2]int{{0, 1}, {1, 2}, {2, 3}, {0, 3}, {4, 5}, {5, 6}, {6, 7}, {4, 7}}
	if !reflect.DeepEqual(two.Edges, wantTwo) {
		t.Fatalf("two pieces: got edges %v, want %v", two.Edges, wantTwo)
	}
}

func TestReadVertsOnlyBadSet(t *testing.T) {
	text := onePiece("NumberOfPoints='2' NumberOfVerts='2'",
		points("0.05 0 0 0.06 0 0")+cells("Verts", "1 2", "0 1"))
	poly, err := vtp.Read(strings.NewReader(text))
	if err != nil {
		t.Fatalf("Read Verts-only file: %v", err)
	}
	if len(poly.Points) != 2 || len(poly.Triangles) != 0 || len(poly.Edges) != 0 {
		t.Fatalf("got %+v, want 2 points and no triangles or edges", poly)
	}
}
