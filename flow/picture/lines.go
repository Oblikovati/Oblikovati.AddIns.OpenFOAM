// SPDX-License-Identifier: GPL-3.0-or-later

package picture

import "oblikovati.org/flow/flow/vtp"

// ReduceLines returns polylines with at most budget total segments while keeping both ends
// of every kept line. When budget is smaller than the number of non-empty lines, it drops
// whole lines evenly so each kept line still keeps both ends. The result is deterministic
// and has no fields. Lines already within budget are returned unchanged.
//
//	less, vals := picture.ReduceLines(tracks, speeds, picture.Budget)
func ReduceLines(p vtp.PolyData, values []float64, budget int) (vtp.PolyData, []float64) {
	if lineSegments(p.Lines) <= budget {
		return p, values
	}
	if budget < 1 {
		return vtp.PolyData{}, nil
	}
	lines := nonEmptyLines(p.Lines)
	if len(lines) == 0 {
		return vtp.PolyData{}, nil
	}
	if budget < len(lines) {
		return dropLinesEvenly(p.Points, values, lines, budget)
	}
	return reduceEachLine(p.Points, values, lines, budget)
}

func nonEmptyLines(lines [][]int) [][]int {
	var kept [][]int
	for _, line := range lines {
		if len(line) >= 2 {
			kept = append(kept, line)
		}
	}
	return kept
}

func dropLinesEvenly(points [][3]float64, values []float64, lines [][]int, budget int) (vtp.PolyData, []float64) {
	out := newLineBuilder(budget)
	for k := range budget {
		line := lines[k*len(lines)/budget]
		out.addLine(points, values, []int{line[0], line[len(line)-1]})
	}
	return out.build()
}

func reduceEachLine(points [][3]float64, values []float64, lines [][]int, budget int) (vtp.PolyData, []float64) {
	alloc := allocateSegments(lines, budget)
	out := newLineBuilder(len(lines))
	for i, line := range lines {
		out.addLine(points, values, samplePolyline(line, alloc[i]))
	}
	return out.build()
}

// allocateSegments gives every line at least 1 segment and distributes the rest in
// proportion to each line's remaining segments so sum(alloc) == budget.
func allocateSegments(lines [][]int, budget int) []int {
	alloc := make([]int, len(lines))
	extra, pool := budget-len(lines), 0
	for i, line := range lines {
		alloc[i] = 1
		pool += len(line) - 2
	}
	used := len(lines)
	for i, line := range lines {
		if pool > 0 {
			add := min(len(line)-2, int(int64(extra)*int64(len(line)-2)/int64(pool)))
			alloc[i], used = alloc[i]+add, used+add
		}
	}
	for i := 0; used < budget && i < len(lines); i++ {
		if alloc[i] < len(lines[i])-1 {
			alloc[i], used = alloc[i]+1, used+1
		}
	}
	return alloc
}

func samplePolyline(line []int, segs int) []int {
	if len(line)-1 <= segs {
		return line
	}
	last := len(line) - 1
	kept := make([]int, segs+1)
	kept[0], kept[segs] = line[0], line[last]
	for j := 1; j < segs; j++ {
		kept[j] = line[j*last/segs]
	}
	return kept
}

type lineBuilder struct {
	remap  map[int]int
	points [][3]float64
	values []float64
	lines  [][]int
}

func newLineBuilder(lineCount int) *lineBuilder {
	return &lineBuilder{remap: map[int]int{}, lines: make([][]int, 0, lineCount)}
}

func (b *lineBuilder) addLine(points [][3]float64, values []float64, indices []int) {
	line := make([]int, len(indices))
	for i, old := range indices {
		idx, seen := b.remap[old]
		if !seen {
			idx = len(b.points)
			b.remap[old] = idx
			b.points = append(b.points, points[old])
			b.values = append(b.values, values[old])
		}
		line[i] = idx
	}
	b.lines = append(b.lines, line)
}

func (b *lineBuilder) build() (vtp.PolyData, []float64) {
	return vtp.PolyData{Points: b.points, Lines: b.lines}, b.values
}
