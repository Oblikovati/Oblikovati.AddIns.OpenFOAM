# Flow Results Implementation Plan (2b: See and Explain the Flow)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A user sees pressure, velocity, and wall shear stress on walls, sections, and streamlines in the desktop, reads probes and forces with their definitions, and sees where a mesh is bad or a domain leaks.

**Architecture:** Each picture is a sample of the last result by a stock OpenFOAM program, without a new solve. A new part of the study book, the **views**, says what the user wants to see; it is not a part of the study, so it makes no result stale. The session keeps one display with one quantity, one legend, and one worker, and it draws all visible views in one group.

**Tech Stack:** Go 1.27, `oblikovati.org/api v0.172.0`, OpenFOAM v2606 and v2612; for live tests, a desktop with API 0.172 or later ([F12.3](../../features/12-host-integration-and-verification.md#f123--host-prerequisites)).

**Spec:** [docs/features/INDEX.md](../../features/INDEX.md) (F03.4 leak display, F06.3, F08.1, F08.2, F08.3 probe and forces), ADR-0005, 0007, 0009, 0010, 0013, 0015, and 0016 in [docs/adr/](../../adr/), [GLOSSARY.md](../../../GLOSSARY.md)

**Not in this plan:** plan 2c (control of the case and the run) and plan 2d (exchange with other programs) have the other parts of M1. The [roadmap](2026-12-24-roadmap.md#parts-of-m1-after-plan-2a) lists them.

## Global Constraints

- Module `oblikovati.org/flow`, `go 1.27.0`. The only dependency is `oblikovati.org/api v0.172.0`. `GOWORK=off`, `CGO_ENABLED=0`.
- Each `.go` file starts with `// SPDX-License-Identifier: GPL-3.0-or-later`. Copy no code from Elmer or CalculiX (GPL-2.0-only).
- Functions 4–20 lines, files below 500 lines, at most 2 indentation levels, no `any`. A public function has a comment with one example. An error names the wrong value and the expected form.
- The import table in [AGENTS.md](../../../AGENTS.md) and `TestPackagesImportOnlyWhatIsPermitted` change together. Task 8 adds `foamlog` to `flow/studybook` and `flow/panels` so the book and mesh panel share `foamlog.MeshReport` without a duplicate type.
- Start programs only from the permitted list of `flow/foamrun`, with an argument list. This plan adds no program: `simpleFoam`, `postProcess`, and `checkMesh` are in the list.
- The host thread is free, each goroutine starts through `flow/guard`, and each host call uses `api/client`.
- Host geometry and graphics are in **centimetres**; samples, the book, and reports are in SI.
- Budget for all results together: **50,000** triangles and line segments (ADR-0016). Numbers always come from the complete data.
- Each number carries its outcome and its freshness (ADR-0009).
- New fields of the study, the book, and the report need no new format number before the first release (ADR-0013). An older file without them stays valid.
- Coverage of `./flow/...` above 80 %, duplication below 3 %. `make gate` before each commit. One commit for each task or smaller, no squash.
- `main` is protected: the work is on a branch and goes in with a pull request.
- The text "OpenFOAM" appears in the user interface only where it names the installed program.

## Measured Facts

Measured on 2026-12-26 with the pipe of `docs/examples/pipe` (23,124 cells) on v2606 and v2612. The two versions gave the same result where the table does not say something else.

| Fact | Use |
|---|---|
| `postProcess` cannot make `wallShearStress`: "Unable to find turbulence model in the database", exit code 1. `simpleFoam -postProcess -dict <file> -fields '(p U phi)' -latestTime` can, in 0.2 to 0.3 s | Tasks 1 and 7 |
| With `writeFields false`, a `surfaces` object **after** `wallShearStress` in the same file still samples the field, and the time folder does not change | Task 1 |
| `wallShearStress` is kinematic (m²/s²). Times the density, its mean between 45 and 55 mm is 1.5933e-3 Pa. The analytic value is 1.5971e-3 Pa. Its largest value in a cell, at the rim of the inlet, is 6.8e-6 m²/s² with v2606 and 6.1e-6 m²/s² with v2612 | Task 1: test the band and not the maximum |
| `forces` with `CofR (0 0 0)` gives total, pressure, and viscous parts in one line of `force.dat` and of `moment.dat`. The axial force on the bore is 5.2931e-6 N | Task 7 |
| `bounds (<low>) (<high>)` of a `cuttingPlane` keeps complete cells: 20 to 60 mm gave 19.4 to 60.2 mm. Bounds outside the mesh give a warning, no file, and exit code 0 | Tasks 3 and 6 |
| `type plane` with `interpolate false` and `triangulate false` gives the polygons of the cut cells. `type patch` with the same entries gives the faces of the mesh | Task 8 |
| The seeds `uniform` (needs `axis`, `start`, `end`, `nPoints`) and `cloud` (needs `axis`, `points`) work. 5 points gave 10 tracks: one in each direction. A point outside the mesh gives no track. A set without a track gives no file and exit code 0 | Task 5 |
| `checkMesh -writeSets vtp` writes each bad set as `postProcessing/constant/<set>/<set>.vtp`, also when `checkMesh` refuses the mesh. Its exit code is then 0 too | Task 8 |
| `postProcess -time 0 -fields '(p)'` samples a mesh that has no solution | Task 8 |
| The desktop `next/preview` 1990da9f1 moves a handle with a `direction` along this direction, sends `manipulator.drag` with `start`, `move`, and `end`, and names the node of a picked graphic. The handles are not in `rust` yet; the pull request Oblikovati 4444 has them | Tasks 4 and 6 |

## Review Focus

1. **The user drags a section out of the part, or into a place without fluid.** The old picture stays, a message tells the reason, and the handle goes back to the place of the picture. → Task 4
2. **A run ends, or the user changes the quantity, while several views are visible.** All views change together. One legend never has views of two runs or of two quantities. → Task 2
3. **The user removes an opening, or a face goes away, that a view uses.** Only this view says what is missing. The other views stay, and the study stays ready. → Task 2
4. **The user drags a handle several times quickly.** Only the last position gets a picture, and no program of an earlier position goes on. → Task 4
5. **The pressure part of a force depends on the reference pressure**, because the walls of a channel are not a closed surface. The definition of the value names the reference pressure, and the value does not change when the user adds 1 bar to each pressure. → Task 7

---

## File Structure

| Path | Responsibility |
|---|---|
| `flow/casegen/shear.go` | wall shear stress in a request, and the choice of the program for a request |
| `flow/casegen/planebounds.go` | the box around a limited section, and which openings it touches |
| `flow/casegen/seeds.go` | seeds of streamlines from an opening, a line, and a point |
| `flow/casegen/forcesample.go` | the file for forces on groups of walls |
| `flow/casegen/meshsample.go` | the file for the mesh view, and the key of a mesh |
| `flow/vtp/edges.go` | the edges of the polygons, for the mesh view |
| `flow/foamlog/meshnumbers.go` | non-orthogonality and skewness of a `checkMesh` log |
| `flow/pipeline/forces.go` | forces from the last result |
| `flow/pipeline/meshview.go` | mesh view, bad faces, and leak path of a case |
| `flow/studybook/views.go` | the views of a study: what the user wants to see |
| `flow/picture/{result,lines,mesh,probe,leak}.go` | graphics for each kind of view |
| `flow/panels/{viewrows,viewpanel,meshpanel}.go` | tree rows and controls of the views and of the mesh |
| `flow/session/{views,viewsample,sections,streams,probes,forces,meshview,leakview}.go` | one tool each. `display.go` stays the only owner of the picture |
| `flow/hosttest/{gizmos,graphicpicks}.go` | handles, drags, and picks of graphics in the fake host |

---

### Task 1: Wall Shear Stress and Velocity in a Sample

**Files:** Create: `flow/casegen/shear.go`, `flow/casegen/shear_test.go`; Modify: `flow/casegen/sampling.go`, `flow/pipeline/sample.go`, `flow/flowtest/samplescripts.go`, `solvertest/sample_test.go`.

**Interfaces:**

- Produces:

```go
// package casegen
const (
	FieldPressure = "p"
	FieldVelocity = "U"
	FieldShear    = "wallShearStress" // only for patches
)
func SampleStep(request File, fields []string) Step // simpleFoam for FieldShear, else postProcess
func ShearStressPa(kinematic, densityKgM3 float64) float64
```

- With `FieldShear`, the file has a function `wallShearStress` with `writeFields false` **before** the `surfaces` function, and the step is `simpleFoam -postProcess -dict <file> -fields (p U phi) -latestTime` on one rank.
- A request with `FieldShear` and a plane or a streamline set is refused: the field is only on walls.

- [ ] **Step 1:** Failing tests: `TestShearComesBeforeTheSurfaces` (order and `writeFields false` in the text), `TestShearNeedsTheSolverProgram` (exact argument list), `TestShearOnAPlaneIsRefused`, `TestPressureStillUsesPostProcess` (the file of an old request is equal to the byte), `TestShearSampleChangesNoTimeFolder` (fake runner).
- [ ] **Step 2:** `make test`. Expected: FAIL. **Step 3:** Implement. **Step 4:** `make gate` PASS.
- [ ] **Step 5:** Solver test `TestWallShearStressOfThePipe` on v2606 and v2612: the mean between 45 and 55 mm is within 5 % of **1.5971e-3 Pa** (density × 6.4e-4 m/s² × diameter / 4). Commit.

### Task 2: Views in the Book, and One Picture for All of Them

**Files:** Create: `flow/studybook/views.go`, `flow/picture/result.go`, `flow/panels/viewrows.go`, `flow/panels/viewpanel.go`, `flow/session/views.go`, `flow/session/viewsample.go`, `docs/adr/0018-views-in-the-book-and-samples-by-stock-programs.md`, tests; Modify: `flow/session/{display,commands,runs}.go`, `flow/panels/{view,tree,results}.go`, `flow/picture/{legend,reference}.go`, `flow/studybook/{book,codec,summary}.go`, `GLOSSARY.md`; Delete: `flow/session/wallpressure.go`, `flow/picture/surface.go` (their content moves).

**Interfaces:**

- Consumes: the field names of Task 1.
- Produces:

```go
// package studybook
type Quantity string
const (
	Pressure Quantity = "pressure"
	Speed    Quantity = "speed"
	Shear    Quantity = "shear"
)
type Views struct { // Entry.Views; not in the digest of the study
	Quantity Quantity     `json:"quantity"` // "" is Pressure
	NoWalls  bool         `json:"noWalls,omitempty"`
	Next     int          `json:"next"` // the number of the next ID; an ID is never used again
	Sections []Section    `json:"sections,omitempty"` // Task 4
	Streams  []Stream     `json:"streams,omitempty"`  // Task 5
	Probes   []Probe      `json:"probes,omitempty"`   // Task 6
	Forces   []ForceGroup `json:"forces,omitempty"`   // Task 7
}
func (v *Views) NewID() string // "V0001", "V0002"
// new field of RunSummary: the values of the views, for example "probe.V0001.speed" and "force.V0002.along.total"
ViewValues []pipeline.ReportedValue `json:"viewValues,omitempty"`
// package picture
type Layer struct { ID string; Shape vtp.PolyData; Values []float64 } // one value for each point
type Shown struct { Title, Unit string; Outcome pipeline.Outcome; Freshness studybook.Freshness; Study string; Reference float64; BadMesh bool }
func Result(layers []Layer, s Shown, budget int) (wire.SetClientGraphicsArgs, wire.ViewportLegendSpec, error)
// package panels
func ViewRow(studyID, viewID string) string // "study/<ID>/results/<viewID>"
```

- **One quantity for all views.** Pressure uses the unit of the study, `obk.coolwarm` around the reference or `obk.viridis`, as before. Speed is `m/s` and shear is `Pa`, both with `obk.viridis`. The titles are `Pressure`, `Velocity`, and `Wall shear stress`. The range is that of all visible layers together. `picture.Legible` checks the combined range of all layers and shifts all layers by the same reference when the combined range is below 1 %. `picture.Legend` takes the unreduced values of all layers.
- Each request samples `p` and `U`, so a change between pressure and velocity starts no program. Shear starts one program for the walls. With shear, sections and streamlines are hidden, and the panel says that this quantity is only on walls.
- Each layer is one node with the ID of its view (`walls` for the walls) and `Selectable: true`. `Result` supports triangle layers and line layers. The budget is divided in proportion to the triangles and segments of each layer, with a minimum share for each small layer so no visible layer gets 0 items.
- The session keeps the samples of one run by view. A change of one view samples only this view. A new run samples all of them, and the old picture stays until all are there.
- A view that cannot be sampled is out of the picture, its row has the badge **Missing** with the reason, and the other views stay.
- The panel of the row **Results** has: the choice of the quantity, a switch **Walls**, and one line for each view. `Flow.ShowPressure` becomes **Show results** and keeps its ID. The state of a table row gets the same order of words as the callout: `Stopped, Stale`.
- `ViewValues` go into the document with the run, so a probe and a force have their values after save and open. A new run replaces them. Both the comparison of a picture with its run (`isOf` in `display.go`) and the check for a saved result (`isSaved` in `runs.go`) ignore `ViewValues`.
- The glossary gets **View**, **Section**, **Streamline Set**, **Probe**, and **Force Group** before the first type gets its name.
- ADR-0018 records two decisions: views are beside the study and change no digest, and shear stress and forces come from the solver program in its post-processing mode and not from the run.
- [ ] **Step 1:** Failing tests: `TestViewsDoNotChangeTheDigest`, `TestBookWithoutViewsStaysValid`, `TestCopyOfAStudyHasItsViews`, `TestIDOfARemovedViewIsNotUsedAgain`, `TestValuesOfTheViewsStayAfterSaveAndOpen`, `TestNewViewValueKeepsThePicture`, `TestViewValuesDoNotOfferDiskResultAgain`, `TestOneRangeForAllLayers`, `TestLegibleUsesCombinedRange`, `TestBudgetIsSharedInProportion`, `TestSmallLayerKeepsAMinimumShare`, `TestChangeToVelocityStartsNoProgram`, `TestShearHidesTheSections`, `TestNewRunReplacesAllViewsTogether` (one of two samples is late: the picture has only the old run until both are there), `TestViewOfARemovedOpeningIsMissing` (the other view stays, and `study.Check` has no finding), `TestPictureOfThePressureIsAsBefore` (golden file of plan 2a).
- [ ] **Step 2:** `make test`. Expected: FAIL. **Step 3:** Implement. **Step 4:** `make gate` PASS. **Step 5:** `TestPressureOnTheWalls` in `livetest/` still passes. Commit.

### Task 3: A Section with a Limit

**Files:** Create: `flow/casegen/planebounds.go`, `flow/casegen/planebounds_test.go`; Modify: `flow/casegen/{sampling,openingplanes}.go`, `cmd/flowcase/sampleflags.go`, `flow/flowtest/shapes.go` (a pipe with a branch), `solvertest/sample_test.go`.

**Interfaces:**

- Produces: `PlaneSample` gets `SizeM float64`: the side of a cube around `Origin` that limits the section, or 0 for no limit. `func TeeSnapshot(diameterM, outerM, lengthM, branchM float64, segments int) domain.Snapshot` in `flowtest`. `flowcase sample -plane NAME:X,Y,Z:NX,NY,NZ[:SIZE]`.
- An opening makes a plane unusable only when its corners are within one cell of the plane **and** the cube, larger by one cell on each side, touches the box of these corners. A plane in the opening of one branch is thus permitted in a different branch.
- A `SizeM` below one surface cell, NaN, or infinite is refused with the size of the cell.
- [ ] **Step 1:** Failing tests: `TestLimitedPlaneHasBounds` (exact text for a cube of 40 mm), `TestPlaneWithoutALimitIsAsBefore` (equal bytes), `TestLimitedPlaneIgnoresAFarOpening`, `TestLimitedPlaneStillRefusesItsOwnOpening`, `TestSmallLimitIsRefused`, `TestTeeIsClosed`.
- [ ] **Step 2:** `make test`. Expected: FAIL. **Step 3:** Implement. **Step 4:** `make gate` PASS.
- [ ] **Step 5:** Solver test `TestSectionBesideAnOpeningOfADifferentBranch` on both versions: the plane of the end of the branch cuts only the main pipe. Without a limit it is refused; with a limit the area is within 2 % of the section of the main pipe. Commit.

### Task 4: Move a Section in the View

**Files:** Create: `flow/session/sections.go`, `flow/hosttest/gizmos.go`, tests, `livetest/sections_test.go`; Modify: `flow/studybook/views.go`, `flow/panels/viewpanel.go`, `flow/session/{events,commands}.go`, `flow/hosttest/methods.go`.

**Interfaces:**

- Consumes: `Views`, `Layer` (Task 2), `PlaneSample.SizeM` (Task 3).
- Produces:

```go
// package studybook
type Section struct {
	ID, Name string     // json: id, name
	AtM      [3]float64 `json:"atM"`
	Normal   [3]float64 `json:"normal"`
	SizeM    float64    `json:"sizeM,omitempty"`
}
// package hosttest
func (d *Desk) Handles(group string) []wire.ManipulatorHandleSpec
func (d *Desk) DragHandle(group, handle string, steps ...domain.Point) // start, a move for each step, end; in centimetres
```

- Commands `Flow.AddSection` (**Add section**) and `Flow.RemoveView` (**Remove view**). A new section is in the middle of the box of the fluid walls, with the normal X, Y, or Z along the longest side of this box. The switch **Walls** goes off, because the walls cover the section.
- The panel of a section has: name, **Direction** (X, Y, Z, and the direction of each opening), **Position** as a length along the direction, and **Limit** as a length (empty: no limit). A partial number follows the rules of plan 2a.
- The selected section has one handle: group `flow.section`, handle `position`, `Direction` = the normal. Only the event with the phase `end` starts a sample, and it ends the sample of an earlier position. The host moves the point only along the direction, and it can snap to a work point.
- When the sample is refused or finds no fluid, the section keeps its earlier place in the book, the message tells the reason, and the handle is set again at the earlier place.
- The handle goes away with the selection, with a different document, with **Finish Flow**, with **Hide results**, with **Show mesh**, and when the quantity changes to **Wall shear stress** (which hides sections). The host refuses the removal of an unknown group, so Flow removes only a group that it has set. `hosttest/gizmos.go` tracks handles for each document and mirrors this refusal.
- [ ] **Step 1:** Failing tests: `TestNewSectionIsInTheMiddle`, `TestOnlyTheEndOfADragStartsASample`, `TestSecondDragEndsTheFirstSample`, `TestDragOutOfTheFluidGoesBack`, `TestHandleGoesWithTheSelection`, `TestHandleGoesAtFinish`, `TestPositionInThePanelMovesTheHandle`, `TestDirectionOfAnOpening`, `TestSectionStaysAfterSaveAndOpen`.
- [ ] **Step 2:** `make test`. Expected: FAIL. **Step 3:** Implement. **Step 4:** `make gate` PASS.
- [ ] **Step 5:** Live test `TestDragASection` with the real mouse: a section of the solved pipe, dragged by its handle. The legend says **Velocity**, the largest velocity is within 5 % of 4 mm/s, and the window never stops for more than 1 s. Pictures: `section`, `section-moved`. Commit.

### Task 5: Streamlines

**Files:** Create: `flow/casegen/seeds.go`, `flow/picture/lines.go`, `flow/session/streams.go`, `flow/hosttest/graphicpicks.go`, tests; Modify: `flow/casegen/sampling.go`, `flow/pipeline/sample.go`, `flow/studybook/views.go`, `flow/panels/viewpanel.go`, `flow/session/{picks,events}.go`, `solvertest/sample_test.go`, `livetest/sections_test.go`.

**Interfaces:**

- Consumes: `Views`, `Layer` (Task 2).
- Produces:

```go
// package casegen: exactly one of FromPatch, Line, and At
type StreamlineSample struct {
	Name      string
	FromPatch study.PatchID
	Line      *[2]domain.Point // Count points from the first to the second
	At        *domain.Point    // Count is 1
	Count     int
}
// package studybook
type Stream struct {
	ID, Name string
	Opening  study.PatchID `json:"opening,omitempty"`
	PointsM  [][3]float64  `json:"pointsM,omitempty"` // 1 point, or the 2 ends of a line
	Count    int           `json:"count"`
}
// package picture
func ReduceLines(p vtp.PolyData, values []float64, budget int) (vtp.PolyData, []float64) // keeps both ends of each line
// package hosttest
func (d *Desk) ClickGraphic(client, node string, at domain.Point) // centimetres
```

- Commands `Flow.AddStreamlines` (from the selected opening, 40 points) and `Flow.AddStreamPoint` (one click on a section: a point; a second click before **OK**: a line with 20 points). The click uses `interaction.beginPick` with `accepts: ["clientGraphics"]`, and a click on a node that is no section gives a message. Starting a new pick tool ends any active pick tool first, and `events.go` routes each pick ID and task panel ID.
- A line outside the fluid gives the warning "N of M start points are not in the fluid". It comes from the number of tracks, because each point in the fluid gives two. A set without a track gives a message and no empty view.
- Lines are a primitive `lines` with one value for each point. `ReduceLines` is deterministic. When `budget < len(p.Lines)`, it drops whole lines evenly so each kept line still keeps both ends and the total stays in the budget. The warning about cut lines of plan 1 goes to the panel of the set.
- [ ] **Step 1:** Failing tests: `TestSeedsOnALine` (exact text), `TestSeedAtAPoint`, `TestStreamlinesNeedOneStart` (0 and 2 starts are refused), `TestPatchSeedsAreAsBefore` (equal bytes), `TestPointsOutsideTheFluidAreCounted`, `TestSetWithoutATrackIsAMessage`, `TestReducedLinesKeepTheirEnds`, `TestClickOnASectionMakesAStart`, `TestClickOnTheWallIsRefused`.
- [ ] **Step 2:** `make test`. Expected: FAIL. **Step 3:** Implement. **Step 4:** `make gate` PASS.
- [ ] **Step 5:** Solver test `TestStreamlinesFromALineAndAPoint` on both versions: a point on the axis at 50 mm gives two tracks of 50 mm within 2 %; a line from -4 mm to 20 mm across the pipe with 5 points gives tracks for the 2 points in the fluid and the warning "3 of 5". Live picture `streamlines`. Commit.

### Task 6: Probes

**Files:** Create: `flow/picture/probe.go`, `flow/session/probes.go`, tests, `livetest/probes_test.go`; Modify: `flow/studybook/views.go`, `flow/panels/{viewpanel,results}.go`, `flow/session/{picks,events}.go`, `flow/hosttest/graphicpicks.go`.

**Interfaces:**

- Consumes: `ClickGraphic` (Task 5), `Layer` (Task 2), `PlaneSample.SizeM` (Task 3).
- Produces:

```go
// package studybook
type Probe struct {
	ID, Name string
	AtM      [3]float64 `json:"atM"`
	Normal   [3]float64 `json:"normal"` // of the section; zero for a wall
	OnWall   bool       `json:"onWall,omitempty"`
}
// package picture
type Reading struct { Point domain.Point; Value, DistanceM float64 }
func ReadAt(layer Layer, at domain.Point) (Reading, bool) // at is in metres (session converts host cm); nearest point of the complete sample; false without a point
```

- Command `Flow.AddProbe` (**Read a value**). A click on a wall, a section, or a line shows the value at the nearest point of the **complete** sample, and not of the reduced picture, with the distance to it. No value is interpolated or extrapolated. **Keep** makes a named probe.
- A kept probe adds one row in the table of the results for each quantity that applies (`pressure` and `speed` in the fluid; also `shear` on a wall), with its outcome and its freshness. The definition is "`<quantity>` at the sample point nearest to (x, y, z) mm, d mm away". When a probe is kept on a wall (or after a new run with a wall probe), Flow also samples `wallShearStress` on the walls if not already cached for that run so its shear value is always present.
- After a new run, a probe on a wall uses the sample of the walls. A probe in the fluid uses a section through its point with a limit of 4 surface cells, so it does not depend on a section that the user moves or removes. A probe whose nearest point is more than 2 surface cells away has no value and says "not in the fluid".
- [ ] **Step 1:** Failing tests: `TestReadAtGivesTheNearestPoint`, `TestReadAtUsesTheCompleteSample` (a reduced layer gives the same number), `TestProbeStaysWhenItsSectionMoves`, `TestProbeOutsideTheFluidHasNoValue`, `TestKeptProbeIsStaleAfterAChange`, `TestProbeOnShearIsOnlyOnAWall`, `TestClickOnThePartIsRefused`.
- [ ] **Step 2:** `make test`. Expected: FAIL. **Step 3:** Implement. **Step 4:** `make gate` PASS.
- [ ] **Step 5:** Live test `TestReadAValue`: a click on the axis in the middle section of the pipe gives a velocity within 5 % of 4 mm/s, and the kept probe has a value after a second run. Picture `probe`. Commit.

### Task 7: Forces on a Group of Faces

**Files:** Create: `flow/casegen/forcesample.go`, `flow/pipeline/forces.go`, `flow/session/forces.go`, tests, `solvertest/forces_test.go`; Modify: `flow/studybook/views.go`, `flow/panels/{viewpanel,results}.go`, `flow/session/{picks,events,edits}.go`, `cmd/flowcase/{arguments,sampleflags,results}.go`.

**Interfaces:**

- Consumes: the program choice of Task 1.
- Produces:

```go
// package casegen
type ForceSample struct { Name string; Walls []study.PatchID } // empty: all walls in the fluid
func ForceFile(samples []ForceSample, densityKgM3 float64, mesh SampledMesh) (File, error)
// package pipeline
type ForceParts struct { ForceN, MomentNM domain.Point } // about the origin
type Force struct { Name string; Total, Pressure, Viscous ForceParts; Outcome Outcome }
func (f ForceParts) Along(axis domain.Axis) (forceN, momentNM float64)
func (e Engine) Forces(ctx context.Context, s study.Study, samples []casegen.ForceSample) ([]Force, error)
// package studybook
type ForceGroup struct {
	ID, Name string
	Walls    []study.PatchID `json:"walls"`
	AtM      [3]float64      `json:"atM"` // a point of the axis
	Axis     [3]float64      `json:"axis"`
}
```

- OpenFOAM gives the force and the moment about the origin. Flow calculates the parts along the axis: force = F · a, moment about the axis = (M − P × F) · a, with P a point of the axis and a its unit direction. A change of the axis thus starts no program.
- Command `Flow.AddForce` (**Add force**): the user clicks faces, as for an opening but with more than one face, and then **OK**. **Axis** has X, Y, and Z through the origin, the direction of each opening, and the axis of each clicked round face from the CAD kernel (`domain.Face.Axis`).
- The table has 6 rows for each group: force along the axis and moment about it, each as total, pressure part, and viscous part, in N and N·m. The definition is "force of the fluid on `<faces>` along `<axis>`; the pressure part uses pressures relative to the reference pressure of `<value>`". The forces are calculated after each run and after a change of the group.
- A click on a row of the table (`ControlId: "values"`) shows the definition of its value below the table. This is for all values, also those of plan 2a. It is view state only: it does not go through `panels.Apply`, does not save the document, and works on a read-only document.
- `Engine.Forces` checks `s.Digest() == solved.StudyDigest` like `TakeSamples` and uses distinct function-object names (`flowForce_<digest>_<name>`) so it never collides with `wallForce` of `controlDict`. A face that has no patch in the mesh is refused by its name: OpenFOAM ignores it without a message.
- [ ] **Step 1:** Failing tests: `TestForceFileNamesTheGroups` (exact text), `TestDryFaceInAForceGroupIsRefused`, `TestMomentAboutAParallelAxis` (F = (2, 0, 0) N, M = 0, axis Z through (0, 1, 0) m gives +2 N·m), `TestPressurePartNamesTheReference`, `TestReferenceOf1BarDoesNotChangeTheForce` (two reports, 0 Pa and 1 bar), `TestAxisChangeStartsNoProgram`, `TestAxisOfARoundFace`, `TestRowShowsItsDefinition`, `TestForceOfAStaleRunIsStale`.
- [ ] **Step 2:** `make test`. Expected: FAIL. **Step 3:** Implement. **Step 4:** `make gate` PASS.
- [ ] **Step 5:** Solver test `TestForceOnTheBore` on both versions: the force along X is within 5 % of the pressure drop times the section of the pipe, more than 99 % of it is viscous, and the moment about Z through (0, −10 mm, 0) is within 1 % of 0.01 m times the force along X, with its sign negative. Commit.

### Task 8: Mesh Quality, Mesh View, and a Refused Mesh

**Files:** Create: `flow/foamlog/meshnumbers.go`, `flow/vtp/edges.go`, `flow/casegen/meshsample.go`, `flow/pipeline/meshview.go`, `flow/picture/mesh.go`, `flow/panels/meshpanel.go`, `flow/session/meshview.go`, `docs/adr/0019-a-refused-mesh-runs-by-its-key.md`, tests, `solvertest/meshview_test.go`, `livetest/mesh_test.go`; Modify: `flow/casegen/{programs,export_test}.go`, `flow/vtp/reader.go`, `flow/study/study.go`, `flow/pipeline/{stages,report,run}.go`, `flow/studybook/summary.go`, `flow/picture/legend.go`, `flow/session/{events,deletion,studio,marks}.go`, `boundary/direction_test.go`, `AGENTS.md`.

**Interfaces:**

- Consumes: `Shown.BadMesh` (Task 2), `PlaneSample` (Task 3).
- Produces:

```go
// package foamlog: new fields of MeshReport, 0 in a report without them
MaxNonOrthogonalityDeg, MeanNonOrthogonalityDeg, MaxSkewness float64
SevereFaces int // above 70 degrees
// package vtp: new field of PolyData, the edges of the polygons, each one time; join() shifts them too
Edges [][2]int
// package casegen
var CheckMesh = Step{Program: "checkMesh", Args: []string{"-writeSets", "vtp"}}
func MeshKey(c Case, version int) string // "2606:<digest of blockMeshDict, snappyHexMeshDict, meshQualityDict, domain.stl, and features.obj>"
// package study: new field of MeshRequest
RefusedMesh string `json:"refusedMesh,omitempty"` // the key of a mesh that the user permits
// package pipeline
// new field of Report: MeshKey string `json:"meshKey,omitempty"`
type BadFaces struct { Set string; Shape vtp.PolyData } // Set is the name of checkMesh, for example "nonOrthoFaces"
func FindBadFaces(storeRoot, studyID string) ([]BadFaces, error) // reads files, starts no program; supports face sets (Polys) and point/cell sets (Verts)
func (e Engine) MeshView(ctx context.Context, studyID string, section *casegen.PlaneSample) (map[string]vtp.PolyData, error) // reads time 0 directly, works also after checkMesh failure
// package studybook
// new fields of RunSummary: Mesh foamlog.MeshReport `json:"mesh,omitempty"`, MeshKey string `json:"meshKey,omitempty"`
```

- The panel of the row **Mesh** shows after a run: cells, largest and mean non-orthogonality, largest skewness, the layers of each wall, and the text of each failed check. A report of an older run shows no row for a number that it does not have.
- Commands `Flow.ShowMesh` and `Flow.HideMesh`, graphics client `flow.mesh` (registered in `drawings` of `marks.go` for cleanup): the edges of the wall faces, or of the cut cells of the selected section, and the bad faces (or bad points when a set has `Verts`) in the color of an error with one label for each set. The mesh and a result are not visible together.
- **A reduced mesh would be wrong.** Above 50,000 edges, the view shows the 50,000 edges nearest to the position of the section, or to the first bad face, and the panel says "part of the mesh".
- After a mesh that `checkMesh` refuses, the panel has **Show bad faces** and **Run with this mesh**. The second asks with a prompt that has the failed checks (generalize `s.questions` and `promptAnswered` beyond study deletion). **Yes** writes `Run.MeshKey` into `study.Mesh.RefusedMesh` and starts the run. A change of the mesh, of the part (including feature edges), or of the version gives a different key, so the question comes again.
- A run with a permitted mesh has the warning "checkMesh does not accept the mesh, and the user permitted this run", and the legend has the word `bad mesh`. ADR-0019 records this decision.
- [ ] **Step 1:** Failing tests: `TestMeshNumbersOfTheLog` (logs of both versions, with 100.824 and 2.54558), `TestEdgesOfAPolygonAreThereOneTime`, `TestEachBadSetIsRead`, `TestLeakPathIsNoBadSet`, `TestRefusedMeshRunsWithItsKey`, `TestKeyChangesWithTheMesh`, `TestKeyStaysWithTheSpeed` (a different inlet speed needs no new question), `TestLegendSaysBadMesh`, `TestLargeMeshShowsTheNearestEdges`, `TestMeshHidesTheResult`.
- [ ] **Step 2:** `make test`. Expected: FAIL. **Step 3:** Implement. **Step 4:** `make gate` PASS.
- [ ] **Step 5:** Solver test `TestBadFacesAreAtTheirPlace` on both versions: the test moves the mesh point nearest to (50, 0, 0) mm by (2, 1.2, 0) mm and starts `checkMesh` again. The set `nonOrthoFaces` has a face less than 3 mm from this point, and `MeshView` works without a solution. Live test `TestShowTheMesh`, picture `mesh`. Commit.

### Task 9: The Way Out of the Domain

**Files:** Create: `flow/picture/leak.go`, `flow/session/leakview.go`, tests; Modify: `flow/pipeline/meshview.go`, `flow/panels/results.go`, `flow/session/{commands,marks}.go`, `livetest/openings_test.go`.

**Interfaces:**

- Produces: `func FindLeakPath(storeRoot, studyID string) (vtp.PolyData, error)` in `flow/pipeline`; `func Leak(path vtp.PolyData) wire.SetClientGraphicsArgs` in `flow/picture` (client `flow.leak`, registered in `drawings` of `marks.go`, lane `overlay`, a line of 3 pixels in the color of an error, a point at each end, and the label "Leak").
- After a run whose reason starts with `leak`, the path shows by itself for the selected study. Two buttons below the callout, **Add inlet** and **Add outlet**, start the tool of plan 2a. The path goes away with the next run, a new opening, a different study, and **Finish Flow**.
- The path is that of the last run. When the part or the study changed after it, the callout says **Stale**.
- [ ] **Step 1:** Failing tests: `TestLeakPathShowsAfterTheRun`, `TestAddOutletFromTheLeak`, `TestLeakPathGoesWithTheNextRun`, `TestLeakOfADamagedFileIsAMessage`, `TestLeakIsInCentimetres`.
- [ ] **Step 2:** `make test`. Expected: FAIL. **Step 3:** Implement. **Step 4:** `make gate` PASS.
- [ ] **Step 5:** Live test `TestLeakShowsTheOpenEnd`: a pipe with only an inlet. The run is **Failed**, the path goes through the open end, and a click on **Add outlet** and on the end face repairs the study. Picture `leak`. Commit.

### Task 10: Live Certification and Documents

**Files:** Create: `livetest/results_test.go`; Modify: `docs/verification/{workbench,laminar-pipe}.md`, `README.md`, `AGENTS.md`, `GLOSSARY.md`, `docs/features/{INDEX,03-flow-domain-and-patches,06-meshing,08-results-and-visualization,12-host-integration-and-verification}.md`, the roadmap.

- [ ] **Step 1:** `TestFromAPressureDropToAForce`: a solved pipe, then a section, streamlines, a probe, and a force, then save, close, and open. The list of the views and all values are there again and are fresh, and **Show results** gives the same picture.
- [ ] **Step 2:** `TestManyViewsStayQuick`: the wall of 128,664 triangles, 3 sections, and 100 streamlines. The view has 50,000 items or fewer, the legend says **reduced**, and the window never stops for more than 1 s.
- [ ] **Step 3:** `make test-solvers` and `make test-live` on v2606 and v2612. Look at each picture in full size, and compare it with the 12-point list of the Design System. Do not change a limit to make a test pass.
- [ ] **Step 4:** One run through MCPBridge from a solved part to a moved section.
- [ ] **Step 5:** Update the documents with the state of each story and the measured values. `make gate` PASS. Commit.
