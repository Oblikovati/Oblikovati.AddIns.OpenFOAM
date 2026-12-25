// SPDX-License-Identifier: GPL-3.0-or-later

package pipeline

import (
	"io/fs"
	"os"
	"runtime"
	"strings"
)

const (
	freeCores       = 2      // cores that stay for the CAD program and the system
	minCellsPerRank = 10_000 // with less, the exchange between processes costs more than it gains
)

// DefaultRanks is the number of processes of a run when the user gives none: all
// physical cores but 2, at most 1 for each 10,000 cells, and at least 1.
//
//	ranks := pipeline.DefaultRanks(pipeline.PhysicalCores(), 250_000)
func DefaultRanks(physicalCores, estimatedCells int) int {
	return max(1, min(physicalCores-freeCores, estimatedCells/minCellsPerRank))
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
