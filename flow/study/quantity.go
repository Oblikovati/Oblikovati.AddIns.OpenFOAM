// SPDX-License-Identifier: GPL-3.0-or-later

package study

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
)

// Quantity is a number in a unit that the user selected.
type Quantity struct {
	Value float64 `json:"value"`
	Unit  string  `json:"unit"`
}

// Dimension is the physical dimension that a quantity must have.
type Dimension int

// The dimensions.
const (
	Velocity Dimension = iota
	VolumeFlow
	Pressure
	Length
)

type unitTable struct {
	name string
	toSI map[string]float64
}

// unitTables gives, for each dimension, the factor from a unit to SI.
var unitTables = map[Dimension]unitTable{
	Velocity:   {"velocity", map[string]float64{"m/s": 1, "mm/s": 1e-3, "km/h": 1 / 3.6}},
	VolumeFlow: {"volume flow", map[string]float64{"m3/s": 1, "m3/h": 1.0 / 3600, "l/s": 1e-3, "l/min": 1e-3 / 60}},
	Pressure:   {"pressure", map[string]float64{"Pa": 1, "kPa": 1e3, "bar": 1e5, "psi": 6894.757293168}},
	Length:     {"length", map[string]float64{"m": 1, "cm": 1e-2, "mm": 1e-3, "in": 0.0254}},
}

// In returns the value in the SI unit of the dimension.
//
//	si, err := study.Quantity{Value: 2, Unit: "bar"}.In(study.Pressure) // 2e5 Pa
func (q Quantity) In(dimension Dimension) (float64, error) {
	table, ok := unitTables[dimension]
	if !ok {
		return 0, fmt.Errorf("dimension %d is unknown: expected Velocity, VolumeFlow, Pressure, or Length", dimension)
	}
	factor, ok := table.toSI[q.Unit]
	if !ok {
		units := strings.Join(slices.Sorted(maps.Keys(table.toSI)), ", ")
		return 0, fmt.Errorf("unit %q is not a %s unit: expected one of %s", q.Unit, table.name, units)
	}
	if !isFinite(q.Value) {
		return 0, fmt.Errorf("%s value %v %s: expected a finite number", table.name, q.Value, q.Unit)
	}
	return q.Value * factor, nil
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
