// SPDX-License-Identifier: GPL-3.0-or-later

package casegen

import (
	"oblikovati.org/flow/flow/foamdict"
	"oblikovati.org/flow/flow/study"
)

// StopFile is the file in the case folder that stops the solver. The solver writes
// its fields and ends. The program that starts the solver removes an old file first.
//
//	err := os.WriteFile(filepath.Join(caseFolder, casegen.StopFile), nil, 0o644)
const StopFile = "FLOW_STOP"

// The names of the monitors of one opening, before the patch ID.
const (
	pressureMonitor = "openingPressure_"
	flowMonitor     = "openingFlow_"
)

// allFaces is the pattern for the patches of CAD faces. A pattern can find no
// patch, and a name cannot: surfaceFieldValue stops the solver when its patch does
// not exist, and a face outside the fluid has no patch.
var allFaces = foamdict.List{foamdict.Text("F.*")}

// monitors are the function objects that write the live values. Only the openings
// have monitors with a patch name, because each opening is at the fluid.
func monitors(s study.Study) foamdict.Dict {
	functions := foamdict.Dict{}.With("residuals", residualMonitor())
	for _, o := range s.Openings {
		functions = functions.
			With(pressureMonitor+string(o.Patch), openingMonitor(o.Patch, "areaAverage", pressureField)).
			With(flowMonitor+string(o.Patch), openingMonitor(o.Patch, "sum", "phi")) // above 0 for fluid that leaves
	}
	return functions.
		With("wallForce", wallForce(s.Fluid)).
		With("surfaces", wallSurfaces()).
		With("stop", functionObject("abort", "utilityFunctionObjects").
			With("file", foamdict.Text(StopFile)).
			With("action", foamdict.Word("writeNow")))
}

func functionObject(kind, library foamdict.Word) foamdict.Dict {
	return entryType(kind).With("libs", foamdict.List{library})
}

func eachIteration(monitor foamdict.Dict) foamdict.Dict {
	return monitor.With("writeControl", foamdict.Word("timeStep")).With("writeInterval", foamdict.Integer(1))
}

func solvedFields() foamdict.List {
	return foamdict.List{foamdict.Word(pressureField), foamdict.Word(velocityField)}
}

func residualMonitor() foamdict.Dict {
	return eachIteration(functionObject("solverInfo", "utilityFunctionObjects")).With("fields", solvedFields())
}

func openingMonitor(patch study.PatchID, operation, field foamdict.Word) foamdict.Dict {
	return eachIteration(functionObject("surfaceFieldValue", "fieldFunctionObjects")).
		With("regionType", foamdict.Word("patch")).
		With("name", foamdict.Word(patch)).
		With("operation", operation).
		With("fields", foamdict.List{field}).
		With("writeFields", foamdict.Switch(false))
}

// wallForce gives newtons, because rhoInf changes the kinematic pressure back.
func wallForce(fluid study.Fluid) foamdict.Dict {
	return eachIteration(functionObject("forces", "forces")).
		With("patches", allFaces).
		With("rho", foamdict.Word("rhoInf")).
		With("rhoInf", foamdict.Scalar(fluid.DensityKgM3)).
		With("CofR", foamdict.Vector{})
}

// wallSurfaces writes with the fields, and thus also at the last iteration.
func wallSurfaces() foamdict.Dict {
	walls := entryType("patch").With("patches", allFaces).With("interpolate", foamdict.Switch(true))
	return functionObject("surfaces", "sampling").
		With("writeControl", foamdict.Word("writeTime")).
		With("fields", solvedFields()).
		With("interpolationScheme", foamdict.Word("cellPoint")).
		With("surfaceFormat", foamdict.Word("vtk")).
		With("formatOptions", foamdict.Dict{}.With("vtk", foamdict.Dict{}.With("format", foamdict.Word("ascii")))).
		With("surfaces", foamdict.Dict{}.With("walls", walls))
}
