// SPDX-License-Identifier: GPL-3.0-or-later

package casegen_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/study"
)

// pipeBox is the box of a pipe with a length of 100 mm and an outer diameter of 14 mm.
var pipeBox = domain.Surface{Min: domain.Point{0, -0.007, -0.007}, Max: domain.Point{0.1, 0.007, 0.007}}

func TestSizeFollowsTheOpeningAndNotThePart(t *testing.T) {
	size, err := casegen.Size(study.New("S1", "Pipe"), pipeBox, 0.010)
	if err != nil {
		t.Fatal(err)
	}
	// 12 cells across 10 mm at surface level 1: the background cell is two times the surface cell.
	if math.Abs(size.SurfaceM-0.010/12) > 1e-15 || math.Abs(size.BackgroundM-0.010/6) > 1e-15 {
		t.Fatalf("got %+v", size)
	}
}

func TestQualityLimitsScaleWithTheCell(t *testing.T) {
	large := casegen.MinimumCellVolume(1e-3)
	small := casegen.MinimumCellVolume(1e-5)
	if ratio := large / small; math.Abs(ratio-1e6) > 1 {
		t.Fatalf("volume ratio %g for a length ratio of 100, want 1e6", ratio)
	}
	if small >= 1e-15 {
		t.Fatalf("limit %g is not below a cell of (10 um)^3", small)
	}
}

func TestFirstLayerFollowsFromTheLastLayer(t *testing.T) {
	for _, c := range []struct {
		layers int
		growth float64
		want   float64 // as a part of the surface cell
	}{
		{0, 1.2, 0},
		{1, 1.2, 0.5},
		{3, 1.2, 0.5 / 1.44},
		{3, 1, 0.5},
	} {
		s := study.New("S1", "Pipe")
		s.Mesh.Layers, s.Mesh.LayerGrowth = c.layers, c.growth
		size, err := casegen.Size(s, pipeBox, 0.012)
		if err != nil {
			t.Fatal(err)
		}
		if got := size.FirstLayerM / size.SurfaceM; math.Abs(got-c.want) > 1e-12 {
			t.Errorf("%d layers with growth %g: the first layer is %g surface cells, want %g", c.layers, c.growth, got, c.want)
		}
	}
}

func TestSizeRefusesMoreThanMaxCells(t *testing.T) {
	s := study.New("S1", "Pipe")
	size, err := casegen.Size(s, pipeBox, 0.010)
	if err != nil {
		t.Fatal(err)
	}
	s.Mesh.MaxCells = size.EstimatedCells
	if _, err := casegen.Size(s, pipeBox, 0.010); err != nil {
		t.Fatalf("a limit equal to the estimate gave %v", err)
	}
	s.Mesh.MaxCells--
	refused, err := casegen.Size(s, pipeBox, 0.010)
	if err == nil || refused != (casegen.Sizing{}) {
		t.Fatalf("got %+v and %v, want no sizing and an error", refused, err)
	}
	for _, want := range []int{size.EstimatedCells, s.Mesh.MaxCells} {
		if !strings.Contains(err.Error(), fmt.Sprint(want)) {
			t.Errorf("the error %q does not have the number %d", err, want)
		}
	}
}

func TestSizeRefusesWrongInput(t *testing.T) {
	endless := pipeBox
	endless.Max[0] = math.Inf(1)
	unknown := pipeBox
	unknown.Max[0] = math.NaN()
	for name, c := range map[string]struct {
		change   func(*study.MeshRequest)
		surface  domain.Surface
		openingM float64
		want     string
	}{
		"no opening":           {nil, pipeBox, 0, "smallest opening is 0 m"},
		"opening is NaN":       {nil, pipeBox, math.NaN(), "smallest opening is NaN m"},
		"opening is infinite":  {nil, pipeBox, math.Inf(1), "smallest opening is +Inf m"},
		"no cells across":      {func(m *study.MeshRequest) { m.CellsAcrossOpening = 0 }, pipeBox, 0.01, "cellsAcrossOpening is 0"},
		"level too high":       {func(m *study.MeshRequest) { m.SurfaceLevel = 7 }, pipeBox, 0.01, "surfaceLevel is 7"},
		"box without an end":   {nil, endless, 0.01, "+Inf cells"},
		"box without a number": {nil, unknown, 0.01, "NaN cells"},
		"opening of an atom":   {nil, pipeBox, 1e-10, "cells"},
	} {
		s := study.New("S1", "Pipe")
		if c.change != nil {
			c.change(&s.Mesh)
		}
		if _, err := casegen.Size(s, c.surface, c.openingM); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want an error with %q", name, err, c.want)
		}
	}
}
