// SPDX-License-Identifier: GPL-3.0-or-later

package flowtest

import (
	"fmt"
	"math"
	"strings"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/study"
)

// PipeIterations is the number of iterations of the scripted solver.
const PipeIterations = 87

// The results of the pipe of PipeInput in OpenFOAM v2512: the mean kinematic
// pressure on the inlet in m²/s² and the volume flow in m³/s.
const (
	PipeInletPressure = 6.9173372614e-05
	PipeFlow          = 1.570796327e-07
)

// completeLog is a log whose program came to its end.
const completeLog = "Create time\n\nEnd\n\n"

// PipeRunner has the scripts of a correct run of PipeStudy on a number of ranks: the
// important lines of the logs and the files that OpenFOAM v2512 wrote. Change its
// Scripts to make a fault.
//
//	runner := flowtest.PipeRunner(4)
func PipeRunner(ranks int) *ScriptedRunner {
	fields := map[string]string{"87/U": "velocity", "87/p": "pressure"}
	return &ScriptedRunner{Scripts: map[string]Script{
		"blockMesh":      {Log: completeLog},
		"snappyHexMesh":  {Log: LayerLog(3, 100), Files: MeshFiles(pipePatches()...)},
		"checkMesh":      {Log: "Mesh stats\n    cells:            23124\n\nMesh OK.\n\nEnd\n\n"},
		"decomposePar":   {Log: completeLog},
		"simpleFoam":     {Log: SolverLog(true), Files: solverFiles(ranks)},
		"reconstructPar": {Log: completeLog, Files: fields},
		"postProcess":    SampleScript([]string{PipePlane}, []string{PipeStreamlines}, []string{PipeWalls}),
	}}
}

// LayerLog is a snappyHexMesh log for a pipe whose bore got a number of the 3
// layers and a part of their thickness. The other faces are outside the fluid.
//
//	log := flowtest.LayerLog(3, 100)
func LayerLog(layers, thicknessPercent float64) string {
	return "patch faces        layers        overall thickness\n" +
		"               target   mesh     [m]       [%]\n" +
		"----- -----    -----    ----     ---       ---\n" +
		fmt.Sprintf("F0001 3720     3        %g        0.00105   %g     \n", layers, thicknessPercent) +
		"F0002 0        3        0        0         0       \n\n" +
		"Finished meshing without any errors\nEnd\n\n"
}

// SolverLog is the log of a parallel solver that came to its end.
//
//	log := flowtest.SolverLog(true)
func SolverLog(converged bool) string {
	log := fmt.Sprintf("Starting time loop\n\nTime = 1\n\nTime = %d\n\n", PipeIterations)
	if converged {
		log += fmt.Sprintf("SIMPLE solution converged in %d iterations\n\n", PipeIterations)
	}
	return log + "End\n\nFinalising parallel run\n"
}

// BoundaryFile is constant/polyMesh/boundary with one patch for each "name faces".
//
//	text := flowtest.BoundaryFile("F0001 3720", "L0001 222")
func BoundaryFile(patches ...string) string {
	var text strings.Builder
	fmt.Fprintf(&text, "FoamFile\n{\n    version     2.0;\n    class       polyBoundaryMesh;\n}\n// * * * //\n\n%d\n(\n", len(patches))
	for _, patch := range patches {
		name, faces, _ := strings.Cut(patch, " ")
		fmt.Fprintf(&text, "    %s\n    {\n        type            wall;\n        inGroups        1(wall);\n        nFaces          %s;\n        startFace       0;\n    }\n", name, faces)
	}
	return text.String() + ")\n\n// *** //\n"
}

// solverFiles has the fields in the case folder for one rank. A parallel run writes
// them in the folders of the ranks.
func solverFiles(ranks int) map[string]string {
	folder := "87/"
	if ranks > 1 {
		folder = "processor0/87/"
	}
	files := map[string]string{
		casegen.ResidualFile: MonitorFile(PipeIterations, 1e-6),
		folder + "U":         "velocity", folder + "p": "pressure",
	}
	for name, content := range OpeningFiles("L0001", PipeInletPressure, -PipeFlow) {
		files[name] = content
	}
	for name, content := range OpeningFiles("L0002", 0, PipeFlow) {
		files[name] = content
	}
	return files
}

// OpeningFiles gives the three monitor files of an opening with values that do not
// change, by path in the case folder. All of the flow has one direction.
//
//	files := flowtest.OpeningFiles("L0001", 6.9e-5, -1.57e-7)
func OpeningFiles(patch study.PatchID, pressure, flow float64) map[string]string {
	return map[string]string{
		casegen.PressureFile(patch):  MonitorFile(PipeIterations, pressure),
		casegen.FlowFile(patch):      MonitorFile(PipeIterations, flow),
		casegen.GrossFlowFile(patch): MonitorFile(PipeIterations, math.Abs(flow)),
	}
}

// MonitorFile is a monitor file with one row for each iteration.
//
//	text := flowtest.MonitorFile(87, 6.9e-5)
func MonitorFile(iterations int, value float64) string {
	var text strings.Builder
	text.WriteString("# Time            \tvalue\n")
	for i := range iterations {
		fmt.Fprintf(&text, "%d                 \t%.10e\n", i+1, value)
	}
	return text.String()
}
