// SPDX-License-Identifier: GPL-3.0-or-later

package casegen

import (
	"fmt"
	"math"
	"slices"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/foamdict"
	"oblikovati.org/flow/flow/study"
)

// patchFields are the entries of one patch in the two field files.
type patchFields struct{ velocity, pressure foamdict.Dict }

// fieldFiles has an entry for each region of the surface. A face outside the
// fluid has no patch in the mesh, and the solver ignores its entry.
func fieldFiles(in Input) ([]File, error) {
	if err := checkConditionPatches(in); err != nil {
		return nil, err
	}
	base, err := pressureBaseOf(in.Study)
	if err != nil {
		return nil, err
	}
	var velocity, pressure foamdict.Dict
	for _, r := range in.Surface.Regions {
		entries, err := fieldsOf(in.Study, r.Patch, base)
		if err != nil {
			return nil, err
		}
		velocity = velocity.With(string(r.Patch), entries.velocity)
		pressure = pressure.With(string(r.Patch), entries.pressure)
	}
	return renderFields(velocity, pressure, base)
}

func renderFields(velocity, pressure foamdict.Dict, base pressureBase) ([]File, error) {
	files, err := renderFiles([]dictionaryFile{
		{"0", "volVectorField", FieldVelocity, fieldRoot(foamdict.Dimensions{0, 1, -1}, foamdict.Vector{}, velocity)},
		{"0", "volScalarField", FieldPressure, fieldRoot(foamdict.Dimensions{0, 2, -2}, foamdict.Scalar(0), pressure)},
	})
	if err != nil {
		return nil, err
	}
	note, err := base.note()
	files[1].Content = append(note, files[1].Content...)
	return files, err
}

// checkConditionPatches finds a condition that would silently have no effect.
func checkConditionPatches(in Input) error {
	for _, c := range in.Study.Conditions {
		if !slices.ContainsFunc(in.Surface.Regions, func(r domain.Region) bool { return r.Patch == c.Patch }) {
			return fmt.Errorf("condition %q is on patch %s, which is not in the surface, expected the result of domain.Assemble for this study", c.ID, c.Patch)
		}
	}
	return nil
}

func fieldRoot(dimensions foamdict.Dimensions, start foamdict.Value, patches foamdict.Dict) foamdict.Dict {
	return foamdict.Dict{}.
		With("dimensions", dimensions).
		With("internalField", foamdict.Uniform{Value: start}).
		With("boundaryField", patches)
}

// fieldsOf gives a wall for each patch without a condition.
func fieldsOf(s study.Study, patch study.PatchID, base pressureBase) (patchFields, error) {
	c, found := s.ConditionOn(patch)
	if !found {
		return patchFields{entryType("noSlip"), entryType("zeroGradient")}, nil
	}
	si, err := c.SI()
	if err != nil {
		return patchFields{}, err
	}
	return conditionFields(c, si, base)
}

// conditionFields gives a set of entries that agree with each other: one of the
// two fields has a value, and the other one follows from the flow.
func conditionFields(c study.Condition, si float64, base pressureBase) (patchFields, error) {
	if c.Kind.IsWall() {
		return wallFields(c, si), nil
	}
	switch c.Kind {
	case study.ConditionFlowRateInlet:
		return patchFields{flowRateVelocity(si), entryType("zeroGradient")}, nil
	case study.ConditionMassFlowInlet:
		return patchFields{massFlowVelocity("flowRateInletVelocity", "rhoInlet", si, base.densityKgM3), entryType("zeroGradient")}, nil
	case study.ConditionVelocityInlet:
		return patchFields{normalVelocity(si), entryType("zeroGradient")}, nil
	case study.ConditionTotalPressureInlet:
		return patchFields{withZeroValue(entryType("pressureInletOutletVelocity")), totalPressure(base.relative(si))}, nil
	case study.ConditionPressureOutlet:
		return patchFields{outletVelocity(), fixedValue(foamdict.Scalar(base.relative(si)))}, nil
	case study.ConditionFlowRateOutlet:
		return patchFields{flowRateOutletVelocity(si), entryType("zeroGradient")}, nil
	case study.ConditionMassFlowOutlet:
		return patchFields{massFlowVelocity("flowRateOutletVelocity", "rhoOutlet", si, base.densityKgM3), entryType("zeroGradient")}, nil
	}
	return patchFields{}, fmt.Errorf("condition %q has kind %q, expected a kind with field entries", c.ID, c.Kind)
}

func wallFields(c study.Condition, si float64) patchFields {
	switch c.Kind {
	case study.ConditionSlipWall:
		return patchFields{entryType("slip"), entryType("slip")}
	case study.ConditionRotatingWall:
		return patchFields{rotatingWallVelocity(c.Origin, c.Direction, si), entryType("zeroGradient")}
	default:
		return patchFields{fixedValue(alongDirection(si, c.Direction)), entryType("zeroGradient")}
	}
}

func rotatingWallVelocity(origin, direction [3]float64, omegaRadS float64) foamdict.Dict {
	return entryType("rotatingWallVelocity").
		With("origin", foamdict.Vector(withoutNegativeZero(domain.Point(origin)))).
		With("axis", foamdict.Vector(withoutNegativeZero(domain.Point(unitDirection(direction))))).
		With("omega", foamdict.Scalar(0+omegaRadS))
}

func entryType(name foamdict.Word) foamdict.Dict { return foamdict.Dict{}.With("type", name) }

func fixedValue(value foamdict.Value) foamdict.Dict {
	return entryType("fixedValue").With("value", foamdict.Uniform{Value: value})
}

// withZeroValue adds the velocity before the first iteration.
func withZeroValue(entries foamdict.Dict) foamdict.Dict {
	return entries.With("value", foamdict.Uniform{Value: foamdict.Vector{}})
}

func flowRateVelocity(flowM3S float64) foamdict.Dict {
	return withZeroValue(entryType("flowRateInletVelocity").With("volumetricFlowRate", foamdict.Scalar(flowM3S)))
}

func flowRateOutletVelocity(flowM3S float64) foamdict.Dict {
	return withZeroValue(entryType("flowRateOutletVelocity").With("volumetricFlowRate", foamdict.Scalar(flowM3S)))
}

// massFlowVelocity writes a mass-flow boundary condition for an incompressible solver.
// OpenFOAM requires rhoInlet for flowRateInletVelocity and rhoOutlet for flowRateOutletVelocity.
func massFlowVelocity(bcType foamdict.Word, rhoKey string, massFlowKgS, densityKgM3 float64) foamdict.Dict {
	return withZeroValue(entryType(bcType).
		With("massFlowRate", foamdict.Scalar(massFlowKgS)).
		With(rhoKey, foamdict.Scalar(densityKgM3)))
}

// normalVelocity changes the sign, because the normal of a patch points out of the
// fluid.
func normalVelocity(speedMS float64) foamdict.Dict {
	return entryType("surfaceNormalFixedValue").With("refValue", foamdict.Uniform{Value: foamdict.Scalar(-speedMS)})
}

func totalPressure(kinematic float64) foamdict.Dict {
	return entryType("totalPressure").With("p0", foamdict.Uniform{Value: foamdict.Scalar(kinematic)})
}

// outletVelocity lets no fluid come back with a speed of its own.
func outletVelocity() foamdict.Dict {
	return withZeroValue(entryType("inletOutlet").With("inletValue", foamdict.Uniform{Value: foamdict.Vector{}}))
}

func alongDirection(speedMS float64, direction [3]float64) foamdict.Vector {
	unit := unitDirection(direction)
	var velocity foamdict.Vector
	for axis := range velocity {
		velocity[axis] = 0 + float64(speedMS*unit[axis]) // 0 and not -0
	}
	return velocity
}

// unitDirection first divides by the largest component, so that the squares of a
// very long or a very short direction stay finite and above 0.
func unitDirection(direction [3]float64) [3]float64 {
	largest := max(math.Abs(direction[0]), math.Abs(direction[1]), math.Abs(direction[2]))
	square := 0.0
	for axis := range direction {
		direction[axis] /= largest
		square += float64(direction[axis] * direction[axis])
	}
	length := math.Sqrt(square)
	for axis := range direction {
		direction[axis] /= length
	}
	return direction
}
