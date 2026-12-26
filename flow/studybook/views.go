// SPDX-License-Identifier: GPL-3.0-or-later

package studybook

import (
	"fmt"
	"slices"

	"oblikovati.org/flow/flow/study"
)

// Quantity is the scalar field shown across all visible views of a study.
type Quantity string

// The quantities that Flow can display on walls, sections, and streamlines.
const (
	Pressure Quantity = "pressure"
	Speed    Quantity = "speed"
	Shear    Quantity = "shear"
)

// Section is a planar view through the fluid volume.
type Section struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	AtM    [3]float64 `json:"atM"`
	Normal [3]float64 `json:"normal"`
	SizeM  float64    `json:"sizeM,omitempty"`
}

// Stream is a streamline set started from an opening, a point, or a line.
type Stream struct {
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	Opening study.PatchID `json:"opening,omitempty"`
	PointsM [][3]float64  `json:"pointsM,omitempty"`
	Count   int           `json:"count"`
}

// Probe is a named reading at the nearest sample point of a wall or section.
type Probe struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	AtM    [3]float64 `json:"atM"`
	Normal [3]float64 `json:"normal,omitempty"`
	OnWall bool       `json:"onWall,omitempty"`
}

// ForceGroup is a set of fluid walls whose force and moment are reported along an axis.
type ForceGroup struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Walls []study.PatchID `json:"walls"`
	AtM   [3]float64      `json:"atM"`
	Axis  [3]float64      `json:"axis"`
}

// Views holds what the user wants to see of a study's last result. It sits beside
// Study in Entry and never enters the study digest.
type Views struct {
	Quantity Quantity     `json:"quantity,omitempty"` // "" is Pressure
	NoWalls  bool         `json:"noWalls,omitempty"`
	Next     int          `json:"next,omitempty"` // number of the last ID; an ID is never used again
	Sections []Section    `json:"sections,omitempty"`
	Streams  []Stream     `json:"streams,omitempty"`
	Probes   []Probe      `json:"probes,omitempty"`
	Forces   []ForceGroup `json:"forces,omitempty"`
}

// EffectiveQuantity returns the selected quantity, defaulting to Pressure when unset.
//
//	q := entry.Views.EffectiveQuantity() // studybook.Pressure
func (v Views) EffectiveQuantity() Quantity {
	if v.Quantity == "" {
		return Pressure
	}
	return v.Quantity
}

// NewID advances the view counter and returns the next identifier ("V0001", "V0002", ...).
//
//	id := entry.Views.NewID() // "V0001"
func (v *Views) NewID() string {
	v.Next++
	return fmt.Sprintf("V%04d", v.Next)
}

// HasID reports whether id names any section, streamline set, probe, or force group.
//
//	exists := entry.Views.HasID("V0001")
func (v Views) HasID(id string) bool {
	if id == "" {
		return false
	}
	return slices.ContainsFunc(v.Sections, func(s Section) bool { return s.ID == id }) ||
		slices.ContainsFunc(v.Streams, func(s Stream) bool { return s.ID == id }) ||
		slices.ContainsFunc(v.Probes, func(p Probe) bool { return p.ID == id }) ||
		slices.ContainsFunc(v.Forces, func(f ForceGroup) bool { return f.ID == id })
}

// FindSection returns a pointer to the section with this ID, or nil when none matches.
//
//	sec, found := entry.Views.FindSection("V0001")
func (v *Views) FindSection(id string) (*Section, bool) {
	i := slices.IndexFunc(v.Sections, func(s Section) bool { return s.ID == id })
	if i < 0 {
		return nil, false
	}
	return &v.Sections[i], true
}

// FindStream returns a pointer to the streamline set with this ID, or nil when none matches.
//
//	st, found := entry.Views.FindStream("V0002")
func (v *Views) FindStream(id string) (*Stream, bool) {
	i := slices.IndexFunc(v.Streams, func(s Stream) bool { return s.ID == id })
	if i < 0 {
		return nil, false
	}
	return &v.Streams[i], true
}

// FindProbe returns a pointer to the probe with this ID, or nil when none matches.
//
//	p, found := entry.Views.FindProbe("V0003")
func (v *Views) FindProbe(id string) (*Probe, bool) {
	i := slices.IndexFunc(v.Probes, func(p Probe) bool { return p.ID == id })
	if i < 0 {
		return nil, false
	}
	return &v.Probes[i], true
}

// FindForce returns a pointer to the force group with this ID, or nil when none matches.
//
//	fg, found := entry.Views.FindForce("V0004")
func (v *Views) FindForce(id string) (*ForceGroup, bool) {
	i := slices.IndexFunc(v.Forces, func(f ForceGroup) bool { return f.ID == id })
	if i < 0 {
		return nil, false
	}
	return &v.Forces[i], true
}

// Remove deletes the view with this ID from whichever view list holds it, and reports whether
// one was removed.
//
//	removed := entry.Views.Remove("V0001")
func (v *Views) Remove(id string) bool {
	if id == "" {
		return false
	}
	before := len(v.Sections) + len(v.Streams) + len(v.Probes) + len(v.Forces)
	v.Sections = slices.DeleteFunc(v.Sections, func(s Section) bool { return s.ID == id })
	v.Streams = slices.DeleteFunc(v.Streams, func(s Stream) bool { return s.ID == id })
	v.Probes = slices.DeleteFunc(v.Probes, func(p Probe) bool { return p.ID == id })
	v.Forces = slices.DeleteFunc(v.Forces, func(f ForceGroup) bool { return f.ID == id })
	return len(v.Sections)+len(v.Streams)+len(v.Probes)+len(v.Forces) < before
}

// clone returns a deep copy of v that shares no slices with the receiver.
func (v Views) clone() Views {
	copied := Views{
		Quantity: v.Quantity, NoWalls: v.NoWalls, Next: v.Next,
		Sections: slices.Clone(v.Sections),
		Probes:   slices.Clone(v.Probes),
	}
	if len(v.Streams) > 0 {
		copied.Streams = make([]Stream, len(v.Streams))
		for i, s := range v.Streams {
			s.PointsM = slices.Clone(s.PointsM)
			copied.Streams[i] = s
		}
	}
	if len(v.Forces) > 0 {
		copied.Forces = make([]ForceGroup, len(v.Forces))
		for i, f := range v.Forces {
			f.Walls = slices.Clone(f.Walls)
			copied.Forces[i] = f
		}
	}
	return copied
}
