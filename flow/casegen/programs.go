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

// The programs of a run. The pipeline and the Allrun file of an export take the
// programs and their arguments from here. Around them each does its own work: the
// pipeline starts from a new case, and Allrun removes the old results first.
var (
	BlockMesh       = Step{Program: "blockMesh"}
	SnappyHexMesh   = Step{Program: "snappyHexMesh", Args: []string{"-overwrite"}}
	CheckMesh       = Step{Program: "checkMesh", Args: []string{"-writeSets", "vtp"}}
	DecomposePar    = Step{Program: "decomposePar", Args: []string{"-force"}}
	DecomposeLatest = Step{Program: "decomposePar", Args: []string{"-force", "-latestTime"}}
	SimpleFoam      = Step{Program: "simpleFoam", Parallel: true}
	ReconstructPar  = Step{Program: "reconstructPar", Args: []string{"-latestTime"}}
)

// RunSteps are the programs of a run on a number of ranks, in their order.
//
//	steps := casegen.RunSteps(4) // blockMesh, ..., reconstructPar
func RunSteps(ranks int) []Step {
	mesh := []Step{BlockMesh, SnappyHexMesh, CheckMesh}
	if !parallelRun(ranks) {
		return append(mesh, SimpleFoam)
	}
	return append(mesh, DecomposePar, SimpleFoam, ReconstructPar)
}

// LoggedSteps are all programs that a run can start, in their order, for a reader of the logs
// who does not know the number of ranks.
//
//	for _, step := range casegen.LoggedSteps() { fmt.Println(pipeline.LogFile(step)) }
func LoggedSteps() []Step { return RunSteps(2) }

// parallelRun is the one rule for a run that splits the case: it needs more than
// one rank.
func parallelRun(ranks int) bool { return ranks > 1 }

// commandLine is the step as a line of a shell script.
func (s Step) commandLine(ranks int) string {
	words := []string{s.Program}
	if s.Parallel && parallelRun(ranks) {
		words = []string{"mpirun", "-np", strconv.Itoa(ranks), s.Program, "-parallel"}
	}
	return strings.Join(append(words, s.Args...), " ")
}
