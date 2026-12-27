// SPDX-License-Identifier: GPL-3.0-or-later

package casegen_test

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"oblikovati.org/flow/flow/casegen"
	"oblikovati.org/flow/flow/domain"
	"oblikovati.org/flow/flow/flowtest"
	"oblikovati.org/flow/flow/study"
)

// updateGolden writes the golden files again: go test ./flow/casegen -update
var updateGolden = flag.Bool("update", false, "write the golden files in testdata")

const (
	blockMeshPath = "system/blockMeshDict"
	snappyPath    = "system/snappyHexMeshDict"
	qualityPath   = "system/meshQualityDict"
)

// pipeMesh gives the mesh input of the usual pipe in the order of use: Assemble,
// Size, FindSeeds.
func pipeMesh(t *testing.T, change func(*study.MeshRequest)) (casegen.Input, casegen.Sizing) {
	t.Helper()
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
	s := flowtest.PipeStudy(snap)
	if change != nil {
		change(&s.Mesh)
	}
	return meshInput(t, s, snap)
}

func meshInput(t *testing.T, s study.Study, snap domain.Snapshot) (casegen.Input, casegen.Sizing) {
	t.Helper()
	surface, err := domain.Assemble(s, snap)
	if err != nil {
		t.Fatal(err)
	}
	size, err := casegen.Size(s, surface, 0.010)
	if err != nil {
		t.Fatal(err)
	}
	seeds, err := domain.FindSeeds(s, snap, size.SurfaceM)
	if err != nil {
		t.Fatal(err)
	}
	return casegen.Input{Study: s, Snapshot: snap, Surface: surface, Seeds: seeds, Ranks: 1}, size
}

func meshFiles(t *testing.T, in casegen.Input, size casegen.Sizing) map[string]string {
	t.Helper()
	files, err := casegen.MeshFiles(in, size)
	if err != nil {
		t.Fatal(err)
	}
	texts := make(map[string]string, len(files))
	for _, f := range files {
		texts[f.Path] = string(f.Content)
	}
	return texts
}

// block gives the text between the braces of the first dictionary with this key.
func block(t *testing.T, text, key string) string {
	t.Helper()
	start := regexp.MustCompile(`(?m)^( *)` + regexp.QuoteMeta(key) + `\n *\{\n`).FindStringSubmatchIndex(text)
	if start == nil {
		t.Fatalf("no dictionary %q in:\n%s", key, text)
	}
	inner, _, closed := strings.Cut(text[start[1]:], "\n"+text[start[2]:start[3]]+"}")
	if !closed {
		t.Fatalf("the dictionary %q has no end", key)
	}
	return inner
}

func wantText(t *testing.T, text string, wanted ...string) {
	t.Helper()
	for _, want := range wanted {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in:\n%s", want, text)
		}
	}
}

func compareGolden(t *testing.T, path string, got []byte) {
	t.Helper()
	if *updateGolden {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("%s is different from the generated file; read the change, then run the test with -update", path)
	}
}

func TestSnappyDictionaryHasLeakPoints(t *testing.T) {
	in, size := pipeMesh(t, nil)
	text := func(p domain.Point) string { return fmt.Sprintf("(%v %v %v)", p[0], p[1], p[2]) }
	wantText(t, meshFiles(t, in, size)[snappyPath],
		"locationInMesh "+text(in.Seeds.Inside)+";",
		"locationsOutsideMesh ("+text(in.Seeds.Outside)+");",
		"setFormat vtk;")
}

func TestCustomInsidePointIsUsedInSnappy(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
	s := flowtest.PipeStudy(snap)
	custom := [3]float64{0.05, 0.001, 0}
	s.InsidePointM = &custom
	in, err := casegen.NewInput(s, snap, 1)
	if err != nil {
		t.Fatalf("NewInput with custom inside point: %v", err)
	}
	made, err := casegen.Generate(in)
	if err != nil {
		t.Fatalf("Generate with custom inside point: %v", err)
	}
	var snappy string
	for _, f := range made.Files {
		if f.Path == snappyPath {
			snappy = string(f.Content)
		}
	}
	wantText(t, snappy, "locationInMesh (0.05 0.001 0);")
	if got := made.Sources["system/snappyHexMeshDict/castellatedMeshControls/locationInMesh"]; got != (study.Source{Kind: study.SourceField, ID: "domain.insidePoint"}) {
		t.Errorf("got locationInMesh source %+v, want domain.insidePoint", got)
	}
	inSolid := [3]float64{0.05, 0.006, 0}
	s.InsidePointM = &inSolid
	if _, err := casegen.NewInput(s, snap, 1); err == nil {
		t.Error("NewInput accepted custom inside point inside solid wall")
	}
}

func TestLidsHaveTypePatchAndNoLayers(t *testing.T) {
	in, size := pipeMesh(t, func(m *study.MeshRequest) { m.Layers = 5 })
	snappy := meshFiles(t, in, size)[snappyPath]
	surfaces, layers := block(t, snappy, "refinementSurfaces"), block(t, snappy, "layers")
	wantText(t, block(t, surfaces, "F0001"), "type wall;", "level (1 1);")
	wantText(t, block(t, surfaces, "L0001"), "type patch;", "level (1 1);")
	wantText(t, block(t, layers, "F0001"), "nSurfaceLayers 5;")
	if strings.Contains(layers, "L000") {
		t.Errorf("a lid has layers:\n%s", layers)
	}
	wantText(t, block(t, block(t, snappy, "geometry"), "F0001"), "name F0001;")
}

// A face that is itself an opening has a lid ID, and no other region is a patch.
func TestFluidBodyUsesTheSameFiles(t *testing.T) {
	snap := flowtest.FluidCylinder(0.010, 0.100, 64)
	s := study.New("S1", "Cylinder")
	s.Domain = study.DomainFluidBody
	s.BindFace("side")
	s.AddOpening("end-0", 0)
	s.AddOpening("end-1", 0)
	in, size := meshInput(t, s, snap)
	snappy := meshFiles(t, in, size)[snappyPath]
	wantText(t, block(t, snappy, "F0001"), "name F0001;")
	if walls, lids := strings.Count(snappy, "type wall;"), strings.Count(snappy, "type patch;"); walls != 1 || lids != 2 {
		t.Fatalf("got %d walls and %d lids, want 1 and 2", walls, lids)
	}
}

// A CAD face can continue its neighbour without a corner. In OpenFOAM v2512, 200 faces
// in the bore of a pipe had patches with an area up to 17 % wrong without this entry.
func TestMesherSnapsToTheEdgesOfSmoothFaces(t *testing.T) {
	in, size := pipeMesh(t, nil)
	wantText(t, block(t, meshFiles(t, in, size)[snappyPath], "snapControls"),
		"explicitFeatureSnap true;", "implicitFeatureSnap false;", "multiRegionFeatureSnap true;")
}

func TestNoLayersSwitchesTheLayerStepOff(t *testing.T) {
	in, size := pipeMesh(t, func(m *study.MeshRequest) { m.Layers = 0 })
	wantText(t, meshFiles(t, in, size)[snappyPath], "addLayers false;")
	in, size = pipeMesh(t, nil)
	wantText(t, meshFiles(t, in, size)[snappyPath], "addLayers true;")
}

// checkMesh reads the quality file, and snappyHexMesh reads the block in its own
// dictionary, because the files have no #include.
func TestQualityLimitsAreEqualInBothFiles(t *testing.T) {
	in, size := pipeMesh(t, nil)
	files := meshFiles(t, in, size)
	_, own, _ := strings.Cut(files[qualityPath], "object meshQualityDict;\n}\n")
	wantText(t, own, fmt.Sprintf("minVol %v;", casegen.MinimumCellVolume(size.SurfaceM)))
	inner := strings.ReplaceAll(block(t, files[snappyPath], "meshQualityControls"), "\n    ", "\n")
	if got := strings.TrimSpace(inner); got == "" || got != strings.TrimSpace(own) {
		t.Fatalf("the limits of snappyHexMesh are\n%s\nand of checkMesh\n%s", got, own)
	}
}

// The mesher finds a point by the cell around it. A point on a face, on a center
// plane, or on a diagonal is in no cell or in the wrong one, also after the cell
// is divided, and then the mesher does not see the leak.
func TestOutsidePointIsInOneBackgroundCellAtEachLevel(t *testing.T) {
	for level := range 7 {
		in, size := pipeMesh(t, func(m *study.MeshRequest) { m.SurfaceLevel = level })
		low := firstVertex(t, meshFiles(t, in, size)[blockMeshPath])
		var at [3]float64 // in background cells
		for axis := range at {
			at[axis] = (in.Seeds.Outside[axis] - low[axis]) / size.BackgroundM
			if !(at[axis] > 1 && at[axis] < 3) {
				t.Errorf("level %d: the outside point is %g cells from the edge of the background mesh, want 1 to 3", level, at[axis])
			}
		}
		for depth := range level + 1 {
			checkClearOfCell(t, level, [3]float64{math.Ldexp(at[0], depth), math.Ldexp(at[1], depth), math.Ldexp(at[2], depth)})
		}
	}
}

// checkClearOfCell wants a distance of 0.025 cells to each face, center plane, and
// diagonal plane of the cells. The smallest distance by design is 1/35.
func checkClearOfCell(t *testing.T, level int, at [3]float64) {
	t.Helper()
	for i := range at {
		j := (i + 1) % 3
		for name, value := range map[string]float64{
			"face or center plane": 2 * at[i], "diagonal down": at[i] - at[j], "diagonal up": at[i] + at[j],
		} {
			if gap := math.Abs(value - math.Round(value)); gap < 0.025 {
				t.Errorf("level %d: the outside point %v is %g cells from a %s of axis %d", level, at, gap, name, i)
			}
		}
	}
}

func firstVertex(t *testing.T, blockMesh string) domain.Point {
	t.Helper()
	found := regexp.MustCompile(`vertices \(\((\S+) (\S+) (\S+)\)`).FindStringSubmatch(blockMesh)
	if found == nil {
		t.Fatalf("no vertices in:\n%s", blockMesh)
	}
	var p domain.Point
	for axis := range p {
		var err error
		if p[axis], err = strconv.ParseFloat(found[axis+1], 64); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

// The measured values are from OpenFOAM v2512 with the files of this package: the
// largest number of cells during the run, and the number in the final mesh.
func TestEstimateIsNearTheRealNumberOfCells(t *testing.T) {
	for _, c := range []struct{ level, across, layers, largest, final int }{
		{0, 12, 3, 67183, 24960},
		{1, 12, 3, 44433, 23004},
		{1, 12, 0, 44433, 11844},
		{6, 12, 3, 41335, 23102},
		{1, 4, 3, 4679, 1563},
		{3, 48, 3, 803919, 470889},
	} {
		_, size := pipeMesh(t, func(m *study.MeshRequest) {
			m.SurfaceLevel, m.CellsAcrossOpening, m.Layers = c.level, c.across, c.layers
		})
		if got := size.EstimatedCells; got < c.largest || got < c.final || got > 3*c.largest {
			t.Errorf("%+v: the estimate is %d cells, want 1 to 3 times the largest number", c, got)
		}
	}
}

func TestMeshFilesRefuseAnInputThatDoesNotFit(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*casegen.Input, *casegen.Sizing)
		want   string
	}{
		"no sizing":             {func(_ *casegen.Input, z *casegen.Sizing) { *z = casegen.Sizing{} }, "background cell of 0 m"},
		"no surface":            {func(in *casegen.Input, _ *casegen.Sizing) { in.Surface.Regions = nil }, "no regions"},
		"outside point too far": {func(in *casegen.Input, _ *casegen.Sizing) { in.Seeds.Outside[1] = -1 }, "outside point"},
		"outside point in part": {func(in *casegen.Input, _ *casegen.Sizing) { in.Seeds.Outside = in.Seeds.Inside }, "outside point"},
		"no inside point":       {func(in *casegen.Input, _ *casegen.Sizing) { in.Seeds.Inside[0] = math.NaN() }, "inside point"},
		"open facets":           {func(in *casegen.Input, _ *casegen.Sizing) { in.Snapshot.Faces[0].Triangles[0][0] = -1 }, "features.obj"},
	} {
		in, size := pipeMesh(t, nil)
		c.change(&in, &size)
		if _, err := casegen.MeshFiles(in, size); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want an error with %q", name, err, c.want)
		}
	}
}
