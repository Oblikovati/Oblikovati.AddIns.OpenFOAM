// SPDX-License-Identifier: GPL-3.0-or-later

package casegen

import (
	"strconv"
	"strings"
)

// Step is one program of the run of a case. A parallel step runs on all ranks.
type Step struct {
	Program  string
	Args     []string
	Parallel bool
}

// The programs of a run. The pipeline and the Allrun file of an export take
// them from here, so that both do the same.
var (
	BlockMesh      = Step{Program: "blockMesh"}
	SnappyHexMesh  = Step{Program: "snappyHexMesh", Args: []string{"-overwrite"}}
	CheckMesh      = Step{Program: "checkMesh"}
	DecomposePar   = Step{Program: "decomposePar", Args: []string{"-force"}}
	SimpleFoam     = Step{Program: "simpleFoam", Parallel: true}
	ReconstructPar = Step{Program: "reconstructPar", Args: []string{"-latestTime"}}
)

// RunSteps are the programs of a run on a number of ranks, in their order.
//
//	steps := casegen.RunSteps(4) // blockMesh, ..., reconstructPar
func RunSteps(ranks int) []Step {
	mesh := []Step{BlockMesh, SnappyHexMesh, CheckMesh}
	if ranks == 1 {
		return append(mesh, SimpleFoam)
	}
	return append(mesh, DecomposePar, SimpleFoam, ReconstructPar)
}

// commandLine is the step as a line of a shell script.
func (s Step) commandLine(ranks int) string {
	words := []string{s.Program}
	if s.Parallel && ranks > 1 {
		words = []string{"mpirun", "-np", strconv.Itoa(ranks), s.Program, "-parallel"}
	}
	return strings.Join(append(words, s.Args...), " ")
}
