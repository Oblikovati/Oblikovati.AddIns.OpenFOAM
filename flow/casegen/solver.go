// SPDX-License-Identifier: GPL-3.0-or-later

package casegen

import (
	"fmt"
	"slices"

	"oblikovati.org/flow/flow/foamdict"
	"oblikovati.org/flow/flow/study"
)

const (
	// writeDigits is the number of digits in the result files. With less than 6
	// digits the mesher stops, because they do not agree with its mergeTolerance.
	writeDigits = 10
	// checkpointIterations is the usual distance between two written results.
	checkpointIterations = 100
	// linearMargin is the residual target divided by the tolerance of the linear
	// solvers. A linear solver that stops above the target would never reach it.
	linearMargin = 100
)

func solverFiles(in Input) ([]File, error) {
	return renderFiles([]dictionaryFile{
		{"constant", "dictionary", "transportProperties", transportProperties(in.Study.Fluid)},
		{"constant", "dictionary", "turbulenceProperties", foamdict.Dict{}.With("simulationType", foamdict.Word("laminar"))},
		{"system", "dictionary", "controlDict", controlDict(in.Study)},
		decomposition(in.Ranks),
		{"system", "dictionary", "fvSchemes", fvSchemes()},
		{"system", "dictionary", "fvSolution", fvSolution(in.Study)},
	})
}

func transportProperties(fluid study.Fluid) foamdict.Dict {
	return foamdict.Dict{}.
		With("transportModel", foamdict.Word("Newtonian")).
		With("nu", foamdict.Scalar(fluid.KinematicViscosityM2S))
}

func controlDict(s study.Study) foamdict.Dict {
	return foamdict.Dict{}.
		With("application", foamdict.Word("simpleFoam")).
		With("startFrom", foamdict.Word("latestTime")).
		With("startTime", foamdict.Integer(0)).
		With("stopAt", foamdict.Word("endTime")).
		With("endTime", foamdict.Integer(s.Stop.MaxIterations)).
		With("deltaT", foamdict.Integer(1)).
		With("writeControl", foamdict.Word("timeStep")).
		With("writeInterval", foamdict.Integer(checkpointInterval(s.Stop.MaxIterations))).
		With("purgeWrite", foamdict.Integer(2)).
		With("writeFormat", foamdict.Word("ascii")).
		With("writePrecision", foamdict.Integer(writeDigits)).
		With("writeCompression", foamdict.Switch(false)).
		With("timeFormat", foamdict.Word("general")).
		With("timePrecision", foamdict.Integer(writeDigits)).
		With("runTimeModifiable", foamdict.Switch(true)).
		With("functions", monitors(s))
}

// checkpointInterval divides the maximum number of iterations, because the solver
// does not write at endTime itself. Without a near divisor there is only the last
// result.
func checkpointInterval(maxIterations int) int {
	for interval := checkpointIterations; interval < 10*checkpointIterations; interval++ {
		if maxIterations%interval == 0 {
			return interval
		}
	}
	return maxIterations
}

// RanksFile is the only file of a case that depends on the number of ranks. A run that counts the
// cells of its mesh first replaces it before the case is split.
//
//	file, err := casegen.RanksFile(2)
func RanksFile(ranks int) (File, error) {
	if ranks < 1 {
		return File{}, fmt.Errorf("the case is for %d ranks, expected 1 or more", ranks)
	}
	files, err := renderFiles([]dictionaryFile{decomposition(ranks)})
	if err != nil {
		return File{}, err
	}
	return files[0], nil
}

func decomposition(ranks int) dictionaryFile {
	return dictionaryFile{"system", "dictionary", "decomposeParDict", decomposeParDict(ranks)}
}

func decomposeParDict(ranks int) foamdict.Dict {
	return foamdict.Dict{}.
		With("numberOfSubdomains", foamdict.Integer(ranks)).
		With("method", foamdict.Word("scotch"))
}

// fvSchemes has no default for divergence, so that a term without a scheme is an
// error and not a silent choice.
func fvSchemes() foamdict.Dict {
	standard := func(value foamdict.Scheme) foamdict.Dict { return foamdict.Dict{}.With("default", value) }
	return foamdict.Dict{}.
		With("ddtSchemes", standard("steadyState")).
		With("gradSchemes", standard("Gauss linear")).
		With("divSchemes", standard("none").
			With("div(phi,U)", foamdict.Scheme("bounded Gauss linearUpwind grad(U)")).
			With("div((nuEff*dev2(T(grad(U)))))", foamdict.Scheme("Gauss linear"))).
		With("laplacianSchemes", standard("Gauss linear corrected")).
		With("interpolationSchemes", standard("linear")).
		With("snGradSchemes", standard("corrected"))
}

// velocityRelaxation uses the study override when set, otherwise a lower value for a
// total pressure inlet. The pressure there follows from the velocity of the iteration
// before, and with 0.9 each iteration makes the error larger: pipes with Reynolds
// numbers of 190 to 1800 diverged in OpenFOAM v2512. They converged with 0.8, so 0.7
// has some margin.
func velocityRelaxation(s study.Study) float64 {
	if s.Stop.VelocityRelaxation > 0 {
		return s.Stop.VelocityRelaxation
	}
	if slices.ContainsFunc(s.Conditions, func(c study.Condition) bool { return c.Kind == study.ConditionTotalPressureInlet }) {
		return 0.7
	}
	return 0.9
}

// fvSolution uses SIMPLEC, which needs no relaxation of the pressure.
func fvSolution(s study.Study) foamdict.Dict {
	target := foamdict.Scalar(s.Stop.ResidualTarget)
	return foamdict.Dict{}.
		With("solvers", foamdict.Dict{}.
			With(FieldPressure, linearSolver("GAMG", "GaussSeidel", s.Stop.ResidualTarget, 0.05)).
			With(FieldVelocity, linearSolver("smoothSolver", "symGaussSeidel", s.Stop.ResidualTarget, 0.1))).
		With("SIMPLE", foamdict.Dict{}.
			With("consistent", foamdict.Switch(true)).
			With("nNonOrthogonalCorrectors", foamdict.Integer(1)). // the mesh has angles up to 65 degrees
			With("residualControl", foamdict.Dict{}.With(FieldPressure, target).With(FieldVelocity, target))).
		With("relaxationFactors", foamdict.Dict{}.
			With("equations", foamdict.Dict{}.With(FieldVelocity, foamdict.Scalar(velocityRelaxation(s)))))
}

func linearSolver(solver, smoother foamdict.Word, residualTarget, relative float64) foamdict.Dict {
	return foamdict.Dict{}.
		With("solver", solver).
		With("smoother", smoother).
		With("tolerance", foamdict.Scalar(residualTarget/linearMargin)).
		With("relTol", foamdict.Scalar(relative))
}
