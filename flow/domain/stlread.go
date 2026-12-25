// SPDX-License-Identifier: GPL-3.0-or-later

package domain

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"oblikovati.org/flow/flow/study"
)

// ReadSTL reads the regions of a file from WriteSTL. It is not for other STL files:
// each solid must have a name, and each line must have the form that WriteSTL gives it.
//
//	regions, err := domain.ReadSTL(file)
func ReadSTL(r io.Reader) ([]Region, error) {
	in := &stlLines{scanner: bufio.NewScanner(r)}
	regions, err := in.regions()
	if err := in.scanner.Err(); err != nil { // the cause of each other error
		return nil, fmt.Errorf("read the surface after line %d: %w", in.number, err)
	}
	if err != nil {
		return nil, err
	}
	return regions, nil
}

// stlLines is the place in the file.
type stlLines struct {
	scanner *bufio.Scanner
	number  int
	words   []string // of the last line, and none after the end of the file
}

// next is false after the last line.
func (in *stlLines) next() bool {
	in.words = nil
	if !in.scanner.Scan() {
		return false
	}
	in.number++
	in.words = strings.Fields(in.scanner.Text())
	return true
}

func (in *stlLines) fault(want string) error {
	return fmt.Errorf("line %d of the surface: got %q, expected %s", in.number, strings.Join(in.words, " "), want)
}

func (in *stlLines) expect(want string) error {
	if in.next(); !slices.Equal(in.words, strings.Fields(want)) {
		return in.fault(want)
	}
	return nil
}

func (in *stlLines) regions() ([]Region, error) {
	var regions []Region
	for in.next() {
		if len(in.words) != 2 || in.words[0] != "solid" {
			return nil, in.fault("solid <patch>")
		}
		region, err := in.region(in.words[1])
		if err != nil {
			return nil, err
		}
		regions = append(regions, region)
	}
	if len(regions) == 0 {
		return nil, errors.New("the surface has 0 solids, expected one or more")
	}
	return regions, nil
}

func (in *stlLines) region(name string) (Region, error) {
	region := Region{Patch: study.PatchID(name)}
	for in.next() && len(in.words) > 0 && in.words[0] == "facet" {
		triangle, err := in.triangle()
		if err != nil {
			return Region{}, err
		}
		region.Triangles = append(region.Triangles, triangle)
	}
	if !slices.Equal(in.words, []string{"endsolid", name}) {
		return Region{}, in.fault("facet or endsolid " + name)
	}
	region.AreaM2 = Area(region.face())
	return region, nil
}

// triangle starts after the line with the normal.
func (in *stlLines) triangle() (triangle [3]Point, err error) {
	if err := in.expect("outer loop"); err != nil {
		return triangle, err
	}
	for i := range triangle {
		if triangle[i], err = in.vertex(); err != nil {
			return triangle, err
		}
	}
	if err := in.expect("endloop"); err != nil {
		return triangle, err
	}
	return triangle, in.expect("endfacet")
}

func (in *stlLines) vertex() (Point, error) {
	const want = "vertex and 3 finite numbers"
	var p Point
	if in.next(); len(in.words) != 1+len(p) || in.words[0] != "vertex" {
		return p, in.fault(want)
	}
	for axis, word := range in.words[1:] {
		value, err := strconv.ParseFloat(word, 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			return p, in.fault(want)
		}
		p[axis] = value
	}
	return p, nil
}
