// SPDX-License-Identifier: GPL-3.0-or-later

package casegen

import (
	"fmt"
	"slices"

	"oblikovati.org/flow/flow/foamdict"
)

// The names of the fields that a sample request can ask for. FieldPressure and
// FieldVelocity come from the solved case. FieldShear is calculated on wall
// patches by simpleFoam in post-processing mode and is refused on planes and
// streamlines.
const (
	FieldPressure = "p"
	FieldVelocity = "U"
	FieldShear    = "wallShearStress"
)

// SampleStep returns the program that makes the samples of a request. A request
// with FieldShear needs simpleFoam in post-processing mode so the turbulence
// model is in the database; all other requests use postProcess.
//
//	step := casegen.SampleStep(request, req.Fields)
func SampleStep(request File, fields []string) Step {
	if needsShear(fields) {
		return solverPostProcess(request)
	}
	return PostProcess(request)
}

func solverPostProcess(request File) Step {
	return Step{
		Program: "simpleFoam",
		Args:    []string{"-postProcess", "-dict", request.Path, "-fields", "(" + FieldPressure + " " + FieldVelocity + " phi)", "-latestTime"},
	}
}

// ShearStressPa changes a kinematic wall shear stress from m²/s² into Pa.
//
//	pa := casegen.ShearStressPa(1.6e-6, 998.2)
func ShearStressPa(kinematic, densityKgM3 float64) float64 { return kinematic * densityKgM3 }

func needsShear(fields []string) bool { return slices.Contains(fields, FieldShear) }

// wallShearStressObject computes wallShearStress in the object registry without
// writing a field into the time folder, so a following surfaces object can sample it.
func wallShearStressObject() foamdict.Dict {
	return functionObject(FieldShear, "fieldFunctionObjects").
		With("writeControl", foamdict.Word("writeTime")).
		With("writeFields", foamdict.Switch(false))
}

func checkShearRequest(req SampleRequest) error {
	if !needsShear(req.Fields) {
		return nil
	}
	if len(req.Planes) > 0 || len(req.Streamlines) > 0 {
		return fmt.Errorf("field %q with %d planes and %d sets of streamlines: expected only patches", FieldShear, len(req.Planes), len(req.Streamlines))
	}
	return nil
}
