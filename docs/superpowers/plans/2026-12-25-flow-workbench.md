# Flow Workbench Implementation Plan (2a: from a Part to a Pressure Drop)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A user opens the Flow workbench in the Oblikovati desktop, picks the openings of a part, runs OpenFOAM, and reads a pressure drop with its outcome and the pressure colors on the flow walls.

**Architecture:** A native C ABI library starts one session. One goroutine owns all state and gets events through a mailbox without a limit. Pure functions change a view model into host panels, tree, and graphics. The engine of plan 1 does the work on workers. A shelf stores the studies in an interest record of the document.

**Tech Stack:** Go 1.27, `oblikovati.org/api v0.172.0`, cgo for the library only; OpenFOAM v2606 and v2612; for live tests, a desktop with API 0.172 or later ([F12.3](../../features/12-host-integration-and-verification.md#f123--host-prerequisites) tells which branch of the host has it).

**Spec:** [docs/features/INDEX.md](../../features/INDEX.md) (E01, F02.1, F03.2–F03.4, F04.1, F05.1, F05.2, F06.1, F07.1–F07.4, F08.1, F12.1, F12.4), ADR-0004 to ADR-0015 in [docs/adr/](../../adr/), [GLOSSARY.md](../../../GLOSSARY.md)

**Not in this plan (plan 2b):** sections, streamlines, probes, mesh view, leak path display, setup page with self-test, continue, live field update, mass flow, outflow rate, rotating walls, forces, `flow.*` automation, Generative import, ParaView, an untested version.

## Global Constraints

- Module `oblikovati.org/flow`, `go 1.27.0`. The only dependency is `oblikovati.org/api v0.172.0`. Only `flow/hostlink`, `flow/hosttest`, `flow/panels`, `flow/picture`, `flow/session`, `livetest`, and the root package import it.
- Each `.go` file starts with `// SPDX-License-Identifier: GPL-3.0-or-later`. Copy no code from Elmer or CalculiX (GPL-2.0-only). Copy no code from Generative or OpenVSP; use their patterns only.
- Functions 4–20 lines, files below 500 lines, at most 2 indentation levels, no `any`. A public function has a comment with one example. An error names the wrong value and the expected form.
- No panel, no window, no dialog, no process, and no download at activation: no surface appears.
- Host exports return at once. `Notify` and `Activate` never call the host on the calling thread and never wait.
- Unit tests use no network, no OpenFOAM, no container, and no desktop: `make test`. Solver tests have the build tag `solvers`, live tests have the build tag `live`.
- Coverage of `./flow/...` above 80 %, duplication below 3 %. `make gate` before each commit.
- Host geometry and graphics are in **centimetres**; the study, the case, and all reports are in SI or in the unit of a `study.Quantity`.
- Face keys are the hex texts of `body.list`. A selection of the window gives `face:<hex>`. The prefix is removed when the key enters the add-in.
- Add-in ID `com.oblikovati.flow`, environment ID `com.oblikovati.flow.workbench`, pane `flow.tree`, windows `flow.inspector` and `flow.monitor`, task panel `flow.opening`, graphics clients `flow.result` and `flow.marks`, legend `flow.legend`. Command IDs: `Flow.Open`, `Flow.Finish`, `Flow.NewStudy`, `Flow.DeleteStudy`, `Flow.AddInlet`, `Flow.AddOutlet`, `Flow.RemoveCondition`, `Flow.Solve`, `Flow.Stop`, `Flow.ShowPressure`, `Flow.HideResult`.
- Product name in the user interface: **Flow**. The text "OpenFOAM" appears only where it names the installed program.
- One commit for each task or smaller, no squash. End each commit message with the attribution lines of the session.

## Review Focus

1. **The user changes or closes the document while a run goes on.** The run uses the facets that it started with, its result goes to its own study, and the other document shows nothing of it. → Task 11
2. **A hole changes its order after a change of a dimension.** The opening becomes incomplete with a message, and no other hole is closed. → Task 3
3. **A document has a study book from a newer version, or a damaged one.** The add-in shows it as read-only and never overwrites it. → Task 6
4. **The user types a partial number** (`2.`, an empty field, `2,5`). The study keeps the last good value, the field shows what is wrong, and **Solve** refuses to start with a value that the user does not see. → Task 9
5. **The host closes or the add-in is deactivated during a run.** The solver ends, no container and no panel stays, and the next start works. → Task 11

---

## File Structure

| Path | Responsibility |
|---|---|
| `export.go`, `hostcaller.go`, `export_wasm.go`, `browser.go`, `lifecycle.go`, `journal.go`, `manifest.go`, `manifest.json`, `icon.svg` | C ABI and browser shell, start and end of the session, log without texts of the user |
| `flow/guard/` | The only start of goroutines in the desktop. A panic stops Flow and not the desktop |
| `flow/fluids/` | Fluid library with sources and temperature ranges |
| `flow/studybook/` | All studies of a document: format, codec, random IDs, summary of the last run |
| `flow/hostlink/` | Typed host functions: bodies, facets, axes, shelf, retry of cancelled calls |
| `flow/hosttest/` | `Desk`, a fake host in memory for tests |
| `flow/panels/` | Pure functions: view model to tree, inspector, monitor, task panel |
| `flow/picture/` | Pure functions: sampled surface to graphics and legend, arrows, budget |
| `flow/session/` | Mailbox, documents, edits, stale state, picks, runs |
| `livetest/` | Tests with the real desktop and real OpenFOAM (tag `live`) |

Dependency direction: `study → domain → casegen → pipeline → studybook → hostlink, panels, picture → session → root`. `fluids` imports only `study`. `panels` and `picture` import neither `hostlink` nor `session`.

---

### Task 1: Close the Exit Gate of Plan 1

**Files:**

- Modify: `docs/verification/laminar-pipe.md`, `README.md`, `AGENTS.md`, `docs/features/INDEX.md`, `docs/superpowers/plans/2026-12-24-roadmap.md`, `docs/superpowers/plans/2026-12-24-internal-laminar-flow.md`
- Modify: `flow/vtp/arrays.go` and its tests (remove the byte-count rule `overstatedByWriter`), `solvertest/vtpformat_test.go`

**Interfaces:** Consumes: logs of `make test-solvers` on v2606 and v2612. Produces: nothing for later tasks.

- [ ] **Step 1:** Run `make test-solvers FLOW_RUNTIME="docker 2606 opencfd/openfoam-run:2606"` and the same for v2612. Expected: all tests PASS on both. If a result is outside a limit, find the reason. Do not change the limit.
- [ ] **Step 2:** `TestByteCountOfBinaryConnectivity` prints `is the rule overstatedByWriter necessary: false` on both versions. Remove the rule and its unit tests. Add `TestReadRefusesAWrongByteCount`: a file whose `connectivity` header is 4 times too large gives an error that names the array and the two numbers. Change `TestByteCountOfBinaryConnectivity` so that it fails when a header is wrong.
- [ ] **Step 3:** Run both solver suites again for `vtpformat` and `sample` tests. Expected: PASS.
- [ ] **Step 4:** Write the numbers of the two versions into the verification page, with the origin of each runtime (official image, or compiled from the tag `OpenFOAM-v2612` in a container). Remove each "open" statement that is not true any more. Tick Task 14 Step 5 and Task 16 Step 2 of plan 1.
- [ ] **Step 5:** `make gate`, commit.

### Task 2: Typed Sources of the Case

**Files:** Modify: `flow/casegen/casefiles.go`, `flow/casegen/generate.go`, `flow/pipeline/evidence.go`, `flow/pipeline/stages.go`, `flow/pipeline/report.go`, `cmd/flowcase` where it prints a source, and their tests.

**Interfaces:**

- Produces:

```go
// package study
type SourceKind string
const (
	SourceCondition SourceKind = "condition"
	SourcePatch     SourceKind = "patch"
	SourceField     SourceKind = "field" // a part of the study, for example "mesh" or "stop.maxIterations"
)
type Source struct {
	Kind SourceKind `json:"kind"`
	ID   string     `json:"id"`
}
// package casegen
type SourceMap map[string]study.Source
// package pipeline: StageReport.SourceID string becomes
//	Source *study.Source `json:"source"` // nil when no part of the study is the cause
```

- `pipeline.Report` gets `Format int` with the JSON name `format` and the value 1. A stored report without this number, or with another one, gives an error that names both numbers and says "run the study again".

- [ ] **Step 1:** Failing tests: `TestReportOfAnOldFormatAsksForANewRun`, `TestSourceOfAConditionNamedMesh` (a condition with the ID `mesh` gives `{condition mesh}` for its patch, and `system/snappyHexMeshDict` gives `{field mesh}`), and `TestReportHasATypedSource` (JSON `"source":{"kind":"condition","id":"inlet"}`, and `null` without a source).
- [ ] **Step 2:** Run `make test`. Expected: FAIL (types missing).
- [ ] **Step 3:** Change the types and all uses. No text of the old form stays (`grep -rn SourceID` gives nothing).
- [ ] **Step 4:** `make gate`. Expected: PASS. Commit.

### Task 3: Loop Witness and Face Axis

**Files:** Create: `flow/domain/witness.go`, `flow/domain/axis.go`, tests. Modify: `flow/study/study.go`, `flow/domain/facets.go`, `flow/domain/snapshotjson.go`, `flow/domain/motion.go`, `flow/casegen/generate.go`.

**Interfaces:**

- Produces:

```go
// package study
type LoopWitness struct {
	CenterM [3]float64 `json:"centerM"` // area center of the lid
	AreaM2  float64    `json:"areaM2"`
	Holes   int        `json:"holes"` // all boundary loops of the face without the outline
}
// Opening gets: Witness *LoopWitness `json:"witness,omitempty"`
func (s *Study) SetWitness(patch PatchID, w LoopWitness)
// package domain
type Axis struct{ Origin, Direction Point }
// Face gets: Axis *Axis  (cylinder or cone; nil when the snapshot does not know it)
func Witness(f Face, loop int) (study.LoopWitness, error)
func CheckWitnesses(s study.Study, snap Snapshot) []study.Finding // code "opening.loopChanged", target = patch ID
```

- Rule of `CheckWitnesses`: the distance between a witness and a loop is `|center - center| + |sqrt(area) - sqrt(area)|`. The stored loop must be the nearest loop of the face, with a gap: `own < 0.8 * nextBest`. If not, the finding says that the holes of the face changed and that the user must select the opening again. The outline counts as another loop. For loop 1 of a face with one hole the question is different, see below. An opening without a witness passes, and an opening with loop 0 passes.
- This rule is sufficient only when the number of holes is equal to `Holes`. When it is different, the loop must also be the same hole: `own <= 0.1 * sqrt(witness area)`. If not, the finding is `opening.loopChanged`. Without this, a removed hole gives its number to a different hole without a message. The loops of a cylinder face count in the same way: two ends are one outline and one hole.
- A face with one hole: the finding is given when the outline is clearly nearer to the witness than the hole, `nextBest < 0.8 * own`. It is also given when the outline is the same hole as the witness, `nextBest <= 0.1 * sqrt(witness area)`, and the hole is not. The second part is necessary for a short cylinder side, whose two ends are both near the witness. A hole that moves by 100 mm in a plate of 200 mm passes.
- Accepted limits, a wrong hole passes: a hole is removed while a different one is added, so that the number stays equal, and the hole with the stored number passes by the rules above; the ends of a cylinder side change their numbers, and the selected end is not clearly nearer to the witness than the other end. This can occur when the side turns, or when the selected end of a short or wide side becomes larger (diameter 10 mm, length 2 mm, end 30 % larger). The rule finds most cases, not all.
- Accepted limits, the correct hole of a face with one hole is refused: the hole moves far along a narrow face, a cylinder side moves far along its axis or becomes much longer at the selected end (100 mm to 230 mm; 220 mm passes), or the outline gets the size that the hole had.
- Only the selection of an opening sets the witness, because the witness is part of the study digest.
- `MotionTilt` uses `Axis` when the face has one: the angle between the direction and the axis. For a cone the result is never below its half angle, because a cone does not move on itself along its axis. Without an axis the present rule stays.
- `Fingerprint` does not include the axis. The snapshot format stays 1, and the new JSON field `axis` is optional. The study format stays 1, because no release exists.

- [ ] **Step 1:** Failing tests: `TestWitnessFollowsAMovedHole` (one face, holes of 10 mm and 6 mm; the 10 mm hole moves by 2 mm: no finding), `TestWitnessFindsASwappedOrder` (the 6 mm hole grows to 12 mm, so it becomes loop 1: finding `opening.loopChanged` for both openings), `TestWitnessWithOneHole` (the hole of 10 mm moves by 100 mm in a plate of 200 mm, and by 4 mm in a plate of 20 mm: no finding), `TestWitnessFindsARemovedHole` (10 mm and 6 mm; the 10 mm hole, loop 1, is removed: finding), `TestWitnessAcceptsAnotherHoleRemoved` (the 6 mm hole is removed, the opening is the 10 mm hole: no finding), `TestWitnessFindsARemovedHoleOfThree` (10, 8, and 6 mm; the 10 mm hole is removed: finding), `TestWitnessAcceptsANewHole` (a hole is added, the selected one does not change: no finding), `TestWitnessFindsTheOtherEndOfACylinder` (the selected end becomes 1 % or 12 % larger, or the part turns by 180° around the selected end, or around the origin so that the selected end stays the nearer one: finding), `TestCheckWitnessesHasItsStatedLimits` (each accepted limit), `TestTiltFromTheAxis` (4 irregular facets around a bore with an axis: 0 along the axis, and 31° for a direction 31° away), `TestConeNeverSlides`, `TestSnapshotKeepsTheAxis` (write, read, equal), `TestGenerateRefusesAChangedLoop` (`casegen.Generate` refuses with the finding).
- [ ] **Step 2:** Run, see FAIL. **Step 3:** Implement. **Step 4:** `make gate` PASS. Commit.

### Task 4: Fluid Library and Reynolds Number for the Panel

**Files:** Create: `flow/fluids/library.go`, `flow/fluids/library_test.go`; Modify: `flow/study/readiness.go` (exported Reynolds function), `flow/pipeline/scale.go` or a new `flow/pipeline/ranks.go`.

**Interfaces:**

- Produces:

```go
// package fluids
type Entry struct {
	Name, Source         string
	MinimumC, MaximumC   float64 // valid temperature range
}
func Names() []string // "Water", "Air", "Oil ISO VG 46"
func At(name string, celsius float64) (study.Fluid, error) // error names the range
func Describe(name string) (Entry, error)
// package study
func Reynolds(speedMS, hydraulicDiameterM, kinematicViscosityM2S float64) float64
func (s Study) OpeningReynolds(patch PatchID, hydraulicDiameterM, areaM2 float64) (float64, bool) // false when no condition gives a speed
// package pipeline
func DefaultRanks(physicalCores, estimatedCells int) int // cores-2, at least 1, and at most 1 for each 10,000 cells
func PhysicalCores() int
```

- Water and air: tables from a published source (IAPWS or NIST values), linear interpolation, water 0–100 °C, air −40–200 °C at 101325 Pa. Oil: viscosity from the ISO VG definition (46 mm²/s at 40 °C) with the ASTM D341 form and a second published point. Each entry names its source. The implementer looks the values up and writes the reference into `Source` and into the test. A value without a published source is not permitted: then the fluid is left out, and the report says so.
- [ ] **Step 1:** Failing tests: water at 20 °C = 998.2 kg/m³ (±0.1) and 1.0034e-6 m²/s (±0.5 %), air at 20 °C = 1.204 kg/m³ (±0.5 %) and 1.516e-5 m²/s (±1 %), oil at 40 °C = 46e-6 m²/s, water at 120 °C is an error that contains `0` and `100`; `DefaultRanks(16, 23124) == 2`, `DefaultRanks(16, 1_000_000) == 14`, `DefaultRanks(2, 1_000_000) == 1`, `DefaultRanks(16, 100) == 1`.
- [ ] **Steps 2–4:** FAIL, implement, `make gate` PASS, commit.

### Task 5: Host Link and Fake Desk

**Files:** Create: `flow/hostlink/{link,patient,bodies,shelf}.go`, `flow/hosttest/{desk,part}.go`, tests; Modify: `go.mod`, `go.sum`, `boundary/boundary_test.go`.

**Interfaces:**

- Consumes: `domain.Axis` (Task 3). `client.Caller` is `interface{ Call(method string, req []byte) ([]byte, error) }`.
- Produces:

```go
// package hostlink
func Patient(c client.Caller, wait func(time.Duration)) client.Caller
type Link struct{ /* *client.Client */ }
func New(c client.Caller) Link
func (l Link) Client() *client.Client
type Document struct { ID uint64; Name, Type string; Active bool }
func (l Link) ActiveDocument() (Document, bool, error)
type Body struct { Key, Name string; Index, GeometryIndex int; FaceKeys []string } // GeometryIndex counts no surface bodies
func (l Link) SolidBodies() ([]Body, error)
func (l Link) ReadFacets(b Body, toleranceCM float64) (domain.Snapshot, error) // with axes, in metres
func (l Link) ReadForStudy(s study.Study, bodyKey string) (domain.Snapshot, error)
func FaceKey(reference string) (string, bool) // "face:<hex>" or "<hex>" to "<hex>"
const InterestClient, InterestName = "com.oblikovati.flow", "studies"
func (l Link) LoadBook(document uint64) (raw string, found bool, err error)
func (l Link) SaveBook(document uint64, raw string) error
// package hosttest
type Desk struct{ ... } // implements client.Caller
func NewDesk() *Desk
func (d *Desk) AddPart(name string, snap domain.Snapshot) uint64      // the snapshot is in metres
func (d *Desk) ReplaceGeometry(document uint64, snap domain.Snapshot) // sends model.changed
func (d *Desk) Activate(document uint64)
func (d *Desk) Undo()                                                 // takes back the last interest edit
func (d *Desk) OnEvent(func(raw []byte))
func (d *Desk) Calls() []string
func (d *Desk) FailNext(method, message string)
func (d *Desk) Pane(id string) (wire.BrowserPaneSpec, bool)
func (d *Desk) Window(id string) (wire.DockableWindowSpec, bool)
func (d *Desk) TaskPanel(id string) (wire.TaskPanelSpec, bool)
func (d *Desk) Graphics(client string) (wire.SetClientGraphicsArgs, bool)
func (d *Desk) Legends() []wire.ViewportLegendSpec
```

- `Patient` repeats a call only when the error contains `cancelled before execution`, at most 12 times, 250 ms apart. The texts `may still execute` and `was not accepted` are returned at once.
- `ReadFacets` calls `body.calculateFacets` one time and divides the triangles with `indexCountPerFace` in the order of `faceKeys`. A different number of counts and keys is an error. Vertices with equal coordinates become one vertex in each face. Axes come from `body.faceGeometry` with `GeometryIndex`, only for cylinders and cones. The host has an answer for each kind of surface, so a failure there is an error that names the face and the body, and an axis is never lost without a message.
- `ReadForStudy`: first pass with `0.0005` of the diagonal of the body, then the hydraulic diameter D of the smallest opening of the study, then the final pass with `0.0005 * D`. A study without an opening keeps the first pass. The same part and study always give the same fingerprint.
- `SaveBook` writes one record `{clientId, name, interestType: 68866, dataVersion: 1, clientData}`.
- `Desk` refuses what the live host refuses: a second command with one ID, a command ID with a hyphen, a layout with an unknown window, a patch with an unknown control, NaN in graphics, a pick kind other than face, surface, clientGraphics, pointCloud. One table test has a row for each rule.
- [ ] **Step 1:** Failing tests: `TestPatientRepeatsOnlyCancelledCalls`, `TestReadFacetsGivesEachFaceItsTriangles` (pipe snapshot in the desk, read back: equal areas for each key, metres), `TestGeometryIndexSkipsSurfaceBodies`, `TestReadForStudyIsRepeatable`, `TestToleranceFollowsTheSmallestOpening` (last tolerance call is `0.0005 * D` in cm), `TestBookSurvivesInTheRecord`, `TestFaceKeyForms`, `TestDeskRefusesWhatTheHostRefuses` (table), and in `boundary`: only the permitted packages import `oblikovati.org/api`.
- [ ] **Steps 2–4:** FAIL, implement, `make gate` PASS, commit.

### Task 6: Study Book

**Files:** Create: `flow/studybook/{book,codec,ids,summary}.go`, tests. Modify: `flow/pipeline` (`StageReport.Detail`), `cmd/flowcase`.

`Reason` and `Warnings` of a report have only sentences of Flow, and `Detail` of a stage has the text of a program, of its log, or of the system. The book never takes `Detail`.

**Interfaces:**

- Consumes: `study.Study`, `pipeline.Report`, `pipeline.ReportedValue`.
- Produces:

```go
const Format = 1
const LargeBook = 256 * 1024 // bytes; the session shows a warning above it
type RunSummary struct {
	StudyDigest, Fingerprint, RuntimeLabel string
	Version  foamrun.Version
	Outcome  pipeline.Outcome
	Reason   string
	Source   *study.Source
	Values   []pipeline.ReportedValue
	Warnings []string
}
type Entry struct {
	Study       study.Study
	BodyKey     string
	Fluid       FluidChoice // Name and Celsius of the library, or Name "" for own values
	Run         *RunSummary
}
type FluidChoice struct { Library string; Celsius float64 }
type Book struct { Format int; Entries []Entry }
func Summarize(r pipeline.Report) RunSummary
func Encode(b Book) (string, error)
func Decode(raw string) (Book, error)
type NewerFormatError struct{ Found, Supported int }
func (b *Book) Add(name, bodyKey string) *Entry // the study ID is "S" and 12 random characters of rand.Text
func (b *Book) Copy(id string) (*Entry, error)  // new ID, no run
func (b *Book) Remove(id string) error
func (b *Book) Find(id string) (*Entry, bool)
func (e Entry) Freshness(fingerprint string) Freshness // NoRun, Fresh, Stale
```

- All JSON fields have explicit lower-case tags. `Decode` refuses unknown fields, duplicate study IDs, and content after the value. A newer format gives `NewerFormatError`. An empty text is an empty book.
- `RuntimeLabel` can contain a local path. The document goes to other persons, so the book stores only the kind and the version, for example `docker 2606` or `native 2612`.
- [ ] **Step 1:** Failing tests: round trip is equal; `TestNewerBookIsRefusedByNumber`; `TestUnknownFieldIsRefused`; `TestCopyIsIndependent`; `TestSummaryHasNoPath` (label `native 2612 /opt/of` gives no `/`); `TestFreshness` (changed study digest or fingerprint: Stale); IDs pass `pipeline.Store.CaseFolder`.
- [ ] **Steps 2–4:** FAIL, implement, `make gate` PASS, commit.

### Task 7: Library Shell and Session Start

**Files:** Create: `export.go`, `hostcaller.go`, `export_wasm.go`, `browser.go`, `lifecycle.go`, `journal.go`, `manifest.go`, `manifest.json`, `icon.svg`, `flow/guard/guard.go`, `flow/session/{session,mailbox,workbench,hostline,events,automation}.go`, `flow/foamrun/{newrunner,process_other}.go`, `flow/pipeline/userstore.go`, `flow/hosttest/shell.go`, `boundary/goroutines_test.go`, tests; Modify: `flow/foamrun/runner.go`, `flow/pipeline/solve.go`, `cmd/flowcase`, `Makefile`, `.gitignore`, `.golangci.yml` if cgo needs it, `AGENTS.md`.

**Interfaces:**

- Consumes: `hostlink.New`, `hostlink.Patient`, `hosttest.Desk`.
- Produces:

```go
// package session
type Deps struct {
	Host      client.Caller
	Probe     foamrun.SystemProbe
	Runner    foamrun.Runner
	Window    foamrun.Window
	StoreRoot func() (string, error)
	Cores     int
	Log       *slog.Logger
	Every     func(time.Duration) (<-chan time.Time, func()) // ticker, replaced in tests
}
type Session struct{ ... }
func New(d Deps) *Session
func (s *Session) Start()             // returns at once
func (s *Session) Notify(raw []byte)  // copies nothing, returns at once, never calls the host
func (s *Session) Automation(method string, req []byte) ([]byte, error) // in this plan only "automation.describe"
func (s *Session) Shutdown()          // ends runs, waits for all workers, removes panels, graphics, legend, pane
func (s *Session) Settle()            // for tests: waits until the mailbox is empty and no short work runs
```

- One goroutine reads the mailbox and owns the state. A worker gives its result back with a post to the mailbox. All goroutines start through `flow/guard` and are in one wait group. A panic stops Flow and not the desktop: the status bar shows "Flow stopped after an internal error. Deactivate and activate the add-in." A post after the close returns false.
- `Start` registers only the missing commands (`commands.list` first), the environment with the ribbon tab `Flow` and the exit label `Finish Flow`, and a row "Open Flow workbench" in the context menu of the kind `document`. It makes no pane and no window ([ADR-0014](../../adr/0014-enter-the-workbench-from-the-menu-of-the-part.md)).
- `Flow.Open` (command or menu) makes the pane `flow.tree` and the window `flow.inspector`, then activates the environment. When no part is active, it makes nothing and shows the status text "Open a part to use Flow." While the workbench is open, `Flow.Open` shows each closed or missing surface again, and it activates the environment only when it is not active. The tree shows one line "No study yet" until Task 9. `Flow.Finish` exits the environment and removes the pane, the inspector, the result graphics, and the legend. A `command.started` of a different add-in has no effect.
- The user store root moves from `cmd/flowcase` to `pipeline.UserStoreRoot(goos string, env func(string) string) (string, error)`, so that both use one rule.
- Manifest: `id com.oblikovati.flow`, `displayName Flow`, `version 0.1.0`, `license GPL-3.0-or-later`, `apiCompat 0.172`, `uiTier workbench`, and only the capabilities that the add-in uses. Icon: SVG 1.1, view box 32, no text element.
- `Makefile`: `build` (header copied from the API module each time, `CGO_ENABLED=1 go build -buildmode=c-shared -o build/oblikovati-flow.so .`), `build-wasm`, `install ADDINS_DIR=<folder>` (no default folder), `test-race`. `gate` also runs `build` and `build-wasm`.
- `flow/foamrun` does not compile for `js/wasm` today, because the process functions exist only for Unix and Windows. Add a file with the build tag for all other systems whose functions refuse with "A solve needs the desktop". `make gate` then also compiles `./flow/...` for `js/wasm` and for `windows`.
- The browser build has the same session with a runner that refuses each program with "A solve needs the desktop".
- [ ] **Step 1:** Failing tests: `TestStartShowsNothing` (no pane, no window, no dialog, no environment active, no probe call), `TestSecondStartRegistersNothingTwice`, `TestOpenNeedsAPart`, `TestOpenTwice`, `TestFinishRemovesTheSurfaces`, `TestOpenAfterFinish`, `TestSessionStopsAfterAPanic`, `TestNotifyNeverCallsTheHostOnItsThread` (the desk blocks each call; `Notify` returns in 50 ms), `TestShutdownRemovesEachSurface`, `TestShutdownWaitsForTheStart`, `TestAutomationWithoutASession`, manifest test (JSON is valid, ID equal to the constant).
- [ ] **Step 2:** FAIL. **Step 3:** Implement.
- [ ] **Step 4:** `make gate` and `make test-race` PASS. `nm -D build/oblikovati-flow.so` shows `ObkAddInId`, `ObkAddInManifest`, `ObkAddInApiMajor`, `ObkAddInApiMinor`, `ObkAddInActivate`, `ObkAddInDeactivate`, `ObkAddInNotify`, `ObkAddInAutomation`, `ObkFree`. Commit.

### Task 8: Live Test Harness

**Files:** Create: `livetest/desktop.go`, `livetest/part.go`, `livetest/start_test.go` (all with the tag `live`); Modify: `Makefile`, `.golangci.yml` (build tag), `AGENTS.md`.

**Interfaces:**

- Produces:

```go
type Desktop struct{ ... }
func Open(t *testing.T) *Desktop // starts FLOW_DESKTOP with --automation-listen, a new OBK_CONFIG_DIR, and OBK_ADDINS_DIR with only this add-in
func (d *Desktop) Client() *client.Client
func (d *Desktop) Picture(name string)                       // captureWindow into FLOW_LIVE_OUT/<test>/<name>.png, two captures
func (d *Desktop) Click(x, y float64)
func (d *Desktop) WaitFor(what string, limit time.Duration, ready func() bool)
func (d *Desktop) Pipe(boreMM, outerMM, lengthMM float64) wire.BodyInfo // sketch with two circles and an extrusion along X
func (d *Desktop) SaveCloseOpen() uint64
```

- `make test-live FLOW_DESKTOP=<program> FLOW_RUNTIME="<label>" [FLOW_LIVE_OUT=<folder>]` builds the add-in first. Without `FLOW_DESKTOP` the tests fail and say what is necessary. The harness does not start a display. `AGENTS.md` gives the command with the `tools/with-xvfb.sh` of the host and the software Vulkan driver.
- [ ] **Step 1:** `TestAddInStartsQuietly`: `addins.list` has `com.oblikovati.flow` with `activated`, no dockable window and no browser pane of the add-in exists. `TestOpenWorkbench`: `commands.execute Flow.Open` shows the windows, picture `workbench`. `TestAttributesAreStillNotSaved`: writes an attribute, saves, opens; the test **passes** when the value is lost and fails with "the host saves attributes now: see ADR-0013" when it is kept. `TestRecordSurvives`: the same with the interest record, which must be kept.
- [ ] **Step 2:** Run with the desktop. Expected: PASS. Look at each picture.
- [ ] **Step 3:** `make gate`, commit.

### Task 9: Studies, Tree, and Inspector

**Files:** Create: `flow/panels/{view,tree,inspector,texts}.go`, `flow/session/{documents,edits,stale}.go`, tests.

**Interfaces:**

- Consumes: Tasks 4–7.
- Produces:

```go
// package panels
type View struct {
	Document   string
	ReadOnly   string // reason, or ""
	Studies    []StudyView
	Selected   string // study ID
	Bodies     []BodyChoice
	Runtimes   []string
	Runtime    string
	Run        RunView
}
type StudyView struct {
	Entry     studybook.Entry
	Findings  []study.Finding
	Freshness studybook.Freshness
	Openings  []OpeningView
	EstimatedCells int
	Drafts    map[string]string // control ID to the text that is not valid
}
type OpeningView struct { Patch study.PatchID; Condition study.Condition; Reynolds float64; Known bool }
type BodyChoice struct { Key, Name string }
type RunView struct { StudyID, Stage string; Iteration, Maximum int; Waiting int }
func Tree(v View) wire.BrowserPaneSpec
func Inspector(v View) wire.DockableWindowSpec
type Edit struct { StudyID, Control, Text string }
func Apply(e Edit, entry studybook.Entry, bodies []BodyChoice) (studybook.Entry, error)
```

- Node IDs: `study/<id>`, `study/<id>/fluid`, `…/openings`, `…/opening/<patch>`, `…/walls`, `…/mesh`, `…/solve`, `…/results`. Each node has a status and a badge text, so that the state is not only a color: `Ready`, `n missing`, `Stale`, `Complete`, `Not converged`, `Diverged`, `Stopped`, `Failed`.
- Control IDs in the inspector: `name`, `body`, `domain`, `fluid`, `temperature`, `density`, `viscosity`, `value:<condition>`, `unit:<condition>`, `kind:<condition>`, `cells`, `layers`, `iterations`, `runtime`. A readout shows the Reynolds number of each opening with the diameter and the speed, and the estimate of the cells.
- `Apply` permits a decimal point only. An error gives the text, the expected form, and one example, for example `"2,5": expected a number with a point, for example 2.5`. The session keeps the study, stores the draft text, and shows the error in `validationText`. **Solve** refuses to start while a draft exists.
- The host sends each key. The session waits 400 ms after the last key of one control before it saves, so that the undo history has one step for one value. A command, a change of the document, and a shutdown save at once.
- A save writes the book. After each `model.changed`, also that of its own save, the session reads the book and compares its raw text (undo). 500 ms after the last event, it reads the geometry of the body of the selected study on a worker and compares the fingerprints. It does not look for the event of its own save, because the host can send one event for two changes. A different fingerprint or a different digest makes the results **Stale**. The name of the study is not in the digest. A lost face key gives the finding `face.lost` for its condition only.
- `document.activated` with a new `id` changes the book. An event with the same `id` changes nothing. A document that is not a part shows "Open a part to use Flow".
- A book that cannot be read, or a newer one, sets `ReadOnly`. Then no path writes to the document.
- After activation of the workbench, runtimes are searched on a worker. The tree shows the result. No process starts before that.
- [ ] **Step 1:** Failing tests for `panels` (golden JSON for an empty document, a new study, a ready study, a stale study, a read-only book) and for `session` with the desk: `TestNewStudyIsSavedInTheDocument`, `TestTypingMakesOneUndoStep`, `TestPartialNumberKeepsTheStudy`, `TestSolveRefusesADraft`, `TestUndoRestoresADeletedCondition`, `TestOwnSaveIsNotStale`, `TestChangedPartIsStale`, `TestNewColorIsNotStale`, `TestNewerBookIsNeverWritten`, `TestTwoDocumentsWithOneName`, `TestDeleteStudyWithResultsAsksFirst` (a prompt names the size of the case folder).
- [ ] **Steps 2–4:** FAIL, implement, `make gate` and `make test-race` PASS, commit.
- [ ] **Step 5:** Live: `TestStudyStaysInTheDocument`: new study, value change with `dockableWindows.setValue`, save, close, open: the inspector shows the value. Look at the picture `inspector`.

### Task 10: Openings by a Click

**Files:** Create: `flow/session/{picks,openings}.go`, `flow/panels/openingpanel.go`, `flow/picture/arrows.go`, tests.

**Interfaces:**

- Consumes: `domain.BoundaryLoops`, `domain.LidForLoop`, `domain.Witness`, `Study.AddOpening`, `Study.SetWitness`.
- Produces:

```go
// package panels
type OpeningDraft struct {
	Inlet    bool
	FaceKey  string
	Loops    []LoopChoice // the holes, largest first; the face itself last
	Selected int
	Kind     study.ConditionKind
	Value    study.Quantity
	Problem  string
}
type LoopChoice struct { Loop int; DiameterMM float64; Center domain.Point }
func OpeningPanel(d OpeningDraft) wire.TaskPanelSpec // ID "flow.opening", OK disabled while Problem is not empty
// package picture
type Arrow struct { At, Direction domain.Point; LengthM float64; Inlet bool; Label string }
func Marks(arrows []Arrow, lids []domain.Face) wire.SetClientGraphicsArgs // client "flow.marks", lane overlay
```

- `Flow.AddInlet` and `Flow.AddOutlet` show the task panel and start `interaction.beginPick` with `accepts: ["face"]`, `multi: true`, and the pick ID `flow.opening`. A click on a face reads the loops. One hole is selected at once. More holes give a list, largest first, and the selected one shows its lid. A face without a hole offers the face itself (for a fluid body). A loop that is not flat gives the text of the engine as `Problem`.
- A pick on a body that is not the body of the study, or on an opening that has a condition, is a `Problem` and changes nothing.
- OK makes the opening, the witness, and the condition in **one** edit. Cancel, Escape, a pick from a different add-in, or a different document closes the panel and changes nothing.
- Each opening has a lid and an arrow with its value, for example `0.5 l/min`. The arrow of an inlet points into the fluid. The length is 1.5 times the hydraulic diameter. Color tokens: inlet teal, outlet amber.
- A select of an opening node or of `walls` in the tree highlights its faces.
- [ ] **Step 1:** Failing tests with the desk: `TestOneClickClosesAPipeEnd`, `TestFaceWithTwoHolesAsks`, `TestCancelLeavesNoTrace` (raw book is equal), `TestPickOfAnotherAddInEndsTheTool`, `TestSecondConditionOnOneOpeningIsRefused`, `TestArrowPointsIntoTheFluid`, `TestArrowLengthsInCentimetres`, `TestWallsNodeHighlightsTheDefaultWalls`.
- [ ] **Steps 2–4:** FAIL, implement, `make gate` PASS, commit.
- [ ] **Step 5:** Live: `TestPickBothEnds` (from Task 13 a part of `TestFromAPartToAPressureDrop`): `viewport.click` on each end face; the readiness list is empty. Look at the picture `openings`.

### Task 11: Run, Monitor, and Outcome

**Files:** Create: `flow/session/{runs,queue,monitor}.go`, `flow/panels/monitor.go`, `flow/panels/results.go`, tests.

**Interfaces:**

- Consumes: `pipeline.Engine.Run`, `pipeline.Progress`, `foamlog.Tail`, `casegen.ResidualFile`, `pipeline.DefaultRanks`, `studybook.Summarize`.
- Produces:

```go
// package panels
type MonitorView struct {
	Study, Stage string
	Iteration, Maximum int
	Residuals []Series // one for each column of the residual file
	Log       []string // the newest 500 lines
	Running, Waiting bool
}
type Series struct { Name string; X, Y []float64 }
func Monitor(v MonitorView) wire.DockableWindowSpec
func Results(e studybook.Entry, f studybook.Freshness) []wire.PanelControlSpec // a callout with the outcome, a table of values, a list of warnings
```

- `Flow.Solve` selects the first missing item when a finding exists, and starts nothing. If it is ready, the session reads the facets on a worker and starts `Engine.Run` with the study of this moment. One run goes at a time. More runs wait in order, and the tree shows `Waiting`. A second **Solve** for the same study while it runs or waits has no effect and gives a status text.
- Each second a worker reads the new residual rows and sends one patch of the monitor. A plot has at most 2,000 points for each curve; above it, each second point of the older half is removed. The log view gets lines in groups, at most one host call each second.
- `Flow.Stop` cancels the run (the engine writes the stop file first), or removes a waiting run.
- The end of a run goes to the study with its ID in the book of its **own** document. If this document is not active, the session keeps the summary in memory and writes it when the document is active again. If it is closed, the report stays in the case folder, and a status text says so. The next open of the document finds the report by the study ID, the digest, and the fingerprint, and offers it.
- The outcome callout has the outcome word, the reason, and, for a source, a button that selects the condition or the face in the tree. The text of the fatal block is in the log view. Only `Complete` has the severity "success". Each warning of the report is in the list.
- `Shutdown` cancels the run, waits for the end of the program or container, and then removes the surfaces.
- [ ] **Step 1:** Failing tests with `flowtest.PipeRunner` and the desk: `TestSolveGivesThePressureDrop` (value and unit in the table), `TestSolveWithAMissingInletSelectsIt`, `TestTwoRunsWaitInOrder`, `TestRunKeepsItsFacets` (geometry changes during the run: result is Stale, fingerprint is that of the start), `TestResultGoesToItsOwnDocument`, `TestDocumentClosedDuringARun`, `TestStopKeepsResults`, `TestFailureNamesTheCondition`, `TestWarningsAreVisible`, `TestMonitorSendsOneCallEachSecond`, `TestPlotStaysBelowItsLimit`, `TestShutdownEndsTheRun`, `TestNoRuntimeKeepsSetupAvailable`.
- [ ] **Steps 2–4:** FAIL, implement, `make gate` and `make test-race` PASS, commit.

### Task 12: Pressure on the Flow Walls

**Files:** Create: `flow/picture/{surface,legend,reduce}.go`, `flow/session/display.go`, tests; Modify: `flow/casegen/sampling.go`, `flow/pipeline/sample.go`, `solvertest/sample_test.go`.

**Interfaces:**

- Produces:

```go
// package casegen
type PatchSample struct { Name string; Patches []study.PatchID }
// SampleRequest gets: Patches []PatchSample
func PatchFile(request File, time, name string) string
// package picture
const Budget = 100_000 // triangles for all results together (ADR-0015)
type Shown struct {
	Title, Unit string
	Outcome     pipeline.Outcome
	Stale       bool
	Study       string
	Values      []float64 // one for each point of the shape, in Unit
}
func ResultSurface(p vtp.PolyData, s Shown, budget int) (wire.SetClientGraphicsArgs, wire.ViewportLegendSpec, error)
func Reduce(p vtp.PolyData, values []float64, budget int) (vtp.PolyData, []float64)
```

- `PatchSample` uses the `surfaces` function object with `type patch` and `interpolate true`. An empty list of patches means all wall patches that are in the fluid. A patch that is not in the mesh is refused by name.
- Pressure in the display is `casegen.StudyPressurePa` of `p`. Map `obk.coolwarm` with the center at the reference pressure when values are on both sides of it, and `obk.viridis` when they are on one side. The unit is the unit of the first pressure condition of the study.
- Legend title: `Pressure, <study>`, and the outcome word when it is not `Complete`, `Stale` when it is stale, and `reduced` above the budget.
- `Reduce` merges points on a grid of cells and removes triangles that become a line. It is deterministic, and a value of a merged point is the mean. The result has at most `budget` triangles. NaN values are refused before the host call.
- Lane `overlay`. A result that becomes stale keeps its colors and gets the new legend title. `Flow.HideResult`, a different document, and **Finish Flow** delete graphics and legend together. A return to the study shows the result again only after `Flow.ShowPressure`.
- After a `Complete`, `NotConverged`, or `Stopped` run the display opens by itself for the selected study.
- [ ] **Step 1:** Failing tests: `TestPatchSampleInTheDictionary`, `TestUnknownPatchIsRefused`, `TestSurfaceIsInCentimetresAndPascal`, `TestLegendSaysNotConverged`, `TestLegendSaysStale`, `TestCenterOfColorsIsTheReference`, `TestReduceKeepsTheBudgetAndTheRange`, `TestReduceIsDeterministic`, `TestHideRemovesTheLegend`, `TestNaNIsRefused`.
- [ ] **Step 2:** Solver test `TestWallPressureOfThePipe` on v2606 and v2612: mean pressure of the bore ring between 45 and 55 mm is within 5 % of the analytic value at 50 mm.
- [ ] **Steps 3–4:** Implement, `make gate` PASS, commit.

### Task 13: Live Certification

**Files:** Create: `livetest/workflow_test.go`, `docs/verification/workbench.md`.

- [ ] **Step 1:** `TestFromAPartToAPressureDrop`: a new part, pipe with a bore of 10 mm, outer diameter 16 mm, length 100 mm; `Flow.Open`, `Flow.NewStudy`, water at 20 °C, inlet by a click with `0.00942478 l/min` (2 mm/s), outlet by a click with `0 Pa`, `Flow.Solve`. Expected: `Complete`, and the pressure drop is within 5 % of the value of `solvertest` for the same pipe. Pictures: `empty`, `openings`, `running`, `result`.
- [ ] **Step 2:** `TestChangedPartIsStale`: change the length parameter to 120 mm: tree, legend, and table say **Stale**. Undo: they are fresh again.
- [ ] **Step 3:** `TestDeactivateDuringARun`: `addins.deactivate` while the solver runs. Expected: no container `flow-*`, no window, no legend. `addins.activate`: the workbench opens again.
- [ ] **Step 4:** `TestSaveAndOpenKeepsTheValues`: the table has the same values and the outcome after save, close, and open.
- [ ] **Step 5:** Run all live tests on v2606 and v2612. Look at each picture and compare it with the 12-point list of the Design System. Correct each defect. Write the result of each point, also a failed one, into `docs/verification/workbench.md`.
- [ ] **Step 6:** `make gate`, commit.

### Task 14: Documents

- [ ] **Step 1:** Update `README.md` (install and first study), `AGENTS.md` (packages, targets, live tests), `docs/features/INDEX.md` (state of the stories), F01–F12 where an acceptance criterion changed by ADR-0013 to ADR-0015, F12.3 (state of each host item on `rust` and `next/live`, and the two new gaps: attributes are not saved, ribbon and environments are not drawn), and the roadmap (plans 2a and 2b).
- [ ] **Step 2:** Measure coverage and duplication and write them down. `make gate` PASS. Commit.
