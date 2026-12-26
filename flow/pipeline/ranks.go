// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"context"
	"io/fs"
	"os"
	"runtime"
	"strings"

	"oblikovati.org/flow/flow/casegen"
)

const (
	freeCores       = 2      // cores that stay for the CAD program and the system
	minCellsPerRank = 10_000 // with less, the exchange between processes costs more than it gains
)

// DefaultRanks is the number of processes of the solver when the user gives none: all
// physical cores but 2, at most 1 for each 10,000 cells, and at least 1. The cells are
// those of the mesh that the solver gets. The mesher has several times as many during
// its run, so casegen.Sizing.EstimatedCells is not the number for this function.
//
//	ranks := pipeline.DefaultRanks(pipeline.PhysicalCores(), report.Mesh.Cells)
func DefaultRanks(physicalCores, meshCells int) int {
	return max(1, min(physicalCores-freeCores, meshCells/minCellsPerRank))
}

// rankRule gives the number of ranks of the solver for the counted cells of the mesh.
type rankRule func(meshCells int) int

// exactly is for a number that the user gave.
func exactly(ranks int) rankRule { return func(int) int { return ranks } }

func upToCores(physicalCores int) rankRule {
	return func(meshCells int) int { return DefaultRanks(physicalCores, meshCells) }
}

// fitRanks decides the number of ranks at the end of the mesh stage. The case has a different
// number until then, because nobody can count the cells before the mesher made them.
func (r *caseRun) fitRanks(context.Context) StageReport {
	ranks := r.rule(r.report.Mesh.Cells)
	if ranks != r.made.Ranks {
		if err := r.writeRanks(ranks); err != nil {
			return faulted("the number of ranks cannot be written into the case", err)
		}
	}
	r.ranks, r.report.Ranks = ranks, ranks
	return StageReport{Outcome: Complete}
}

func (r *caseRun) writeRanks(ranks int) error {
	file, err := casegen.RanksFile(ranks)
	if err != nil {
		return err
	}
	return writeCase(r.folder, []casegen.File{file})
}

// PhysicalCores is the number of physical cores of the computer, but not more than the
// number of logical CPUs of this process. It reads the CPU topology of Linux. With an
// affinity mask on a computer with SMT, the result can thus count logical processors:
// 4 logical CPUs on 2 cores give 4. Other systems have no topology files, and there it
// is runtime.NumCPU(), which counts logical CPUs.
//
//	cores := pipeline.PhysicalCores()
func PhysicalCores() int {
	return usableCores(countCores(os.DirFS("/sys/devices/system/cpu")), runtime.NumCPU())
}

// usableCores limits the cores of the computer to the logical CPUs of the process,
// which an affinity mask can make fewer. found is 0 when there is no topology.
func usableCores(found, logical int) int {
	if found == 0 {
		return logical
	}
	return min(found, logical)
}

// countCores counts the different sets of thread siblings: all logical CPUs of one
// physical core have the same set. A core_id is not sufficient, because it repeats
// in each processor package.
func countCores(cpus fs.FS) int {
	files, err := fs.Glob(cpus, "cpu*/topology/thread_siblings_list")
	if err != nil {
		return 0
	}
	cores := map[string]bool{}
	for _, name := range files {
		if list, err := fs.ReadFile(cpus, name); err == nil {
			cores[strings.TrimSpace(string(list))] = true
		}
	}
	return len(cores)
}
