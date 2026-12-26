// SPDX-License-Identifier: GPL-3.0-or-later

package vtp

// polygonEdges returns each unique undirected edge of polygons once, ordered by
// first occurrence with its smaller point index first.
func polygonEdges(polygons [][]int) [][2]int {
	if len(polygons) == 0 {
		return nil
	}
	seen := make(map[[2]int]bool, len(polygons)*2)
	var edges [][2]int
	for _, poly := range polygons {
		edges = appendPolygonEdges(edges, seen, poly)
	}
	return edges
}

func appendPolygonEdges(edges [][2]int, seen map[[2]int]bool, poly []int) [][2]int {
	for i := range poly {
		a, b := poly[i], poly[(i+1)%len(poly)]
		if a == b {
			continue
		}
		edge := [2]int{min(a, b), max(a, b)}
		if !seen[edge] {
			seen[edge] = true
			edges = append(edges, edge)
		}
	}
	return edges
}

func appendShiftedEdges(dst, src [][2]int, shift int) [][2]int {
	for _, e := range src {
		dst = append(dst, [2]int{e[0] + shift, e[1] + shift})
	}
	return dst
}

func appendShiftedLines(dst, src [][]int, shift int) [][]int {
	for _, line := range src {
		moved := make([]int, len(line))
		for i, index := range line {
			moved[i] = index + shift
		}
		dst = append(dst, moved)
	}
	return dst
}
