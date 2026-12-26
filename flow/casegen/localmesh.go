// SPDX-License-Identifier: GPL-3.0-or-later

package casegen

import (
	"math"
	"slices"

	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/study"
)

const (
	baseMemoryBytes   = 150 << 20 // 150 MiB base overhead per run
	meshBytesPerCell  = 2500      // snappyHexMesh peak measured ~2.3-2.4 KB/cell
	bgBytesPerCell    = 1000      // blockMesh peak measured ~0.95 KB/bgCell
	solveBytesPerCell = 2000      // simpleFoam peak measured ~1.7 KB/cell
	solveBytesPerRank = 30 << 20  // MPI per-rank overhead measured ~30 MB/rank
)

// LocalCellM returns the edge length in metres of a surface cell at refinement
// level, computed as BackgroundM / 2^level.
//
//	cellM := casegen.LocalCellM(s.Mesh, 0.010, 2)
func LocalCellM(mesh study.MeshRequest, smallestOpeningM float64, level int) float64 {
	bg := math.Ldexp(SurfaceCellM(mesh, smallestOpeningM), mesh.SurfaceLevel)
	return math.Ldexp(bg, -level)
}

// EstimateMemoryBytes estimates peak memory in bytes for meshing and solving a
// case of size on ranks parallel processes.
//
//	bytes := casegen.EstimateMemoryBytes(size, 4)
func EstimateMemoryBytes(size Sizing, ranks int) int64 {
	bgCells := int64(size.Counts[0]) * int64(size.Counts[1]) * int64(size.Counts[2])
	cells := int64(size.EstimatedCells)
	meshPeak := max(meshBytesPerCell*cells, bgBytesPerCell*bgCells) + baseMemoryBytes
	solvePeak := solveBytesPerCell*cells + solveBytesPerRank*int64(max(ranks, 1)) + baseMemoryBytes
	return max(meshPeak, solvePeak)
}

// patchLevel returns the highest refinement level requested for patch.
func patchLevel(mesh study.MeshRequest, patch study.PatchID) int {
	level := mesh.SurfaceLevel
	for _, ls := range mesh.LocalSizes {
		if slices.Contains(ls.Patches, patch) {
			level = max(level, ls.Level)
		}
	}
	return level
}

// finestCellM returns the smallest surface cell edge across default and local levels.
func finestCellM(mesh study.MeshRequest, surfaceM float64) float64 {
	maxLevel := mesh.SurfaceLevel
	for _, ls := range mesh.LocalSizes {
		maxLevel = max(maxLevel, ls.Level)
	}
	return math.Ldexp(surfaceM, mesh.SurfaceLevel-maxLevel)
}

// extraLocalCells computes the additional refinement band cells for patches
// whose local level exceeds mesh.SurfaceLevel, along with the highest active level.
func extraLocalCells(mesh study.MeshRequest, surface domain.Surface, surfaceM float64) (extra float64, maxLevel int) {
	maxLevel = mesh.SurfaceLevel
	for _, r := range surface.Regions {
		lvl := patchLevel(mesh, r.Patch)
		if lvl <= mesh.SurfaceLevel {
			continue
		}
		maxLevel = max(maxLevel, lvl)
		for l := mesh.SurfaceLevel + 1; l <= lvl; l++ {
			cell := math.Ldexp(surfaceM, mesh.SurfaceLevel-l)
			extra += float64(BandCells) * r.AreaM2 / (cell * cell)
		}
	}
	return extra, maxLevel
}
