// SPDX-License-Identifier: GPL-3.0-or-later

package panels

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/fluids"
	"oblikovati.org/flow/flow/study"
	"oblikovati.org/flow/flow/studybook"
)

const (
	ownFluid          = "Own values"
	defaultCelsius    = 20
	squareMMPerSquare = 1e6 // mm2 in one m2
)

// LongestName is the number of letters that the name of a study can have.
const LongestName = 80

// Edit is one change of a control. Text is what the user typed or selected. Openings,
// FaceAxes, and InsidePointM supply geometry context when editing views, walls, or the inside point.
type Edit struct {
	StudyID, Control, Text string
	Openings               []OpeningView
	FaceAxes               map[study.PatchID]domain.Axis
	InsidePointM           *[3]float64
}

// editFields changes one entry for each control that names no condition.
var editFields = map[string]func(entry *studybook.Entry, text string) error{
	"name":               editName,
	"domain":             editDomain,
	"fluid":              editFluid,
	"temperature":        editTemperature,
	"density":            editDensity,
	"viscosity":          editViscosity,
	"cells":              editCells,
	"layers":             editLayers,
	"layerGrowth":        editLayerGrowth,
	"iterations":         editIterations,
	"velocityRelaxation": editVelocityRelaxation,
	ControlQuantity:      editQuantity,
	ControlShowWalls:     editShowWalls,
}

// conditionEdits changes one condition for each first part of a control ID.
var conditionEdits = map[string]func(c *study.Condition, text string) error{
	controlValue: editValue,
	controlUnit:  editUnit,
	controlKind:  editKind,
}

// Apply gives the entry after an edit, and does not change its argument. The error is for the
// user: it has the text, the expected form, and one example. A number that has the correct form
// but is not in its range is no error here. study.Check finds it.
//
//	changed, err := panels.Apply(panels.Edit{Control: "cells", Text: "16"}, entry, bodies)
func Apply(e Edit, entry studybook.Entry, bodies []BodyChoice) (studybook.Entry, error) {
	changed := cloneEntry(entry)
	if err := apply(e, &changed, bodies); err != nil {
		return entry, err
	}
	return changed, nil
}

func cloneEntry(entry studybook.Entry) studybook.Entry {
	changed := entry
	if entry.Study.InsidePointM != nil {
		point := *entry.Study.InsidePointM
		changed.Study.InsidePointM = &point
	}
	changed.Study.Conditions = slices.Clone(entry.Study.Conditions)
	changed.Study.Mesh.LocalSizes = cloneLocalSizes(entry.Study.Mesh.LocalSizes)
	changed.Views.Sections = slices.Clone(entry.Views.Sections)
	changed.Views.Probes = slices.Clone(entry.Views.Probes)
	changed.Views.Streams = slices.Clone(entry.Views.Streams)
	for i := range changed.Views.Streams {
		changed.Views.Streams[i].PointsM = slices.Clone(changed.Views.Streams[i].PointsM)
	}
	changed.Views.Forces = slices.Clone(entry.Views.Forces)
	for i := range changed.Views.Forces {
		changed.Views.Forces[i].Walls = slices.Clone(changed.Views.Forces[i].Walls)
	}
	return changed
}

func cloneLocalSizes(sizes []study.LocalMeshSize) []study.LocalMeshSize {
	cloned := slices.Clone(sizes)
	for i := range cloned {
		cloned[i].Patches = slices.Clone(cloned[i].Patches)
	}
	return cloned
}

// IsTyped tells if the user types the text of a control. The text can then be incomplete. The
// other controls are choices, which are always complete.
//
//	typed := panels.IsTyped("cells") // true
func IsTyped(control string) bool {
	switch control {
	case "name", ControlInsideX, ControlInsideY, ControlInsideZ, "temperature", "density", "viscosity", "cells", "layers", "layerGrowth", "iterations", "velocityRelaxation":
		return true
	}
	return strings.HasPrefix(control, controlValue) || isTypedViewControl(control)
}

// ValueOfKind gives the control of the value that belongs to the choice of a kind. A new kind
// can replace this value.
//
//	value, isKind := panels.ValueOfKind("kind:C1") // "value:C1", true
func ValueOfKind(control string) (value string, isKind bool) {
	condition, isKind := strings.CutPrefix(control, controlKind)
	if !isKind {
		return "", false
	}
	return controlValue + condition, true
}

func apply(e Edit, entry *studybook.Entry, bodies []BodyChoice) error {
	if e.Control == "body" {
		return editBody(entry, e.Text, bodies)
	}
	if handled, err := editInsidePoint(entry, e); handled {
		return err
	}
	if edit, known := editFields[e.Control]; known {
		return edit(entry, e.Text)
	}
	if handled, err := editLocalMesh(entry, e); handled {
		return err
	}
	if handled, err := editView(entry, e); handled {
		return err
	}
	if handled, err := editCondition(entry, e); handled {
		return err
	}
	return fmt.Errorf("control %q: expected a control of the inspector and a condition of the study, for example \"cells\"", e.Control)
}

func editCondition(entry *studybook.Entry, e Edit) (bool, error) {
	if id, isAxis := strings.CutPrefix(e.Control, controlAxis); isAxis {
		if i := conditionIndex(entry.Study, id); i >= 0 {
			return true, editWallAxis(&entry.Study.Conditions[i], e.Text, e.FaceAxes)
		}
	}
	for prefix, edit := range conditionEdits {
		id, matches := strings.CutPrefix(e.Control, prefix)
		if i := conditionIndex(entry.Study, id); matches && i >= 0 {
			return true, edit(&entry.Study.Conditions[i], e.Text)
		}
	}
	return false, nil
}

func editView(entry *studybook.Entry, e Edit) (bool, error) {
	if handled, err := editSection(entry, e); handled {
		return true, err
	}
	if handled, err := editStream(entry, e); handled {
		return true, err
	}
	if handled, err := editProbe(entry, e); handled {
		return true, err
	}
	return editForce(entry, e)
}

func editName(entry *studybook.Entry, text string) error {
	name := strings.TrimSpace(text)
	if name == "" || len([]rune(name)) > LongestName {
		return fmt.Errorf("%q: expected a name of 1 to %d letters, for example Pipe at 2 l/min", text, LongestName)
	}
	entry.Study.Name = name
	return nil
}

// editBody does not remove the openings. When their faces are not in the new body, each one
// gets a finding.
func editBody(entry *studybook.Entry, text string, bodies []BodyChoice) error {
	names := bodyNames(bodies)
	i := slices.Index(names, text)
	if i < 0 {
		return fmt.Errorf("%q: expected a body of the part, for example %s", text, strings.Join(names[:min(1, len(names))], ""))
	}
	entry.BodyKey = bodies[i].Key
	return nil
}

func editDomain(entry *studybook.Entry, text string) error {
	kinds := map[string]study.DomainKind{domainInside: study.DomainInternal, domainBody: study.DomainFluidBody}
	kind, known := kinds[text]
	if !known {
		return fmt.Errorf("%q: expected %q or %q", text, domainInside, domainBody)
	}
	entry.Study.Domain = kind
	return nil
}

func editInsidePoint(entry *studybook.Entry, e Edit) (bool, error) {
	axes := map[string]int{ControlInsideX: 0, ControlInsideY: 1, ControlInsideZ: 2}
	axis, ok := axes[e.Control]
	if !ok {
		return false, nil
	}
	mm, err := parseNumber(e.Text)
	if err != nil {
		return true, err
	}
	var point [3]float64
	switch {
	case entry.Study.InsidePointM != nil:
		point = *entry.Study.InsidePointM
	case e.InsidePointM != nil:
		point = *e.InsidePointM
	}
	point[axis] = mm / mmPerMetre
	entry.Study.InsidePointM = &point
	return true, nil
}

// editFluid keeps the present numbers for own values, so the user can start from water. A new
// fluid of the library starts at 20 °C when its range does not have the present temperature.
func editFluid(entry *studybook.Entry, text string) error {
	if text == ownFluid {
		entry.Fluid, entry.Study.Fluid.Name = studybook.FluidChoice{}, ownFluid
		return nil
	}
	known, err := fluids.Describe(text)
	if err != nil {
		return fmt.Errorf("%q: expected a fluid of the list, for example Water", text)
	}
	celsius := entry.Fluid.Celsius
	if entry.Fluid.Library == "" || celsius < known.MinimumC || celsius > known.MaximumC {
		celsius = defaultCelsius
	}
	return setLibraryFluid(entry, text, celsius)
}

func setLibraryFluid(entry *studybook.Entry, name string, celsius float64) error {
	properties, err := fluids.At(name, celsius)
	if err != nil {
		return err
	}
	entry.Fluid, entry.Study.Fluid = studybook.FluidChoice{Library: name, Celsius: celsius}, properties
	return nil
}

func editTemperature(entry *studybook.Entry, text string) error {
	celsius, err := parseNumber(text)
	if err != nil {
		return err
	}
	known, err := fluids.Describe(entry.Fluid.Library)
	if err != nil {
		return fmt.Errorf("%q: expected a fluid of the list before its temperature, for example Water", text)
	}
	if celsius < known.MinimumC || celsius > known.MaximumC {
		return fmt.Errorf("%q: expected %v to %v °C for %s, for example %v", text, known.MinimumC, known.MaximumC, known.Name, defaultCelsius)
	}
	return setLibraryFluid(entry, known.Name, celsius)
}

func editDensity(entry *studybook.Entry, text string) error {
	density, err := parseNumber(text)
	if err != nil {
		return err
	}
	entry.Fluid, entry.Study.Fluid.Name, entry.Study.Fluid.DensityKgM3 = studybook.FluidChoice{}, ownFluid, density
	return nil
}

// editViscosity takes mm2/s, because the numbers of usual fluids are then easy to read. Water
// has 1. The study has m2/s.
func editViscosity(entry *studybook.Entry, text string) error {
	viscosity, err := parseNumber(text)
	if err != nil {
		return err
	}
	entry.Fluid, entry.Study.Fluid.Name, entry.Study.Fluid.KinematicViscosityM2S = studybook.FluidChoice{}, ownFluid, viscosity/squareMMPerSquare
	return nil
}

func editCells(entry *studybook.Entry, text string) error {
	return editCount(&entry.Study.Mesh.CellsAcrossOpening, text, 12)
}

func editLayers(entry *studybook.Entry, text string) error {
	return editCount(&entry.Study.Mesh.Layers, text, 3)
}

func editLayerGrowth(entry *studybook.Entry, text string) error {
	growth, err := parseNumber(text)
	if err != nil {
		return err
	}
	entry.Study.Mesh.LayerGrowth = growth
	return nil
}

func editIterations(entry *studybook.Entry, text string) error {
	return editCount(&entry.Study.Stop.MaxIterations, text, 2000)
}

func editVelocityRelaxation(entry *studybook.Entry, text string) error {
	if strings.TrimSpace(text) == "" {
		entry.Study.Stop.VelocityRelaxation = 0
		return nil
	}
	value, err := parseNumber(text)
	if err != nil {
		return err
	}
	entry.Study.Stop.VelocityRelaxation = value
	return nil
}

func editCount(target *int, text string, example int) error {
	count, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return fmt.Errorf("%q: expected a number without a point, for example %d", text, example)
	}
	*target = count
	return nil
}

func editValue(c *study.Condition, text string) error {
	value, err := parseNumber(text)
	if err != nil {
		return err
	}
	c.Value.Value = value
	return nil
}

// editUnit keeps the number: a study.Quantity stores the number and the unit of the user, and
// the usual cause of this edit is a wrong unit beside a correct number.
func editUnit(c *study.Condition, text string) error {
	units := study.Units(c.Kind)
	if !slices.Contains(units, text) {
		return fmt.Errorf("%q: expected one of %s", text, strings.Join(units, ", "))
	}
	c.Value.Unit = text
	return nil
}

// editKind keeps the value while the new kind can have its unit. A volume flow is no speed,
// so a different sort of value starts at 0, and study.Check asks for a value of an inlet.
func editKind(c *study.Condition, text string) error {
	if c.Kind.IsWall() {
		return editWallKind(c, text)
	}
	i := slices.IndexFunc(flowKinds, func(k kindName) bool { return k.name == text })
	if i < 0 {
		return fmt.Errorf("%q: expected one of %s", text, strings.Join(flowKindNames(), "; "))
	}
	c.Kind = flowKinds[i].kind
	if units := study.Units(c.Kind); !slices.Contains(units, c.Value.Unit) {
		c.Value = study.Quantity{Unit: units[0]}
	}
	return nil
}

// pointNumber permits only a point. A comma is a decimal sign in some countries and divides
// thousands in others, so nobody can know what "1,500" means.
var pointNumber = regexp.MustCompile(`^[+-]?([0-9]+\.?[0-9]*|\.[0-9]+)([eE][+-]?[0-9]+)?$`)

func parseNumber(text string) (float64, error) {
	trimmed := strings.TrimSpace(text)
	value, err := strconv.ParseFloat(trimmed, 64)
	if err != nil || !pointNumber.MatchString(trimmed) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("%q: expected a number with a point, for example 2.5", text)
	}
	return value, nil
}
