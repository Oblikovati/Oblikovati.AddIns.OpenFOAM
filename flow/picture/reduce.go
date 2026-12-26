// SPDX-License-Identifier: GPL-3.0-or-later

package picture

import (
	"math"

	"oblikovati.org/flow/flow/vtp"
)

const (
	// A square cell of the grid keeps approximately 2 triangles of a surface that goes through
	// it. The first grid is finer than that, because a surface can go through it at an angle.
	trianglesPerCell = 2
	firstCell        = 0.7
	// cellGrowth is a compromise between the number of grids and the triangles that are lost.
	cellGrowth = 1.1
	// smallestCell is a part of the size of the shape, for a shape without an area.
	smallestCell = 1e-3
)

// Reduce gives a surface with at most budget triangles for the display. It puts a grid of cubes
// on the surface and makes one point of all points in a cube, at the mean of their places and
// with the mean of their values. A triangle that becomes a line or a point goes away. The result
// has no fields. A surface in the budget stays as it is. Equal surfaces give equal results.
//
//	less, means := picture.Reduce(walls, pressures, picture.Budget)
func Reduce(p vtp.PolyData, values []float64, budget int) (vtp.PolyData, []float64) {
	if len(p.Triangles) <= budget {
		return p, values
	}
	less, numbers := reduceGeometry(p, budget)
	if len(less.Points) == 0 {
		return vtp.PolyData{}, nil
	}
	return less, averageByCube(values, numbers, len(less.Points))
}

func reduceGeometry(p vtp.PolyData, budget int) (vtp.PolyData, []int) {
	low, size := bounds(p.Points)
	if budget < 1 || size == 0 {
		return vtp.PolyData{}, nil
	}
	cell := max(firstCell*math.Sqrt(trianglesPerCell*p.Area()/float64(budget)), smallestCell*size)
	for ; ; cell *= cellGrowth {
		if less, numbers := mergedGeometry(p, grid{low, cell}); len(less.Triangles) <= budget {
			return less, numbers
		}
	}
}

// bounds gives the lowest corner of the points and their largest extent along an axis.
func bounds(points [][3]float64) (low [3]float64, size float64) {
	low = points[0]
	high := low
	for _, p := range points {
		for axis, v := range p {
			low[axis], high[axis] = min(low[axis], v), max(high[axis], v)
		}
	}
	return low, max(high[0]-low[0], high[1]-low[1], high[2]-low[2])
}

type grid struct {
	low  [3]float64
	cell float64
}

func (g grid) cube(p [3]float64) (place [3]int) {
	for axis, v := range p {
		place[axis] = int((v - g.low[axis]) / g.cell)
	}
	return place
}

// cubes are the parts of a grid that have points in them, in the order of their first point. The
// result thus does not depend on the order of a map.
type cubes struct {
	numbers map[[3]int]int
	places  [][3]float64 // the means of the points
	members []float64
}

func (c *cubes) number(place [3]int) int {
	number, known := c.numbers[place]
	if !known {
		number = len(c.numbers)
		c.numbers[place] = number
		c.places, c.members = append(c.places, [3]float64{}), append(c.members, 0)
	}
	return number
}

// addPoint changes the mean coordinates of a cube to include one more point.
func (c *cubes) addPoint(number int, point [3]float64) {
	c.members[number]++
	for axis, v := range point {
		c.places[number][axis] += (v - c.places[number][axis]) / c.members[number]
	}
}

func mergedGeometry(p vtp.PolyData, g grid) (vtp.PolyData, []int) {
	found := cubes{numbers: map[[3]int]int{}}
	numbers := make([]int, len(p.Points))
	for i, point := range p.Points {
		numbers[i] = found.number(g.cube(point))
		found.addPoint(numbers[i], point)
	}
	return vtp.PolyData{Points: found.places, Triangles: betweenCubes(p.Triangles, numbers)}, numbers
}

func averageByCube(values []float64, pointCube []int, count int) []float64 {
	means, members := make([]float64, count), make([]float64, count)
	for i, v := range values {
		c := pointCube[i]
		members[c]++
		means[c] += (v - means[c]) / members[c]
	}
	return means
}

// betweenCubes has the triangles whose corners are in three different cubes.
func betweenCubes(triangles [][3]int, numbers []int) [][3]int {
	var kept [][3]int
	for _, t := range triangles {
		a, b, c := numbers[t[0]], numbers[t[1]], numbers[t[2]]
		if a != b && b != c && c != a {
			kept = append(kept, [3]int{a, b, c})
		}
	}
	return kept
}
