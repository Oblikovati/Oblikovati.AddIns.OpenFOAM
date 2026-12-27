// SPDX-License-Identifier: GPL-3.0-or-later

package casegen_test

import (
	"math"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/study"
)

func TestLocalMeshRefinementInSnappyDict(t *testing.T) {
	in, size := pipeMesh(t, func(m *study.MeshRequest) {
		m.LocalSizes = []study.LocalMeshSize{
			{ID: "M1", Name: "Fine bore", Patches: []study.PatchID{"F0001"}, Level: 3},
		}
	})
	snappy := meshFiles(t, in, size)[snappyPath]
	regions := block(t, block(t, snappy, "refinementSurfaces"), "regions")
	bore := block(t, regions, "F0001")
	outer := block(t, regions, "F0002")
	if !strings.Contains(bore, "level (3 3);") {
		t.Errorf("F0001 region lacks level (3 3):\n%s", bore)
	}
	if !strings.Contains(outer, "level (1 1);") {
		t.Errorf("F0002 region lacks default level (1 1):\n%s", outer)
	}
	wantCell := casegen.SurfaceCellM(in.Study.Mesh, 0.010) / 4
	if got := casegen.LocalCellM(in.Study.Mesh, 0.010, 3); math.Abs(got-wantCell) > 1e-15 {
		t.Errorf("LocalCellM(level=3) = %g, want %g", got, wantCell)
	}
}

func TestLocalMeshIncreasesCellEstimate(t *testing.T) {
	_, base := pipeMesh(t, nil)
	_, finer := pipeMesh(t, func(m *study.MeshRequest) {
		m.LocalSizes = []study.LocalMeshSize{
			{ID: "M1", Name: "Fine bore", Patches: []study.PatchID{"F0001"}, Level: 2},
		}
	})
	if finer.EstimatedCells <= base.EstimatedCells {
		t.Fatalf("local refinement estimated %d cells, want strictly more than base %d", finer.EstimatedCells, base.EstimatedCells)
	}
	_, finest := pipeMesh(t, func(m *study.MeshRequest) {
		m.LocalSizes = []study.LocalMeshSize{
			{ID: "M1", Name: "Finest bore", Patches: []study.PatchID{"F0001"}, Level: 3},
		}
	})
	if finest.EstimatedCells <= finer.EstimatedCells {
		t.Fatalf("level 3 estimated %d cells, want strictly more than level 2 (%d)", finest.EstimatedCells, finer.EstimatedCells)
	}
}

func TestEstimateMemoryBytes(t *testing.T) {
	const base = int64(150 << 20)
	size := casegen.Sizing{Counts: [3]int{60, 10, 10}, EstimatedCells: 100_000}
	got1 := casegen.EstimateMemoryBytes(size, 1)
	want1 := 2500*int64(100_000) + base
	if got1 != want1 {
		t.Errorf("EstimateMemoryBytes(100k, 1) = %d, want %d", got1, want1)
	}
	// With many ranks, solve peak overtakes mesh peak.
	gotMany := casegen.EstimateMemoryBytes(size, 4)
	wantMany := 2000*int64(100_000) + (30<<20)*4 + base
	if gotMany != wantMany {
		t.Errorf("EstimateMemoryBytes(100k, 4) = %d, want %d", gotMany, wantMany)
	}
	// Huge background box dominates mesh peak.
	bgSize := casegen.Sizing{Counts: [3]int{200, 100, 100}, EstimatedCells: 100_000}
	wantBG := 1000*int64(2_000_000) + base
	if gotBG := casegen.EstimateMemoryBytes(bgSize, 1); gotBG != wantBG {
		t.Errorf("EstimateMemoryBytes(bg=2M, 1) = %d, want %d", gotBG, wantBG)
	}
}
