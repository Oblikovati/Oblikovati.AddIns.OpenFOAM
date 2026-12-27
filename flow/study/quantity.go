// SPDX-License-Identifier: GPL-3.0-or-later

package study

import (
	"fmt"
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
	MassFlow
	Pressure
	Length
	AngularVelocity
)

type unit struct {
	name string
	toSI float64 // the factor to the SI unit
}

type unitTable struct {
	name  string
	units []unit // the usual one of a small part first
}

var unitTables = map[Dimension]unitTable{
	Velocity:        {"velocity", []unit{{"m/s", 1}, {"mm/s", 1e-3}, {"km/h", 1 / 3.6}}},
	VolumeFlow:      {"volume flow", []unit{{"l/min", 1e-3 / 60}, {"l/s", 1e-3}, {"m3/h", 1.0 / 3600}, {"m3/s", 1}}},
	MassFlow:        {"mass flow", []unit{{"kg/s", 1}, {"g/s", 1e-3}, {"kg/h", 1.0 / 3600}}},
	Pressure:        {"pressure", []unit{{"Pa", 1}, {"kPa", 1e3}, {"bar", 1e5}, {"psi", 6894.757293168}}},
	Length:          {"length", []unit{{"mm", 1e-3}, {"cm", 1e-2}, {"m", 1}, {"in", 0.0254}}},
	AngularVelocity: {"angular velocity", []unit{{"rad/s", 1}, {"rpm", 2 * math.Pi / 60}, {"deg/s", math.Pi / 180}}},
}

func (t unitTable) names() []string {
	names := make([]string, len(t.units))
	for i, u := range t.units {
		names[i] = u.name
	}
	return names
}

// Units gives the units that the value of a condition can have, the usual one first. It is
// empty for a kind without a value, for example a slip wall.
//
//	units := study.Units(study.ConditionPressureOutlet) // Pa, kPa, bar, psi
func Units(kind ConditionKind) []string {
	dimension, hasValue := conditionDimensions[kind]
	if !hasValue {
		return nil
	}
	return unitTables[dimension].names()
}

// PressureUnit is the unit of the first condition with a pressure. The results of the study use
// it too. It is Pa for a study without such a condition.
//
//	unit := s.PressureUnit() // "bar"
func (s Study) PressureUnit() string {
	for _, c := range s.Conditions {
		if dimension, hasValue := conditionDimensions[c.Kind]; hasValue && dimension == Pressure {
			return c.Value.Unit
		}
	}
	return unitTables[Pressure].units[0].name
}

// PascalsOf gives the pressure of 1 in a unit, for a display of values that are in Pa.
//
//	pascals, err := study.PascalsOf("bar") // 1e5
func PascalsOf(unit string) (float64, error) {
	return Quantity{Value: 1, Unit: unit}.In(Pressure)
}

// In returns the value in the SI unit of the dimension.
//
//	si, err := study.Quantity{Value: 2, Unit: "bar"}.In(study.Pressure) // 2e5 Pa
func (q Quantity) In(dimension Dimension) (float64, error) {
	table, ok := unitTables[dimension]
	if !ok {
		return 0, fmt.Errorf("dimension %d is unknown: expected Velocity, VolumeFlow, MassFlow, Pressure, Length, or AngularVelocity", dimension)
	}
	i := slices.IndexFunc(table.units, func(u unit) bool { return u.name == q.Unit })
	if i < 0 {
		return 0, fmt.Errorf("unit %q is not a %s unit: expected one of %s", q.Unit, table.name, strings.Join(table.names(), ", "))
	}
	if !isFinite(q.Value) {
		return 0, fmt.Errorf("%s value %v %s: expected a finite number", table.name, q.Value, q.Unit)
	}
	return q.Value * table.units[i].toSI, nil
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
