# Internal Laminar Flow Engine Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A headless Go engine that takes a flow study and CAD facets, runs unmodified OpenFOAM, and gives a verified pressure drop with an honest outcome.

**Architecture:** A typed study is the only source. Pure functions make a closed surface with one region for each CAD face and then a deterministic case. A runtime provider starts stock OpenFOAM programs as processes, and evidence rules decide the outcome of each stage. The command `flowcase` drives the engine without the host. Plan 2 connects the same packages to the desktop.

**Tech Stack:** Go 1.27, standard library only; OpenFOAM v2606 and v2612 (openfoam.com) as external programs; Docker or Podman as an optional runtime.

**State on 2026-12-25:** all steps are done. `make gate` passes, and `make test-solvers` passes on v2606 (official image) and on v2612 (our own build of the official source tag `OpenFOAM-v2612` in a container, because no official package existed). Run the solver tests on v2612 again when an official package exists.

**Spec:** [docs/features/INDEX.md](../../features/INDEX.md), ADR-0001 to ADR-0009 and ADR-0011 in [docs/adr/](../../adr/), [GLOSSARY.md](../../../GLOSSARY.md)

## Global Constraints

- Module `oblikovati.org/flow`, `go 1.27.0`. In this plan the module has no dependency outside the standard library. Plan 2 adds `oblikovati.org/api v0.171.0`.
- Each `.go` file starts with `// SPDX-License-Identifier: GPL-3.0-or-later`.
- Copy no code from `Oblikovati.AddIns.Elmer` or `Oblikovati.AddIns.CalculiX` (GPL-2.0-only).
- Functions 4–20 lines, files below 500 lines, at most 2 indentation levels, no `any`, public functions have a comment with one example.
- An error message names the value that is wrong and the form that is expected.
- Unit tests use no network, no OpenFOAM, and no container: `CGO_ENABLED=0 go test ./...`. Solver tests have `//go:build solvers`.
- Coverage above 80 %, duplication below 3 %.
- Version window: `2606`, `2612`.
- Case files are in SI units, and lengths are in metres. The host gives centimetres.
- Case files contain no date, no user name, and no absolute path. An equal study gives byte-equal files.
- Programs start with an argument list and never through a shell.
- Patch IDs: `F%04d` for a face, `L%04d` for a lid. An ID is never used again.
- One commit for each task or smaller. Do not squash. End each commit message with the co-author line of the session.

## Review Focus

1. **A case path with a space or a non-ASCII letter** (for example the home folder of a user with a space). OpenFOAM has `allowSpaceInFileName 0` as its default. The user expects a run or a clear message before the run, not a lost folder. → Task 9
2. **A very small part** (1 mm bore). Fixed volume limits refuse good cells. The user expects a mesh as for a large part. → Task 6 and Task 14
3. **A file that the solver writes while we read it.** A half line must not become a wrong number, for example `1.2` from `1.2e-05`. → Task 10
4. **One face with several holes, or a hole in a face with a complex outline.** The lid must close the hole that the user selected, and no other one. → Task 4
5. **A cancel during meshing and an immediate new start.** The user expects one clean run and no two programs in one folder. → Task 12

---

## File Structure

| Path | Responsibility |
|---|---|
| `flow/foamdict/` | Syntax tree and writer for OpenFOAM dictionaries |
| `flow/study/` | Study types, units, JSON envelope, readiness checks |
| `flow/domain/` | Facets, loops, lids, closed surface, STL, fingerprint, inside point |
| `flow/casegen/` | Study and surface to case files and source map |
| `flow/foamrun/` | Runtimes, version window, process start and stop |
| `flow/foamlog/` | Fatal blocks, monitors, mesh tables |
| `flow/vtp/` | Reader for sampled surfaces and lines |
| `flow/pipeline/` | Stages, evidence, outcomes, case store |
| `flow/flowtest/` | Pipe facets and fake runner for tests |
| `cmd/flowcase/` | Command line |
| `solvertest/` | Tests with real OpenFOAM (tag `solvers`) |

Dependency direction: `study → domain → casegen → pipeline → cmd`. The packages `foamdict`, `foamrun`, `foamlog`, and `vtp` import no other package of this module.

---

### Task 1: Module, Gate, and Boundary Test

**Files:**

- Create: `go.mod`, `Makefile`, `.golangci.yml`, `scripts/add-spdx-headers.py`, `boundary/boundary.go`
- Modify: `.gitignore`
- Test: `boundary/boundary_test.go`

**Interfaces:**

- Produces: `make test`, `make lint`, `make spdx`, `make docs-lint`, `make cover`, `make gate` (all of these), `make test-solvers`
- Produces: `boundary.ForeignImports(root string, allowed []string) ([]string, error)`

- [x] **Step 1: Write the failing test**

```go
func TestModuleImportsOnlyStandardLibraryAndItself(t *testing.T) {
	foreign, err := boundary.ForeignImports("..", []string{"oblikovati.org/flow"})
	if err != nil {
		t.Fatal(err)
	}
	if len(foreign) != 0 {
		t.Fatalf("foreign imports %v: expected only the standard library and oblikovati.org/flow", foreign)
	}
}

func TestForeignImportsFindsAThirdPartyPackage(t *testing.T) {
	root := t.TempDir()
	source := "package x\nimport _ \"github.com/acme/y\"\n"
	if err := os.WriteFile(filepath.Join(root, "x.go"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	foreign, _ := boundary.ForeignImports(root, nil)
	if !slices.Equal(foreign, []string{"x.go: github.com/acme/y"}) {
		t.Fatalf("got %v", foreign)
	}
}
```

- [x] **Step 2: Run** `go test ./boundary/`. Expected: FAIL, `undefined: boundary.ForeignImports`
- [x] **Step 3: Implement `ForeignImports`** with `go/parser` (`ImportsOnly`). A standard package has no dot in its first path element. Skip `reference/` and `build/`. Results are sorted.
- [x] **Step 4: Write the Makefile targets.** `cover` fails below 80 % for `./flow/...`, and passes with a message while no package exists there. `lint` has the `dupl` linter for the duplication limit. `test-solvers` fails with a message while `solvertest/` does not exist. `spdx` runs the script with `--check` and the GPL-3.0-or-later text. Add `/reference/`, `/build/`, `/include/`, and `*.wasm` to `.gitignore`.
- [x] **Step 5: Run** `make gate`. Expected: PASS
- [x] **Step 6: Commit** `build: add the module, the local gate, and the import boundary test`

---

### Task 2: Dictionary Writer

**Files:**

- Create: `flow/foamdict/tree.go`, `flow/foamdict/render.go`
- Test: `flow/foamdict/render_test.go`

**Interfaces:**

- Produces:

```go
type Value interface{ emit(w *emitter) error }
type Word string          // checked: no white space, quote, ';', '{', '}', '(', ')', '$', '#', '/'
type Text string          // written with quotes; refuses '"', line breaks, '$', and '#'
type Scalar float64       // refuses NaN and Inf
type Integer int
type Switch bool          // true, false
type Vector [3]float64
type List []Value
type Sequence []Value      // values with spaces between them: hex (0 1 2 3 4 5 6 7) (10 10 10) simpleGrading (1 1 1)
type Scheme string         // "bounded Gauss linearUpwind grad(U)": letters, digits, space, and . , _ - with balanced ( )
type Dimensioned struct{ Dimensions [7]int; Value Value }
type Uniform struct{ Value Value }
type Entry struct{ Key string; Value Value } // Key: as Word, and also ',' and balanced ( ), for example div(phi,U)
type Dict struct{ Entries []Entry }

func (d Dict) With(key string, value Value) Dict   // returns a copy with one more entry
func Render(class, object string, root Dict) ([]byte, error)
```

- [x] **Step 1: Write the failing tests**

```go
func TestRenderWritesNestedEntriesInOrder(t *testing.T) {
	root := foamdict.Dict{}.
		With("dimensions", foamdict.Word("dimless")).
		With("walls", foamdict.Dict{}.With("type", foamdict.Word("noSlip"))).
		With("point", foamdict.Vector{0.1, 0, -2e-7})
	got, err := foamdict.Render("dictionary", "sample", root)
	if err != nil {
		t.Fatal(err)
	}
	want := "FoamFile\n{\n    version 2.0;\n    format ascii;\n    class dictionary;\n    object sample;\n}\n" +
		"dimensions dimless;\nwalls\n{\n    type noSlip;\n}\npoint (0.1 0 -2e-07);\n"
	if string(got) != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestRenderRefusesValuesThatChangeTheStructure(t *testing.T) {
	for _, bad := range []foamdict.Value{
		foamdict.Word("a;b"), foamdict.Word("#calc"), foamdict.Word(""), foamdict.Text("x\"y"),
		foamdict.Text("${HOME}"), foamdict.Scalar(math.NaN()), foamdict.Scalar(math.Inf(1)),
	} {
		if _, err := foamdict.Render("dictionary", "x", foamdict.Dict{}.With("k", bad)); err == nil {
			t.Errorf("value %#v: expected an error", bad)
		}
	}
}
```

Add `TestRenderRefusesADuplicateKey`: the error text contains the key and `duplicate`. Add `TestUniformVectorField`: `Uniform{Vector{1, 0, 0}}` gives `uniform (1 0 0)`. Add `TestSchemeEntry`: key `div(phi,U)` with `Scheme("bounded Gauss linearUpwind grad(U)")` gives `div(phi,U) bounded Gauss linearUpwind grad(U);`, and `Scheme("grad(U")` and `Scheme("a;b")` are errors. Add `TestDictInAList`: a `Dict` in a `List` is written with its braces.

- [x] **Step 2: Run** `go test ./flow/foamdict/`. Expected: FAIL, undefined types
- [x] **Step 3: Implement the types and `Render`.** Numbers use `strconv.FormatFloat(v, 'g', -1, 64)`, so that text is equal on all platforms.
- [x] **Step 4: Run the tests.** Expected: PASS
- [x] **Step 5: Commit** `feat(foamdict): write dictionaries from a checked syntax tree`

---

### Task 3: Study Model, Units, and Readiness

**Files:**

- Create: `flow/study/study.go`, `flow/study/quantity.go`, `flow/study/envelope.go`, `flow/study/readiness.go`
- Test: one `_test.go` file for each

**Interfaces:**

- Produces:

```go
const EnvelopeFormat = 1

type PatchID string
type DomainKind string    // DomainInternal = "internal", DomainFluidBody = "fluidBody"
type ConditionKind string // "flowRateInlet", "velocityInlet", "totalPressureInlet",
                          // "pressureOutlet", "slipWall", "movingWall"

type Quantity struct{ Value float64; Unit string }
func (q Quantity) In(dimension Dimension) (float64, error) // value in SI
type Dimension int // Velocity, VolumeFlow, Pressure, Length

type Fluid struct{ Name string; DensityKgM3, KinematicViscosityM2S float64 }
type Opening struct{ Patch PatchID; FaceKey string; Loop int } // Loop 0: the face itself is the opening
type PatchBinding struct{ Patch PatchID; FaceKey string }
type Condition struct{ ID string; Kind ConditionKind; Patch PatchID; Value Quantity; Direction [3]float64 }
type MeshRequest struct{ CellsAcrossOpening, SurfaceLevel, Layers, MaxCells int; LayerGrowth float64 }
type StopRules struct{ MaxIterations, StableWindow int; ResidualTarget, StableTolerance float64 }
type Study struct {
	Format int; ID, Name string; Domain DomainKind; Fluid Fluid
	Faces []PatchBinding; Openings []Opening; Conditions []Condition
	Mesh MeshRequest; Stop StopRules; NextFace, NextLid int
}

func New(id, name string) Study
func (s *Study) BindFace(faceKey string) PatchID          // returns the present ID when the key is known
func (s *Study) AddOpening(faceKey string, loop int) PatchID
func (s *Study) RemoveOpening(patch PatchID)
func Encode(s Study) ([]byte, error)
func Decode(raw []byte) (Study, error)
func (s Study) Digest() string                            // SHA-256 of the encoded study, hex

type Finding struct{ Code, Target, Message string }
func Check(s Study) []Finding                             // sorted by Code, then Target
```

- Defaults of `New`: `CellsAcrossOpening 12`, `SurfaceLevel 1`, `Layers 3`, `LayerGrowth 1.2`, `MaxCells 2000000`, `MaxIterations 2000`, `StableWindow 50`, `ResidualTarget 1e-6`, `StableTolerance 1e-3`.
- Codes: `fluid.missing`, `opening.tooFew`, `condition.missing`, `condition.duplicate`, `condition.unknownPatch`, `condition.unit`, `pressure.noReference`, `mesh.range`, `regime.turbulent`.

- [x] **Step 1: Write the failing tests**

```go
func TestQuantityConvertsUserUnits(t *testing.T) {
	cases := []struct {
		q    study.Quantity
		dim  study.Dimension
		want float64
	}{
		{study.Quantity{Value: 6, Unit: "l/min"}, study.VolumeFlow, 1e-4},
		{study.Quantity{Value: 2, Unit: "bar"}, study.Pressure, 2e5},
		{study.Quantity{Value: 1, Unit: "psi"}, study.Pressure, 6894.757293168},
		{study.Quantity{Value: 36, Unit: "km/h"}, study.Velocity, 10},
		{study.Quantity{Value: 25.4, Unit: "mm"}, study.Length, 0.0254},
	}
	for _, c := range cases {
		got, err := c.q.In(c.dim)
		if err != nil || math.Abs(got-c.want) > 1e-12*math.Abs(c.want) {
			t.Errorf("%v: got %v, %v; want %v", c.q, got, err, c.want)
		}
	}
	if _, err := (study.Quantity{Value: 1, Unit: "bar"}).In(study.Velocity); err == nil {
		t.Error("bar as a velocity: expected an error")
	}
}

func TestPatchIDIsNeverUsedAgain(t *testing.T) {
	s := study.New("S1", "Pipe")
	first := s.AddOpening("face-a", 1)
	s.RemoveOpening(first)
	if second := s.AddOpening("face-a", 1); first != "L0001" || second != "L0002" {
		t.Fatalf("got %s then %s, want L0001 then L0002", first, second)
	}
}

func TestDecodeRefusesANewerFormat(t *testing.T) {
	_, err := study.Decode([]byte(`{"format":2,"id":"S1"}`))
	if err == nil || !strings.Contains(err.Error(), "format 2") || !strings.Contains(err.Error(), "1") {
		t.Fatalf("got %v, want an error that names format 2 and format 1", err)
	}
}
```

Add `TestEncodeDecodeKeepsTheStudy` (`reflect.DeepEqual`) and `TestCheck`: a table with one study for each code above and one complete study with zero findings. `pressure.noReference` is a study in which no opening has a pressure condition. `regime.turbulent` is a flow-rate or velocity inlet whose Reynolds number is above 2000. `Check` has no geometry, so this code comes from `func CheckRegime(s Study, hydraulicDiameterM map[PatchID]float64, areaM2 map[PatchID]float64) []Finding`. Test it with water (`1e-6 m²/s`), D = 10 mm: 0.1 m/s (Re 1000) gives no finding, and 1 m/s (Re 10000) gives one.

- [x] **Step 2: Run** `go test ./flow/study/`. Expected: FAIL, undefined types
- [x] **Step 3: Implement the package.** `Decode` refuses unknown fields and formats above `EnvelopeFormat`.
- [x] **Step 4: Run the tests.** Expected: PASS
- [x] **Step 5: Commit** `feat(study): add the typed flow study with units and readiness checks`

---

### Task 4: Closed Surface from CAD Facets

**Files:**

- Create: `flow/domain/facets.go`, `flow/domain/loops.go`, `flow/domain/lid.go`, `flow/domain/surface.go`, `flow/domain/stl.go`, `flow/flowtest/pipe.go`
- Test: one `_test.go` file for each `domain` file

**Interfaces:**

- Consumes: `study.Study`, `study.PatchID` (Task 3)
- Produces:

```go
type Point [3]float64 // metres
type Face struct{ Key string; Vertices []Point; Triangles [][3]int }
type Snapshot struct{ BodyKey string; Faces []Face }

func FromCentimetres(bodyKey string, faces []Face) Snapshot
func (s Snapshot) Fingerprint() string                    // SHA-256 of keys, vertices, and triangles
func BoundaryLoops(f Face) ([][]int, error)               // loop 0 is the outer loop; then by area, largest first
func LidForLoop(f Face, loop int) (Face, error)           // normal has the direction of the face normal
type Region struct{ Patch study.PatchID; Triangles [][3]Point; AreaM2 float64 }
type Surface struct{ Regions []Region; Min, Max Point }
func Assemble(s study.Study, snap Snapshot) (Surface, error) // a face without a patch ID is an error
func WriteSTL(w io.Writer, s Surface) error               // one "solid <PatchID>" block for each region
func WriteFeatureOBJ(w io.Writer, snap Snapshot) error    // boundary loops of all faces as lines
func Area(f Face) float64                                 // m²
func HydraulicDiameter(lid Face) float64                  // 4 * area / perimeter

// flowtest
func PipeSnapshot(innerDiameterM, outerDiameterM, lengthM float64, segments int) domain.Snapshot
// Face keys: "bore", "outer", "end-0" (x = 0), "end-1" (x = length). Axis is x.
func FluidCylinder(diameterM, lengthM float64, segments int) domain.Snapshot // "side", "end-0", "end-1"
```

- [x] **Step 1: Write the failing tests**

```go
func TestLidClosesTheBoreOfThePipe(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
	end := snap.Faces[slices.IndexFunc(snap.Faces, func(f domain.Face) bool { return f.Key == "end-1" })]
	loops, err := domain.BoundaryLoops(end)
	if err != nil || len(loops) != 2 {
		t.Fatalf("got %d loops, %v; want 2", len(loops), err)
	}
	lid, err := domain.LidForLoop(end, 1)
	if err != nil {
		t.Fatal(err)
	}
	// Area of a regular polygon with 64 corners on a radius of 5 mm.
	want := 0.5 * 64 * 0.005 * 0.005 * math.Sin(2*math.Pi/64)
	if got := domain.Area(lid); math.Abs(got-want) > 1e-12 {
		t.Fatalf("lid area %g, want %g", got, want)
	}
	for _, v := range lid.Vertices {
		if !slices.Contains(end.Vertices, v) {
			t.Fatalf("lid vertex %v is not a vertex of the face", v)
		}
	}
}
```

Add these tests:

- `TestSelectedHoleOnly`: a square plate face with three round holes of radius 1, 2, and 3 mm. `LidForLoop(face, 2)` has the area of the 2 mm hole within `1e-12 m²`, and its center is the center of that hole.
- `TestLidOfAConcaveLoop`: an L-shaped hole (3 squares of 1 mm) gives an area of `3e-6 m²`, and no triangle is outside the loop.
- `TestLidRefusesACurvedLoop`: a loop on a cylinder side gives an error that contains `not flat` and the distance. The limit is `1e-3` of the loop size.
- `TestLoopsRefuseAnEdgeWithThreeTriangles`: the error names the edge.
- `TestAssembleGivesOneRegionForEachFace`: pipe with two openings gives regions `F0001`–`F0004`, `L0001`, `L0002`. The area of each region is equal to the area of its face.
- `TestFaceAsOpeningOfAFluidBody`: `FluidCylinder` with two openings of loop 0 gives the regions `F0001`, `L0001`, and `L0002`, and no second region for an end face.
- `TestAssembleNamesAMissingFaceKey`: a bound key that is not in the snapshot gives an error with the key and the patch ID.
- `TestFingerprintChangesOnlyWithGeometry`: an equal snapshot gives an equal digest. One vertex moved by 1 µm gives a different digest.
- `TestSTLHasNamedSolids`: the text has `solid F0001` and `endsolid F0001`, and two writes are byte-equal.

- [x] **Step 2: Run** `go test ./flow/domain/`. Expected: FAIL, undefined functions
- [x] **Step 3: Implement.** A boundary edge is used by exactly one triangle. Join vertices by index, and by equal coordinates when the face repeats a vertex. Triangulate the lid with ear clipping on the plane of the loop. Orientation tests use the sign of the cross product. A zero area ear is skipped and is an error only if no other ear exists.
- [x] **Step 4: Run the tests.** Expected: PASS
- [x] **Step 5: Commit** `feat(domain): close openings and keep one region for each CAD face`

---

### Task 5: Inside and Outside Points

**Files:**

- Create: `flow/domain/seed.go`
- Test: `flow/domain/seed_test.go`

**Interfaces:**

- Consumes: Task 4 types
- Produces: `func WindingNumber(p Point, faces []Face) float64`; `type Seeds struct{ Inside, Outside Point }`; `func FindSeeds(s study.Study, snap Snapshot, cellM float64) (Seeds, error)`

- [x] **Step 1: Write the failing tests**

```go
func TestSeedsOfAPipeAreInTheBoreAndOutsideThePart(t *testing.T) {
	snap := flowtest.PipeSnapshot(0.010, 0.014, 0.100, 64)
	seeds, err := domain.FindSeeds(flowtest.PipeStudy(snap), snap, 0.0008)
	if err != nil {
		t.Fatal(err)
	}
	p := seeds.Inside
	if r := math.Hypot(p[1], p[2]); r >= 0.005 || p[0] <= 0 || p[0] >= 0.100 {
		t.Fatalf("inside point %v: expected a point in the bore", p)
	}
	if w := domain.WindingNumber(p, snap.Faces); math.Abs(w) > 1e-6 {
		t.Fatalf("winding number %g in the bore, want 0", w)
	}
	if o := seeds.Outside; o[0] >= 0 || o[1] >= -0.007 || o[2] >= -0.007 {
		t.Fatalf("outside point %v: expected a point below the minimum corner", o)
	}
}
```

Add `TestSeedOfAFluidBody` (winding number is 1 within `1e-6`), `TestSeedsRefuseABlockedOpening` (a solid plate 0.1 mm behind the lid, 0.1 mm thick, gives an error that names the opening, although the bore continues behind the plate), and `flowtest.PipeStudy(snap) study.Study`: water (998.2 kg/m³, 1e-6 m²/s), `end-0` loop 1 with `flowRateInlet 0.00942477796 l/min`, `end-1` loop 1 with `pressureOutlet 0 Pa`.

- [x] **Step 2: Run** `go test ./flow/domain/ -run Seed`. Expected: FAIL, undefined: FindSeeds
- [x] **Step 3: Implement.** The winding number is the sum of the solid angles of the triangles (Van Oosterom–Strackee) divided by 4π. For an internal domain, start at the lid center and go against the face normal by 0.25, 0.5, and 1 times the hydraulic diameter. Take the first point with an absolute winding number below 0.5 a distance to all facets of at least one cell, and no facet between it and the lid center. Add an offset of `(0.137, 0.211, 0.173) × cellM × 0.1`, so that the point is not on a cell face. `cellM` is the surface cell. The outside point is the minimum corner minus 1.5 background cells (`cellM × 2^SurfaceLevel`).
- [x] **Step 4: Run the tests.** Expected: PASS
- [x] **Step 5: Commit** `feat(domain): find proven inside and outside points`

---

### Task 6: Mesh Dictionaries

**Files:**

- Create: `flow/casegen/casefiles.go`, `flow/casegen/sizing.go`, `flow/casegen/background.go`, `flow/casegen/snappy.go`, `flow/casegen/quality.go`
- Test: `flow/casegen/sizing_test.go`, `flow/casegen/mesh_test.go`, `flow/casegen/testdata/pipe/` (golden files)

**Interfaces:**

- Consumes: Tasks 2–5
- Produces:

```go
type File struct{ Path string; Content []byte }        // Path is relative and uses '/'
type SourceMap map[string]string                       // "0/U/boundaryField/F0003" → condition ID or patch ID
type Case struct{ Files []File; Sources SourceMap }
type Input struct{ Study study.Study; Snapshot domain.Snapshot; Surface domain.Surface; Seeds domain.Seeds; Ranks int }

type Sizing struct{ BackgroundM, SurfaceM, FirstLayerM float64; Counts [3]int; EstimatedCells int }
func Size(s study.Study, surface domain.Surface, smallestOpeningM float64) (Sizing, error)
func MinimumCellVolume(cellM float64) float64
func MeshFiles(in Input, size Sizing) ([]File, error)
```

- [x] **Step 1: Write the failing tests**

```go
func TestSizeFollowsTheOpeningAndNotThePart(t *testing.T) {
	surface := domain.Surface{Min: domain.Point{0, -0.007, -0.007}, Max: domain.Point{0.1, 0.007, 0.007}}
	size, err := casegen.Size(study.New("S1", "Pipe"), surface, 0.010)
	if err != nil {
		t.Fatal(err)
	}
	// 12 cells across 10 mm at surface level 1: the background cell is two times the surface cell.
	if math.Abs(size.SurfaceM-0.010/12) > 1e-15 || math.Abs(size.BackgroundM-0.010/6) > 1e-15 {
		t.Fatalf("got %+v", size)
	}
}

func TestQualityLimitsScaleWithTheCell(t *testing.T) {
	large := casegen.MinimumCellVolume(1e-3)
	small := casegen.MinimumCellVolume(1e-5)
	if ratio := large / small; math.Abs(ratio-1e6) > 1 {
		t.Fatalf("volume ratio %g for a length ratio of 100, want 1e6", ratio)
	}
	if small >= 1e-15 {
		t.Fatalf("limit %g is not below a cell of (10 um)^3", small)
	}
}
```

Add these tests:

- `TestSizeRefusesMoreThanMaxCells`: the error has the estimate and the limit.
- `TestMeshFilesOfThePipe`: compare with the golden files. Paths: `constant/triSurface/domain.stl`, `constant/triSurface/features.obj`, `system/blockMeshDict`, `system/snappyHexMeshDict`, `system/meshQualityDict`. `snappyHexMesh` reads the OBJ edge file directly, so the case needs no feature extraction.
- `TestSnappyDictionaryHasLeakPoints`: `locationInMesh` is the inside point, and `locationsOutsideMesh` has the outside point.
- `TestLidsHaveTypePatchAndNoLayers`: `L0001` has `patchInfo` type `patch` and no entry in `layers`. `F0001` has type `wall` and the layer count of the study.

- [x] **Step 2: Run** `go test ./flow/casegen/`. Expected: FAIL, undefined functions
- [x] **Step 3: Implement.** `SurfaceM = smallestOpeningM / CellsAcrossOpening`. `BackgroundM = SurfaceM × 2^SurfaceLevel`. The box is the surface box plus a margin in background cells: 3 + 1/3, 3 + 1/5, and 3 + 1/7 on the low sides of x, y, and z, and 3 or more on the high sides, because the counts are whole numbers. With exactly 3 cells on a low side, the outside point is in the center of a cell and, after a refinement, on a face. `MinimumCellVolume(h) = 1e-4 × h³`. Write each entry of the quality dictionary, and use no `#include`. Layers have relative sizes: `finalLayerThickness 0.5`, `minThickness 0.1`. Write `setFormat vtk`, so that the leak path has a format that Task 11 can read or that a small VTK line reader can read.
- [x] **Step 4: Run the tests, and read the golden files against** `reference/OpenFOAM/etc/caseDicts/mesh/generation/snappyHexMeshDict.cfg`. Expected: PASS, and each entry name exists upstream
- [x] **Step 5: Commit** `feat(casegen): generate the mesh dictionaries with limits from the cell size`

---

### Task 7: Fields, Solver, Monitors, and Source Map

**Files:**

- Create: `flow/casegen/fields.go`, `flow/casegen/solver.go`, `flow/casegen/monitors.go`, `flow/casegen/generate.go`
- Test: `flow/casegen/fields_test.go`, `flow/casegen/generate_test.go`

**Interfaces:**

- Consumes: Task 6
- Produces: `flowtest.PipeInput() casegen.Input` (`PipeSnapshot(0.010, 0.014, 0.100, 64)`, `PipeStudy`, condition IDs `inlet` and `outlet`, 4 ranks); `func Generate(in Input) (Case, error)`; `func KinematicPressure(pa, densityKgM3 float64) float64`; `func PressurePa(kinematic, densityKgM3 float64) float64`; `const StopFile = "FLOW_STOP"`

Boundary entries (all other patches are `noSlip` and `zeroGradient`):

| Condition | `U` | `p` |
|---|---|---|
| `flowRateInlet` | `flowRateInletVelocity`, `volumetricFlowRate` | `zeroGradient` |
| `velocityInlet` | `surfaceNormalFixedValue`, `refValue` negative | `zeroGradient` |
| `totalPressureInlet` | `pressureInletOutletVelocity` | `totalPressure`, `p0` kinematic |
| `pressureOutlet` | `inletOutlet`, `inletValue (0 0 0)` | `fixedValue`, kinematic |
| `slipWall` | `slip` | `slip` |
| `movingWall` | `fixedValue`, speed × unit direction. If the speed is not 0, the direction must be along each part of the face (F05.2), else `condition.notTangent` | `zeroGradient` |

- [x] **Step 1: Write the failing tests**

```go
func TestErrorPathLeadsToTheCondition(t *testing.T) {
	got, err := casegen.Generate(flowtest.PipeInput())
	if err != nil {
		t.Fatal(err)
	}
	if id := got.Sources["0/U/boundaryField/L0001"]; id != "inlet" {
		t.Fatalf("source of L0001 is %q, want the condition \"inlet\"", id)
	}
	if id := got.Sources["0/p/boundaryField/F0001"]; id != "F0001" {
		t.Fatalf("source of the default wall is %q, want the patch ID", id)
	}
}

func TestPressureGoesToTheCaseAsKinematicValue(t *testing.T) {
	if got := casegen.KinematicPressure(998.2, 998.2); got != 1 {
		t.Fatalf("got %g, want 1", got)
	}
	if got := casegen.PressurePa(casegen.KinematicPressure(2e5, 998.2), 998.2); math.Abs(got-2e5) > 1e-9 {
		t.Fatalf("round trip gave %g, want 2e5", got)
	}
}
```

Add these tests:

- `TestGenerateIsDeterministic`: 20 calls give byte-equal files in the same order, and no file has the host name, the user name, or the current year.
- `TestEachConditionKind`: a table with the entries of the table above.
- `TestControlDictionaryHasTheLiveChannel`: function objects `residuals` (`solverInfo`), `openingPressure_<ID>` and `openingFlow_<ID>` (`surfaceFieldValue`), `wallForce` (`forces`, `rho rhoInf`, all face patches with the pattern `"F.*"`, because faces outside the fluid give no patch), `surfaces` (VTK, ASCII), and `stop` (`abort`, file `FLOW_STOP`, action `writeNow`). `runTimeModifiable` is `true`, and `startFrom` is `latestTime`.
- `TestGenerateRefusesAStudyWithFindings`: the error lists the codes from `study.Check` and `study.CheckRegime`.

- [x] **Step 2: Run** `go test ./flow/casegen/`. Expected: FAIL, undefined: Generate
- [x] **Step 3: Implement.** Use `simpleFoam`, `simulationType laminar`, SIMPLEC (`consistent yes`, `U` 0.9), `bounded Gauss linearUpwind grad(U)`, `GAMG` for `p`, and `smoothSolver` for `U`. `residualControl` is the residual target of the study. `decomposeParDict` uses `scotch`.
- [x] **Step 4: Run the tests.** Expected: PASS
- [x] **Step 5: Commit** `feat(casegen): generate fields, solver settings, monitors, and the source map`

---

### Task 8: Runtimes and Version Window

**Files:**

- Create: `flow/foamrun/version.go`, `flow/foamrun/runtime.go`, `flow/foamrun/native.go`, `flow/foamrun/container.go`, `flow/foamrun/discover.go`
- Test: one `_test.go` file for each

**Interfaces:**

- Produces:

```go
type Version struct{ API, Patch int }
func ParseAPIInfo(raw []byte) (Version, error)            // "api=2612\npatch=0\n"
type Window []int
var TestedWindow = Window{2606, 2612}
func (w Window) Accept(v Version) error

type Request struct{ RunName, CaseDir, Program string; Args []string; Ranks int }
type ProcessSpec struct{ Argv []string; Dir string; StopArgv []string } // StopArgv is empty for a native run
type Runtime interface {
	Label() string
	Version() Version
	Process(r Request) (ProcessSpec, error)
}
type SystemProbe interface { // the only access to the computer
	Env(name string) string
	Glob(pattern string) []string
	ReadFile(path string) ([]byte, error)
	Output(ctx context.Context, argv ...string) ([]byte, error)
}
type ContainerConfig struct{ Engine, Image, Launcher string; UID, GID int; Version Version }
func NewNative(root string, v Version) Runtime
func NewContainer(c ContainerConfig) Runtime
func Discover(ctx context.Context, probe SystemProbe, setting string) []Runtime
```

- [x] **Step 1: Write the failing tests**

```go
func TestNativeParallelCommand(t *testing.T) {
	native := foamrun.NewNative("/opt/openfoam2612", foamrun.Version{API: 2612})
	got, err := native.Process(foamrun.Request{CaseDir: "/cases/s1", Program: "simpleFoam", Ranks: 4})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/opt/openfoam2612/etc/openfoam", "mpirun", "-np", "4", "simpleFoam", "-parallel"}
	if !slices.Equal(got.Argv, want) || got.Dir != "/cases/s1" {
		t.Fatalf("got %+v", got)
	}
}

func TestContainerRunsAsTheUserWithoutNetwork(t *testing.T) {
	c := foamrun.NewContainer(foamrun.ContainerConfig{
		Engine: "docker", Image: "opencfd/openfoam-run:2606", Launcher: "/usr/lib/openfoam/openfoam2606/etc/openfoam",
		UID: 1000, GID: 1000, Version: foamrun.Version{API: 2606}})
	got, _ := c.Process(foamrun.Request{RunName: "flow-s1-solve", CaseDir: "/cases/s1", Program: "checkMesh", Ranks: 1})
	want := []string{"docker", "run", "--rm", "--name", "flow-s1-solve", "--user", "1000:1000", "--network", "none",
		"-e", "HOME=/work", "-v", "/cases/s1:/work", "-w", "/work", "--entrypoint", "/usr/lib/openfoam/openfoam2606/etc/openfoam",
		"opencfd/openfoam-run:2606", "checkMesh"}
	if !slices.Equal(got.Argv, want) {
		t.Fatalf("got  %q\nwant %q", got.Argv, want)
	}
	if !slices.Equal(got.StopArgv, []string{"docker", "stop", "-t", "10", "flow-s1-solve"}) {
		t.Fatalf("stop command %q", got.StopArgv)
	}
}
```

Add these tests:

- `TestWindow`: 2606 and 2612 pass. 2512 gives an error that contains `2512` and `2606, 2612`.
- `TestParseAPIInfoRefusesOtherLines`: empty text and `api=x` give errors with the text.
- `TestDiscoverOrder` with a named `fakeSystem`: the setting is first, then `WM_PROJECT_DIR`, then package folders (newest API first), then local images. `Discover` never calls `pull`.
- `TestDiscoverNamesFoundationBuild`: a folder without `META-INFO/api-info` is not in the list, and `func Explain(path string, probe SystemProbe) error` contains `openfoam.org`.
- `TestProcessRefusesAProgramOutsideTheList`: the permitted programs are `blockMesh`, `snappyHexMesh`, `checkMesh`, `decomposePar`, `simpleFoam`, `reconstructPar`, `postProcess`. `sh` gives an error.

- [x] **Step 2: Run** `go test ./flow/foamrun/`. Expected: FAIL, undefined types
- [x] **Step 3: Implement.** On the target computers, find the real install folder of the Linux packages and the launcher path in the images, and write them in a comment with the version that you examined. Do not guess them. If a path is different from the test above, correct the test.
- [x] **Step 4: Run the tests.** Expected: PASS
- [x] **Step 5: Commit** `feat(foamrun): find native and container runtimes in the tested window`

---

### Task 9: Process Runner and Stop Ladder

**Files:**

- Create: `flow/foamrun/runner.go`, `flow/foamrun/group_unix.go`, `flow/foamrun/group_windows.go`, `flow/foamrun/casepath.go`
- Test: `flow/foamrun/runner_test.go`, `flow/foamrun/casepath_test.go`

**Interfaces:**

- Consumes: `ProcessSpec` (Task 8)
- Produces:

```go
type StopLadder struct{ Trigger func() error; Grace, KillAfter time.Duration }
type Exit struct{ Code int; StoppedBy string } // "", "trigger", "signal", "kill"
type Runner interface {
	Run(ctx context.Context, spec ProcessSpec, logPath string, ladder StopLadder) (Exit, error)
}
func NewRunner() Runner
func CheckCasePath(path string) error
```

- [x] **Step 1: Write the failing tests.** The test binary is its own child process (the `TestMain` pattern with `FLOW_CHILD=obey|ignore|spawn`).

```go
func TestStopUsesTheTriggerFirst(t *testing.T) {
	exit, elapsed := runChildAndCancel(t, "obey", foamrun.StopLadder{Grace: 5 * time.Second, KillAfter: time.Second})
	if exit.StoppedBy != "trigger" || elapsed > 4*time.Second {
		t.Fatalf("got %+v after %v, want a stop by the trigger", exit, elapsed)
	}
}

func TestStopKillsAChildThatIgnoresEverything(t *testing.T) {
	exit, _ := runChildAndCancel(t, "ignore", foamrun.StopLadder{Grace: 100 * time.Millisecond, KillAfter: 100 * time.Millisecond})
	if exit.StoppedBy != "kill" {
		t.Fatalf("got %+v, want a kill", exit)
	}
}

func TestCasePathWithSpaceIsRefusedByName(t *testing.T) {
	for _, bad := range []string{"/home/Ana Maria/flow", "/home/josé/flow", "/x/a;b", "relative/path"} {
		err := foamrun.CheckCasePath(bad)
		if err == nil || !strings.Contains(err.Error(), bad) {
			t.Errorf("path %q: got %v, want an error that names the path", bad, err)
		}
	}
	if err := foamrun.CheckCasePath("/home/ana/.local/share/oblikovati-flow/S1"); err != nil {
		t.Fatal(err)
	}
}
```

Add `TestStopEndsGrandchildren` (mode `spawn`; after the stop, the process ID of the grandchild does not exist) and `TestLogHasTheCompleteOutput` (1 MB of text from the child is equal in the log file).

- [x] **Step 2: Run** `go test ./flow/foamrun/`. Expected: FAIL, undefined: NewRunner
- [x] **Step 3: Implement.** The child has its own process group (Unix) or job object (Windows). A cancel calls `Trigger`, waits for `Grace`, runs `StopArgv` or sends the end signal to the group, waits for `KillAfter`, and kills the group. `CheckCasePath` permits an absolute path with ASCII letters, digits, and `/._-`, and on Windows also the drive and `\\`.
- [x] **Step 4: Run the tests** with `-race -count=5`. Expected: PASS
- [x] **Step 5: Commit** `feat(foamrun): run programs with a three-step stop`

---

### Task 10: Log and Monitor Readers

**Files:**

- Create: `flow/foamlog/fatal.go`, `flow/foamlog/monitor.go`, `flow/foamlog/meshreport.go`
- Test: one `_test.go` file for each

**Interfaces:**

- Produces:

```go
type Fatal struct{ Kind, Message, File string; Line int }  // Kind: "FATAL ERROR" or "FATAL IO ERROR"
func FindFatal(log io.Reader) (*Fatal, error)              // nil when the log has no fatal block
type Row struct{ Time float64; Values []float64 }
type Tail struct{ /* path and byte offset */ }
func NewTail(path string) *Tail
func (t *Tail) Next() ([]Row, error)                       // new complete rows only
func Columns(path string) ([]string, error)                // names from the "# Time" line
type LayerRow struct{ Patch string; Faces int; Requested, Obtained, ThicknessPercent float64 }
type MeshReport struct{ OK bool; Cells int; FailedChecks []string; Layers []LayerRow }
func ReadCheckMesh(log io.Reader) (MeshReport, error)
func ReadLayers(log io.Reader) ([]LayerRow, error)
func LeakPathFile(log io.Reader) (string, bool)            // from "Dumped leak path to "
func ReadConvergence(log io.Reader) (converged bool, iterations int, err error) // "SIMPLE solution converged in N iterations", else the last "Time = N"
```

- [x] **Step 1: Write the failing tests.** The texts come from the v2512 spike.

```go
const missingEntryLog = `streamLine streams write:
--> FOAM FATAL IO ERROR: (openfoam-2512)
Entry 'axis' not found in dictionary "/work/system/planeB/functions/streams/seedSampleSet"


file: system/planeB/functions/streams/seedSampleSet at line 4.

    From bool Foam::dictionary::readEntry(const Foam::word&, T&) const
End
`

func TestFatalBlockInALogThatEndsNormally(t *testing.T) {
	got, err := foamlog.FindFatal(strings.NewReader(missingEntryLog))
	if err != nil || got == nil {
		t.Fatalf("got %v, %v; want a fatal block", got, err)
	}
	if got.File != "system/planeB/functions/streams/seedSampleSet" || got.Line != 4 ||
		!strings.HasPrefix(got.Message, "Entry 'axis' not found") {
		t.Fatalf("got %+v", got)
	}
}

func TestTailWaitsForTheEndOfTheLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.dat")
	appendText(t, path, "# Time\tareaAverage(L0001) of p\n1\t2.5\n2\t1.2")
	tail := foamlog.NewTail(path)
	first, _ := tail.Next()
	appendText(t, path, "e-05\n")
	second, _ := tail.Next()
	if len(first) != 1 || len(second) != 1 || second[0].Values[0] != 1.2e-05 {
		t.Fatalf("got %v then %v, want one row and then 1.2e-05", first, second)
	}
}

func TestLayerTable(t *testing.T) {
	log := "patch faces        layers        overall thickness\n" +
		"               target   mesh     [m]       [%]\n" +
		"----- -----    -----    ----     ---       ---\n" +
		"F0003 5600     3        3        0.000632  100     \n"
	rows, err := foamlog.ReadLayers(strings.NewReader(log))
	want := []foamlog.LayerRow{{Patch: "F0003", Faces: 5600, Requested: 3, Obtained: 3, ThicknessPercent: 100}}
	if err != nil || !slices.Equal(rows, want) {
		t.Fatalf("got %+v, %v", rows, err)
	}
}
```

Add `TestFatalBlockWithRankPrefix`: lines with `[0]` and `[1]` mixed, message `Cannot find scalar/vector field p`, give one block with this message and no prefix. Add `TestReadConvergence` for the two forms. Add `TestVectorColumns`: `(1 2 3)` in a row gives three values. Add `TestCheckMesh`: `Mesh OK.` gives `OK`, and `Failed 1 mesh checks.` with a line that starts with a space and `***` gives that line in `FailedChecks`.

- [x] **Step 2: Run** `go test ./flow/foamlog/`. Expected: FAIL, undefined functions
- [x] **Step 3: Implement.** Read logs line by line with no limit on the file size. A fatal block starts at `--> FOAM FATAL` and ends at the line that starts with `From`.
- [x] **Step 4: Run the tests.** Expected: PASS
- [x] **Step 5: Commit** `feat(foamlog): read fatal blocks, monitors, and mesh tables`

---

### Task 11: Reader for Sampled Surfaces and Lines

**Files:**

- Create: `flow/vtp/reader.go`, `flow/vtp/measure.go`
- Test: `flow/vtp/reader_test.go`, `flow/vtp/testdata/plane.vtp`, `flow/vtp/testdata/tracks.vtp`

**Interfaces:**

- Produces:

```go
type Field struct{ Name string; Components int; Values []float64; OnCells bool }
type PolyData struct{ Points [][3]float64; Triangles [][3]int; Lines [][]int; Fields []Field }
func Read(r io.Reader) (PolyData, error)                  // ASCII and inline or appended base64 binary
func (p PolyData) Field(name string) (Field, error)
func (p PolyData) AreaMean(name string) (float64, error)  // scalar fields, weighted by triangle area
func (p PolyData) LineLength() float64                    // sum of all lines, metres
```

- [x] **Step 1: Make the two test files** with the solver test of Task 14 or by hand: a unit square in two triangles with `p = x`, and one line of three points.
- [x] **Step 2: Write the failing tests:** `TestReadSquare` (4 points, 2 triangles, `AreaMean("p")` is `0.5` within `1e-12`), `TestReadPolygonsAsTriangles` (one quad cell gives two triangles), `TestReadLines` (length `2` for the points 0, 1, 2 on x), `TestTruncatedFileIsAnError` (the file cut at half gives an error and never partial data), `TestUnknownFieldNamesThePresentOnes`, `TestBinaryAndASCIIAreEqual`.
- [x] **Step 3: Run** `go test ./flow/vtp/`. Expected: FAIL, undefined: Read
- [x] **Step 4: Implement** with `encoding/xml`. Refuse a compressor attribute by name.
- [x] **Step 5: Run the tests.** Expected: PASS
- [x] **Step 6: Commit** `feat(vtp): read sampled surfaces and streamlines`

---

### Task 12: Case Store, Stages, and Outcomes

**Files:**

- Create: `flow/pipeline/store.go`, `flow/pipeline/lock.go`, `flow/pipeline/stages.go`, `flow/pipeline/outcome.go`, `flow/pipeline/run.go`, `flow/flowtest/runner.go`
- Test: one `_test.go` file for each `pipeline` file

**Interfaces:**

- Consumes: all tasks before
- Produces:

```go
type Outcome string // Complete, NotConverged, Diverged, Stopped, Failed
type ReportedValue struct{ Name, Unit, Definition string; Value float64; Outcome Outcome }
type StageReport struct{ Stage string; Outcome Outcome; Reason, SourceID string; Fatal *foamlog.Fatal }
type Report struct {
	StudyDigest, Fingerprint, RuntimeLabel string; Version foamrun.Version
	Stages []StageReport; Values []ReportedValue; Mesh foamlog.MeshReport; DryPatches []study.PatchID; Outcome Outcome
}
type Progress func(stage string, iteration, maximum int)
type Engine struct{ Runtime foamrun.Runtime; Window foamrun.Window; Runner foamrun.Runner; Store Store; Progress Progress }
func (e Engine) Run(ctx context.Context, s study.Study, snap domain.Snapshot, ranks int) (Report, error) // Generate, then Execute
func (e Engine) Execute(ctx context.Context, c casegen.Case, s study.Study, scale float64, ranks int) (Report, error)

func OpenStore(root string) (Store, error)
func (s Store) Lock(studyID string) (release func(), err error)

type SolveEvidence struct {
	Pressures, Flows map[string][]foamlog.Row; Converged bool; Iterations int
	PressureScale float64 // kinematic, m²/s²
}
func JudgeSolve(ev SolveEvidence, stop study.StopRules) (Outcome, string)
func PressureScale(speedMS, reynolds, lengthM, diameterM float64) float64
```

- [x] **Step 1: Write the failing tests for the outcome**

```go
// The v2512 spike ended with exit code 0 and this inlet pressure.
func TestExitCodeZeroWithAHugePressureIsDiverged(t *testing.T) {
	ev := steadyEvidence()
	ev.Pressures["L0001"] = []foamlog.Row{{Time: 199, Values: []float64{4.1e20}}, {Time: 200, Values: []float64{1.8736688e+21}}}
	ev.PressureScale = pipeline.PressureScale(20000, 2e8, 0.05, 0.01)
	if got, reason := pipeline.JudgeSolve(ev, study.New("S", "").Stop); got != pipeline.Diverged {
		t.Fatalf("got %s (%s), want Diverged", got, reason)
	}
}

func TestSlowFlowWithALargePressureDropIsNotDiverged(t *testing.T) {
	// Oil at Re 0.01: the pressure drop is large when it is compared with U².
	ev := steadyEvidence()
	ev.PressureScale = pipeline.PressureScale(0.001, 0.01, 1.0, 0.01)
	ev.Pressures["L0001"] = constantRows(0.32, 60)
	if got, reason := pipeline.JudgeSolve(ev, study.New("S", "").Stop); got != pipeline.Complete {
		t.Fatalf("got %s (%s), want Complete", got, reason)
	}
}
```

Add a table `TestJudgeSolve`: NaN → Diverged; the maximum number of iterations without convergence → Not Converged; a pressure that changes by 1 % in the last 50 rows → Not Converged; a flow imbalance of 1 % → Not Converged with `mass balance` in the reason; no rows → Failed.

- [x] **Step 2: Write the failing tests for the run** with `flowtest.ScriptedRunner`. It writes recorded logs and files for each program and records the calls.

- `TestRunCallsProgramsInOrder`: `blockMesh`, `snappyHexMesh -overwrite`, `checkMesh`, `decomposePar -force`, `simpleFoam` (parallel), `reconstructPar -latestTime`. With one rank there is no decompose and no reconstruct.
- `TestFatalPointsToTheCondition`: a fatal block with `0/U/boundaryField/L0001` gives `SourceID "inlet"` and stops the run.
- `TestMissingPatchFailsTheMesh`: a `constant/polyMesh/boundary` without `L0002` gives Failed with `L0002` in the reason.
- `TestDryFaceIsNotAnError`: the outer face of the pipe has no patch in the mesh. The run continues, and the report lists it in `DryPatches`. A condition on such a face gives Failed with the condition ID.
- `TestVersionOutsideTheWindowStartsNothing`: the runner has zero calls, and no case folder exists.
- `TestLeakFailsTheMeshWithThePath`: a log with `Dumped leak path to` gives Failed and the file name.
- `TestOldStopFileIsRemovedBeforeTheStart`.
- `TestSecondStartWaitsForTheFirst`: a cancel during `snappyHexMesh` and an immediate `Run`. The second run starts its first program only after the first process ends, and its case has no file of the first run.
- `TestLockOfADeadProcessIsTaken` and `TestLockOfALiveProcessIsRefused`: the error names the process ID.

- [x] **Step 3: Run** `go test ./flow/pipeline/`. Expected: FAIL, undefined types
- [x] **Step 4: Implement.** `PressureScale = U² × (1 + 64/Re × L/D)`. A finite value above `1e6 × PressureScale` is **Diverged**. A row set is stable when `(max − min) / max(|mean|, 1e-6 × PressureScale)` in the last `StableWindow` rows is below `StableTolerance`. The mass limit is `0.005` of the total inflow. A cancel gives **Stopped**. Make the case in a new folder and rename it when it is complete, so that a stopped generation leaves no half case.
- [x] **Step 5: Run the tests** with `-race`. Expected: PASS
- [x] **Step 6: Commit** `feat(pipeline): run the stages and judge them by evidence`

---

### Task 13: Command Line and Case Export

**Files:**

- Create: `cmd/flowcase/main.go`, `cmd/flowcase/commands.go`, `flow/domain/snapshotjson.go`, `flow/casegen/export.go`
- Test: `cmd/flowcase/commands_test.go`, `flow/casegen/export_test.go`

**Interfaces:**

- Consumes: Task 12
- Produces: `flowcase runtimes`, `flowcase check <study.json>`, `flowcase export <study.json> <snapshot.json> <folder>`, `flowcase run <study.json> <snapshot.json> [-ranks N] [-runtime LABEL]`, `flowcase sample` (Task 15)
- Produces: `func ReadSnapshot(r io.Reader) (domain.Snapshot, error)`, `func WriteExport(folder string, c Case, notes ExportNotes) error`
- Exit codes: 0 Complete, 2 usage or readiness, 3 Not Converged, 4 Diverged, 5 Stopped, 6 Failed. The report is JSON on standard output, and progress is on standard error.

- [x] **Step 1: Write the failing tests:** `TestCheckPrintsFindingsAsJSON` (exit code 2 and the code `pressure.noReference`), `TestExportNeedsNoRuntime`, `TestTwoExportsAreEqual` (all files are byte-equal), `TestExportRefusesAFolderWithFiles`, `TestRunMapsTheOutcomeToTheExitCode` (table with the scripted runner).
- [x] **Step 2: Run** `go test ./cmd/... ./flow/casegen/`. Expected: FAIL
- [x] **Step 3: Implement.** The export has `Allrun` (a fixed text with the program list), `patches.txt` (patch ID, face key, area), and `README.txt` (study name, units, version window).
- [x] **Step 4: Run the tests.** Expected: PASS
- [x] **Step 5: Commit** `feat(flowcase): check, export, and run a study without the host`

---

### Task 14: Verification with Real OpenFOAM

**Order:** do Task 15 before this task, because the pipe test reads sections with `Engine.Sample`. Task 15 Step 4 needs the helpers of this task, so do that step here.

**Files:**

- Create: `solvertest/runtime_test.go`, `solvertest/pipe_test.go`, `solvertest/failure_test.go`, `solvertest/faces_test.go`, `docs/verification/laminar-pipe.md`
- Modify: `Makefile` (`test-solvers`)

**Interfaces:**

- Consumes: `pipeline.Engine`, `foamrun.Discover`, `flowtest.PipeSnapshot`, `flowtest.PipeStudy`, `vtp.Read`
- Produces: `make test-solvers FLOW_RUNTIME=<label> [FLOW_WINDOW=<api>]`. `FLOW_WINDOW` permits a development run on a different version. Such a run is not evidence for the exit gate. Without a runtime the target fails with a message. It never skips silently.

**Analytic case:** D = 10 mm, L = 100 mm, Q = π/4·D²·U with U = 0.002 m/s, ν = 1e-6 m²/s, ρ = 998.2 kg/m³. Re = 20, and the entry length is about 1.7 D. The gradient is `32·ν·U/D² = 6.4e-4 m/s²`. Between x = 50 mm and x = 80 mm the drop is `1.92e-5 m²/s²`, which is `0.0191654 Pa`. The center velocity is `0.004 m/s`.

- [x] **Step 1: Write the runtime self-test:** `TestRuntimeInTheWindow` checks the version from `META-INFO/api-info`, meshes the pipe, and checks that the case files belong to the user.
- [x] **Step 2: Write the pipe test**

```go
func TestLaminarPipePressureGradient(t *testing.T) {
	run := solvePipe(t, 24) // cells across the bore; sections at x = 0.05 and 0.08
	drop := (run.sectionMean(t, "x050", "p") - run.sectionMean(t, "x080", "p")) * 998.2
	const want = 0.0191654 // Pa
	if math.Abs(drop-want) > 0.05*want {
		t.Fatalf("pressure drop %g Pa, want %g Pa within 5 %%", drop, want)
	}
	if run.report.Outcome != pipeline.Complete {
		t.Fatalf("outcome %s, want Complete", run.report.Outcome)
	}
}
```

Add `TestPipeConvergesWithTheMesh`: with 12, 24, and 48 cells the error gets smaller. Add `TestSmallPipe`: all lengths × 0.1 and U × 10 (Re is equal), and the drop is within 5 % of `1.91654 Pa`.

- [x] **Step 3: Write the failure tests:** `TestRealDivergenceIsReported` (inlet 20000 m/s, SIMPLEC off, relaxation 1 for `U`, `Gauss linear`, 200 iterations) gives Diverged. `TestOpenEndLeaks` (the region `L0002` is removed from the STL file) gives Failed with a leak path file that has points. `TestStopKeepsTheFields` stops after 20 iterations and finds a time folder with `U` and `p`. The first two tests change the generated `casegen.Case` and call `Engine.Execute`, because the readiness checks refuse such a study. The leak output was read in the source but not yet run. If its form is different, correct `LeakPathFile` and its unit test.
- [x] **Step 4: Write the identity test:** `TestTwoHundredFacesKeepTheirArea`. The bore of a pipe is divided into 200 faces. Each patch exists, and the sum of its face areas is within 5 % of the CAD area. Record mesh time and case size for 200 and 1,000 faces in `docs/verification/laminar-pipe.md` (input for ADR-0006).
- [x] **Step 5: Run on v2606 and on v2612.** Expected: PASS on both. A download of an image or a package needs the consent of the user first. If a result is outside the limit, find the reason. Do not change the limit to make the test pass.
- [x] **Step 6: Write** `docs/verification/laminar-pipe.md`: expected values, obtained values, cells, and version for each run.
- [x] **Step 7: Commit** `test(solvers): verify the laminar pipe, failures, and patch identity`

---

### Task 15: Sections and Streamlines after the Solve

**Files:**

- Create: `flow/casegen/sampling.go`, `flow/pipeline/sample.go`
- Test: `flow/casegen/sampling_test.go`, `flow/pipeline/sample_test.go`, `solvertest/sample_test.go`

**Interfaces:**

- Consumes: Tasks 7, 11, 12
- Produces:

```go
// casegen
type PlaneSample struct{ Name string; Origin, Normal domain.Point }
type StreamlineSample struct{ Name string; FromPatch study.PatchID; Count int }
type SampleRequest struct{ Planes []PlaneSample; Streamlines []StreamlineSample; Fields []string }
func SamplingFile(req SampleRequest) (File, error)        // system/flowSample_<digest>
// pipeline
func (e Engine) Sample(ctx context.Context, studyID string, req casegen.SampleRequest) (map[string]vtp.PolyData, error)
```

- [x] **Step 1: Write the failing tests:** `TestStreamlineSeedHasAnAxis` (`seedSampleSet` has `type patchSeed`, `patches`, `axis x`, and `maxPoints`), `TestSampleLoadsTheFields` (the arguments contain `-fields`, `(p U)`, and `-latestTime`), `TestSampleWithoutLinesIsAnError` (exit code 0 and no file gives an error that names the sample), `TestSampleRefusesAZeroNormal`.
- [x] **Step 2: Run** `go test ./flow/casegen/ ./flow/pipeline/`. Expected: FAIL
- [x] **Step 3: Implement.** Without `-fields`, `streamLine` stops with `Cannot find scalar/vector field p`. Without `axis`, it writes a fatal block and the program still ends with exit code 0. Both facts come from the v2512 spike. Keep them as comments.
- [x] **Step 4 (in Task 14): Write and run the solver test** `TestSectionAndStreamlinesOfThePipe`: the area of the section is within 2 % of `7.854e-5 m²`, the maximum velocity is within 5 % of `0.004 m/s`, and at least one of 40 streamlines is longer than 90 mm. Expected: PASS on both versions
- [x] **Step 5: Add** `flowcase sample` and commit `feat(pipeline): sample sections and streamlines after the solve`

---

### Task 16: Gate and Documentation

**Files:**

- Modify: `README.md`, `AGENTS.md`, `docs/features/INDEX.md`

- [x] **Step 1: Write in the README** how to run `flowcase`, the verified versions, and the limits of this release (laminar, internal, steady).
- [x] **Step 2: Run** `make gate` and `make test-solvers` for the two versions. Expected: PASS, coverage above 80 %, duplication below 3 %
- [x] **Step 3: Compare the measurements** of Task 14 and Task 15 with ADR-0006 and ADR-0010. Write a new ADR if a decision must change.
- [x] **Step 4: Commit** `docs: describe the engine and its verified range`
