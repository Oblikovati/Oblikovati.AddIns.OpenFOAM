// SPDX-License-Identifier: GPL-3.0-or-later

// Package fluids is the small fluid library of Flow. The host materials have no
// viscosity, so a study gets the properties of its fluid from here. Each entry names
// the source of its values.
package fluids

import (
	"fmt"
	"slices"
	"strings"

	"oblikovati.org/flow/flow/study"
)

// Entry describes one fluid of the library.
type Entry struct {
	Name, Source       string
	MinimumC, MaximumC float64 // valid temperature range
}

type properties struct {
	densityKgM3, kinematicViscosityM2S float64
}

type fluid struct {
	entry Entry
	at    func(celsius float64) properties
}

var library = []fluid{
	{Entry{"Water", waterSource, 0, 100}, waterAt},
	{Entry{"Air", airSource, -40, 200}, airAt},
	{Entry{"Oil ISO VG 46", oilSource, 0, 100}, oilAt},
}

// Names returns the names of the fluids, in the order that a list shows them.
//
//	for _, name := range fluids.Names() { list.Add(name) }
func Names() []string {
	names := make([]string, len(library))
	for i, f := range library {
		names[i] = f.entry.Name
	}
	return names
}

// At returns the properties of a fluid at a temperature, at 101325 Pa. It does not
// extrapolate: a temperature out of the range of the entry is an error.
//
//	water, err := fluids.At("Water", 20) // 998.2 kg/m3, 1.0034e-6 m2/s
func At(name string, celsius float64) (study.Fluid, error) {
	f, err := find(name)
	if err != nil {
		return study.Fluid{}, err
	}
	// The negated form also refuses NaN.
	if !(celsius >= f.entry.MinimumC && celsius <= f.entry.MaximumC) {
		return study.Fluid{}, fmt.Errorf("fluid %q at %v °C: expected a temperature from %v to %v °C",
			name, celsius, f.entry.MinimumC, f.entry.MaximumC)
	}
	p := f.at(celsius)
	return study.Fluid{Name: name, DensityKgM3: p.densityKgM3, KinematicViscosityM2S: p.kinematicViscosityM2S}, nil
}

// Describe returns the source and the temperature range of a fluid.
//
//	air, err := fluids.Describe("Air") // air.MinimumC is -40
func Describe(name string) (Entry, error) {
	f, err := find(name)
	return f.entry, err
}

func find(name string) (fluid, error) {
	i := slices.IndexFunc(library, func(f fluid) bool { return f.entry.Name == name })
	if i < 0 {
		return fluid{}, fmt.Errorf("fluid %q is unknown: expected one of %s", name, strings.Join(Names(), ", "))
	}
	return library[i], nil
}
