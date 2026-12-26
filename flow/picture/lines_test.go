// SPDX-License-Identifier: GPL-3.0-or-later

package picture_test

import (
	"reflect"
	"testing"

	"oblikovati.org/flow/flow/picture"
	"oblikovati.org/flow/flow/vtp"
)

func makeLines(counts ...int) (vtp.PolyData, []float64) {
	var shape vtp.PolyData
	var values []float64
	for lineIdx, n := range counts {
		line := make([]int, n)
		for j := range n {
			line[j] = len(shape.Points)
			shape.Points = append(shape.Points, [3]float64{float64(j), float64(lineIdx), 0})
			values = append(values, float64(lineIdx*100+j))
		}
		shape.Lines = append(shape.Lines, line)
	}
	return shape, values
}

func totalLineSegments(lines [][]int) int {
	total := 0
	for _, line := range lines {
		total += max(len(line)-1, 0)
	}
	return total
}

func expectSameEnds(t *testing.T, orig, reduced vtp.PolyData, origVals, redVals []float64, origIdx, gotIdx int) {
	t.Helper()
	o, g := orig.Lines[origIdx], reduced.Lines[gotIdx]
	if len(g) < 2 {
		t.Fatalf("line %d has %d points, want >= 2", gotIdx, len(g))
	}
	if reduced.Points[g[0]] != orig.Points[o[0]] || redVals[g[0]] != origVals[o[0]] {
		t.Errorf("line %d start changed: got %v (%g), want %v (%g)", gotIdx, reduced.Points[g[0]], redVals[g[0]], orig.Points[o[0]], origVals[o[0]])
	}
	lastO, lastG := o[len(o)-1], g[len(g)-1]
	if reduced.Points[lastG] != orig.Points[lastO] || redVals[lastG] != origVals[lastO] {
		t.Errorf("line %d end changed: got %v (%g), want %v (%g)", gotIdx, reduced.Points[lastG], redVals[lastG], orig.Points[lastO], origVals[lastO])
	}
}

func TestReducedLinesKeepTheirEnds(t *testing.T) {
	// 4 lines with 50, 20, 10, 5 points (49 + 19 + 9 + 4 = 81 segments).
	shape, values := makeLines(50, 20, 10, 5)

	same, sameVals := picture.ReduceLines(shape, values, 100)
	if !reflect.DeepEqual(same, shape) || !reflect.DeepEqual(sameVals, values) {
		t.Error("lines within budget were changed")
	}

	reduced, redVals := picture.ReduceLines(shape, values, 20)
	if segs := totalLineSegments(reduced.Lines); segs > 20 || segs < 4 || len(reduced.Lines) != len(shape.Lines) {
		t.Fatalf("got %d lines / %d segments for budget 20, want 4 lines and 4..20 segments", len(reduced.Lines), segs)
	}
	for i := range shape.Lines {
		expectSameEnds(t, shape, reduced, values, redVals, i, i)
	}
	again, againVals := picture.ReduceLines(shape, values, 20)
	if !reflect.DeepEqual(again, reduced) || !reflect.DeepEqual(againVals, redVals) {
		t.Error("ReduceLines is not deterministic")
	}
	checkTightLineBudget(t, shape, values)
}

func checkTightLineBudget(t *testing.T, shape vtp.PolyData, values []float64) {
	t.Helper()
	// budget < len(p.Lines): evenly drops whole lines, every kept line still keeps both ends.
	few, fewVals := picture.ReduceLines(shape, values, 2)
	if len(few.Lines) != 2 || totalLineSegments(few.Lines) != 2 {
		t.Fatalf("got %d lines and %d segments for budget 2, want 2 lines and 2 segments", len(few.Lines), totalLineSegments(few.Lines))
	}
	for k, origIdx := range []int{0, 2} {
		expectSameEnds(t, shape, few, values, fewVals, origIdx, k)
	}
	empty, emptyVals := picture.ReduceLines(shape, values, 0)
	if len(empty.Lines) != 0 || len(empty.Points) != 0 || len(emptyVals) != 0 {
		t.Errorf("got %+v (%v) for budget 0, want empty", empty, emptyVals)
	}
}
