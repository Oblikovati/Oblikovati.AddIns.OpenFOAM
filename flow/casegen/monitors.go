// SPDX-License-Identifier: GPL-3.0-or-later

package casegen

import (
	"path"

	"oblikovati.org/flow/flow/foamdict"
	"oblikovati.org/flow/flow/study"
)

// StopFile is the file in the case folder that stops the solver. The solver writes
// its fields and ends. The program that starts the solver removes an old file first.
//
//	err := os.WriteFile(filepath.Join(caseFolder, casegen.StopFile), nil, 0o644)
const StopFile = "FLOW_STOP"

// The names of the monitors and their output files.
const (
	ResidualMonitor  = "residuals"
	ResidualFileName = "solverInfo.dat"
	SurfaceValueFile = "surfaceFieldValue.dat"

	pressureMonitor = "openingPressure_"
	flowMonitor     = "openingFlow_"
	grossMonitor    = "openingGrossFlow_"
)

// LiveSurfaceFolder is the folder under a case where OpenFOAM writes live wall surfaces.
const LiveSurfaceFolder = "postProcessing/surfaces"

// LiveSurfaceFile returns the relative path of the live wall surface VTP file for a write time.
//
//	p := casegen.LiveSurfaceFile("100") // "postProcessing/surfaces/100/walls.vtp"
func LiveSurfaceFile(time string) string {
	return path.Join(LiveSurfaceFolder, time, "walls.vtp")
}

// ResidualFile is the monitor file with one row for each iteration, relative to
// the case folder. The folder 0 is the start time: each run starts a new case.
//
//	tail := foamlog.NewTail(filepath.Join(caseFolder, casegen.ResidualFile))
const ResidualFile = "postProcessing/residuals/0/solverInfo.dat"

// MonitorPath returns the relative path of a monitor file under postProcessing for a start time.
//
//	p := casegen.MonitorPath("residuals", "30", "solverInfo.dat")
func MonitorPath(monitor, startTime, fileName string) string {
	return path.Join("postProcessing", monitor, startTime, fileName)
}

// ResidualFileAt returns the residual monitor file for a solver starting at startTime.
//
//	p := casegen.ResidualFileAt("30") // "postProcessing/residuals/30/solverInfo.dat"
func ResidualFileAt(startTime string) string {
	return MonitorPath(ResidualMonitor, startTime, ResidualFileName)
}

// PressureMonitor is the function-object name for the mean kinematic pressure on an opening.
//
//	name := casegen.PressureMonitor("L0001") // "openingPressure_L0001"
func PressureMonitor(opening study.PatchID) string { return pressureMonitor + string(opening) }

// FlowMonitor is the function-object name for the net volume flow through an opening.
//
//	name := casegen.FlowMonitor("L0001") // "openingFlow_L0001"
func FlowMonitor(opening study.PatchID) string { return flowMonitor + string(opening) }

// GrossFlowMonitor is the function-object name for the unsigned volume flow through an opening.
//
//	name := casegen.GrossFlowMonitor("L0001") // "openingGrossFlow_L0001"
func GrossFlowMonitor(opening study.PatchID) string { return grossMonitor + string(opening) }

// PressureFile is the monitor file with the area mean of the kinematic pressure on
// an opening, relative to the case folder.
//
//	path := filepath.Join(caseFolder, casegen.PressureFile("L0001"))
func PressureFile(opening study.PatchID) string { return openingFile(pressureMonitor, opening) }

// FlowFile is the monitor file with the volume flow in m³/s through an opening,
// relative to the case folder. The flow is above 0 for fluid that leaves.
//
//	path := filepath.Join(caseFolder, casegen.FlowFile("L0001"))
func FlowFile(opening study.PatchID) string { return openingFile(flowMonitor, opening) }

// GrossFlowFile is the monitor file with the sum of the flows in m³/s through an
// opening without their signs, relative to the case folder. It is larger than the amount
// of the flow of FlowFile when fluid goes through the opening in both directions.
//
//	path := filepath.Join(caseFolder, casegen.GrossFlowFile("L0001"))
func GrossFlowFile(opening study.PatchID) string { return openingFile(grossMonitor, opening) }

func openingFile(monitor string, opening study.PatchID) string {
	return MonitorPath(monitor+string(opening), "0", SurfaceValueFile)
}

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
			With(pressureMonitor+string(o.Patch), openingMonitor(o.Patch, "areaAverage", FieldPressure)).
			With(flowMonitor+string(o.Patch), openingMonitor(o.Patch, "sum", "phi")). // above 0 for fluid that leaves
			With(grossMonitor+string(o.Patch), openingMonitor(o.Patch, "sumMag", "phi"))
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
	return foamdict.List{foamdict.Word(FieldPressure), foamdict.Word(FieldVelocity)}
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
		With("surfaceFormat", foamdict.Word("vtp")).
		With("surfaces", foamdict.Dict{}.With("walls", walls))
}
