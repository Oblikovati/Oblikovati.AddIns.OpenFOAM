# Flow Control Implementation Plan (2c: Control of the Case and the Run)

> **For agentic workers:** Implement this plan task-by-task with a review after each task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A user sets all M1 boundary conditions (mass flow inlet, outflow rate outlet, slip, moving, and rotating walls), previews the flow domain and moves the inside point, controls local mesh size, layer growth, and memory limits, continues a stopped or unconverged run after changing relaxation or iterations, watches live reported-value curves and live viewport surface updates during a run, and orders the run queue.

**Architecture:** All new study inputs (`Condition.Origin`, `InsidePointM`, `LocalSizes`, `VelocityRelaxation`) stay in `study.Study` with `omitempty` so older files remain valid. `casegen.MeshKey` already separates mesh inputs from solver-only inputs, so **Continue** reuses the mesh and latest complete time folder whenever the mesh key matches. Live monitoring reads incremental monitor tails across sorted start-time folders and reads binary `vtp` wall surfaces written by `controlDict`'s `surfaces` function object directly without calling `postProcess`.

**Tech Stack:** Go 1.27, `oblikovati.org/api v0.172.0`, OpenFOAM v2606 and v2612; for live tests, a desktop with API 0.172 or later ([F12.3](../../features/12-host-integration-and-verification.md#f123--host-prerequisites)).

**Spec:** [docs/features/INDEX.md](../../features/INDEX.md) (F03.1 preview, F03.2 outermost rim, F03.4 inside point, F05.1, F05.2, F05.5, F06.1 local size, growth, memory, F07.1 queue order, F07.2 live curves and surface, F07.3 continue), ADRs 0004–0019 in [docs/adr/](../../adr/), [GLOSSARY.md](../../../GLOSSARY.md).

**Not in this plan:** plan 2d (exchange with other programs: OpenFOAM setup/settings, `flow.*` automation and Generative import, workbench case export, ParaView, and document-copy collision protection).

## Global Constraints

- Module `oblikovati.org/flow`, `go 1.27.0`. The only dependency is `oblikovati.org/api v0.172.0`. `GOWORK=off`, `CGO_ENABLED=0`.
- Each `.go` file starts with `// SPDX-License-Identifier: GPL-3.0-or-later`. Copy no code from Elmer or CalculiX (GPL-2.0-only).
- Functions 4–20 lines, files below 500 lines, at most 2 indentation levels, no `any`. A public function has a comment with one example. An error names the wrong value and the expected form.
- The import table in [AGENTS.md](../../../AGENTS.md) and `TestPackagesImportOnlyWhatIsPermitted` change together. This plan needs no new row.
- Start programs only from the permitted list of `flow/foamrun`, with an argument list. This plan adds no program.
- The host thread is free, each goroutine starts through `flow/guard`, and each host call uses `api/client`.
- Host geometry, graphics, and handles are in **centimetres**; samples, the study, the book, and reports are in SI.
- Budget for all results together: **50,000** triangles and line segments (ADR-0016). Numbers always come from the complete data.
- Each number carries its outcome and its freshness (ADR-0009).
- Coverage of `./flow/...` above 80 %, duplication below 3 %. `make gate` before each commit. One commit for each task or smaller, no squash.
- `main` is protected: the work is on a branch and goes in with a pull request.
- The text "OpenFOAM" appears in the user interface only where it names the installed program.

## Measured Facts

Measured on 2026-12-26 against `reference/OpenFOAM/` (v2612) and real runs of the 10/100 mm laminar pipe (`23,124` cells, water, mean 2 mm/s) on both v2606 (`opencfd/openfoam-run:2606`) and v2612 (`opencfd/openfoam-default:2612-local-build`). Both versions gave identical physics results.

| Fact | Use |
|---|---|
| `flowRateInletVelocity` with `massFlowRate <kg/s>` requires `rhoInlet <density>` in incompressible `simpleFoam` (`rho` omitted); converges in 110 iters, section drop +1.04 %, centerline -0.37 % | Task 1 |
| `flowRateOutletVelocity` uses `volumetricFlowRate <m3/s>` OR `massFlowRate <kg/s>` with **`rhoOutlet <density>`** (not `rhoInlet`) and `p: zeroGradient`; paired with `totalPressure` inlet (`U` relax 0.7), converges in 132 iters, section drop +1.03 %, centerline -0.38 % | Task 1 |
| `rotatingWallVelocity` requires `origin`, `axis`, `omega` (rad/s, right-hand rule), projects out normal component; pipe bore at 1.0 rad/s converges in 103 iters, interior `mean(u_theta/r) = 0.9945 rad/s` (-0.55 %) | Task 2 |
| Continue from iteration 40 (`startFrom latestTime`, updated `endTime` and `fvSolution` relaxation `0.7`) resumes at iteration 41 and converges at 73 on both 1-rank and 2-rank (`decomposePar -force -latestTime` -> `mpirun -np 2 simpleFoam -parallel` -> `reconstructPar -latestTime`) | Task 5 |
| OpenFOAM `writeFile` writes monitor files into a **new time folder** `postProcessing/<monitor>/<startTime>/` on continue; if `<name>.dat` already exists in `<startTime>/`, OpenFOAM writes `<name>_<startTime>.dat`. Clean `postProcessing/*/<startTime>/` before restarting from `<startTime>` and read across sorted start-time folders | Tasks 5 and 6 |
| `surfaces` in `controlDict` with `surfaceFormat vtp` (no `formatOptions`) writes `postProcessing/surfaces/<time>/walls.vtp` directly readable by `flow/vtp.Read` with identical `Points` and `Triangles` across write times within one run (1-rank and 2-rank). `purgeWrite 2` does not remove old `postProcessing/surfaces/<time>/` folders | Task 6 |
| Measured memory across 23k, 112k, and 342k-cell pipes: `snappyHexMesh` peaks at ~2.3–2.4 KB/cell (+~150 MB base), `blockMesh` ~0.95 KB/bgCell, `simpleFoam` ~1.7 KB/cell + ~30 MB/rank. Linux `MemAvailable:` in `/proc/meminfo` (86.4 GiB) is accurate; `syscall.Sysinfo.Freeram` excludes page cache and is wrong by >55 GiB | Task 4 |

## Review Focus

1. **Outflow-rate mass flow uses `rhoOutlet`, not `rhoInlet`.** A typo causes OpenFOAM to abort with a missing density error. → Task 1
2. **All-flow-rate studies without a pressure reference or with unbalanced inflow/outflow are refused before any program starts.** → Task 1
3. **Outermost-rim rule keeps an opening on the inner side of an L (`AngleSnapshot`) free of warnings while still warning on enclosed internal chambers (`stepped`, `counterbore`).** → Task 3
4. **Continue refuses to run when the mesh changed (`MeshKey` mismatch), preserves `0/` and `<T>/` files, and reads monitor history across `0/` and `<T>/`.** → Task 5
5. **Live surface updates during a run never block the host thread, never exceed 50,000 triangles, and never replace a finished result after the run ends.** → Task 6

---

## File Structure

| Path | Responsibility |
|---|---|
| `flow/study/conditions.go` | new inlet/outlet/wall condition helpers, flow-balance check |
| `flow/domain/outermost.go` | full outermost-rim enclosure check and inside-point check |
| `flow/casegen/localmesh.go` | local refinement levels per patch and memory estimate |
| `flow/pipeline/memory_{linux,windows,darwin,other}.go` | portable stdlib-only available memory query |
| `flow/pipeline/continue.go` | continue from last time folder without re-meshing |
| `flow/pipeline/monitorfiles.go` | read monitor rows across sorted start-time folders |
| `flow/picture/preview.go` | domain preview surface and inside-point marker |
| `flow/panels/{wallpanel,localmeshpanel,queuepanel}.go` | controls for wall conditions, local mesh sizes, and queue order |
| `flow/session/{walls,preview,localmesh,livesurface}.go` | tools and state for wall conditions, domain preview/inside point, local mesh, and live surface |

---

### Task 1: Mass Flow Inlet, Outflow Rate Outlet, and Consistency Checks (F05.1, F05.5)

**Files:** Create: `flow/study/conditions.go`, `flow/study/conditions_test.go`, `solvertest/pairs_test.go`; Modify: `flow/study/{study,quantity,readiness}.go`, `flow/casegen/{fields,monitors,pressure}.go`, `flow/pipeline/{flowdirection,report,solve}.go`, `flow/panels/{openings,openingpanel,edit,texts,view}.go`, `flow/session/{openings,marks}.go`.

**Interfaces:**

- Produces:
  - `study.MassFlow` dimension with units `kg/s`, `g/s`, `kg/h`.
  - `study.ConditionMassFlowInlet = "massFlowInlet"`, `study.ConditionFlowRateOutlet = "flowRateOutlet"`, `study.ConditionMassFlowOutlet = "massFlowOutlet"`.
  - `study.CodeFlowImbalance = "flow.imbalance"`: reported when all openings have fixed flow rates/velocities and net inflow differs from net outflow by more than 0.5 % (alongside `CodePressureNoReference`).
  - `casegen`: `flowRateInletVelocity` with `massFlowRate` + `rhoInlet`, and `flowRateOutletVelocity` with `volumetricFlowRate` or `massFlowRate` + `rhoOutlet` (`p: zeroGradient`).
  - `panels`: `"Inlet, mass flow"`, `"Outlet, volume flow"`, `"Outlet, mass flow"` in opening choices and task panel.

- [x] **Step 1:** Failing tests: `TestMassFlowUnits`, `TestMassFlowInletDictionary`, `TestFlowRateOutletDictionary`, `TestMassFlowOutletUsesRhoOutlet`, `TestFlowImbalanceIsRefused`, `TestOutflowRateZeroIsRefused`, `TestMassFlowReynoldsNumber`, `TestOpeningPanelOffersMassAndOutflowKinds`.
- [x] **Step 2:** `make test`. Expected: FAIL. **Step 3:** Implement. **Step 4:** `make gate` and `make test-race` PASS.
- [x] **Step 5:** Solver test `TestAllInletOutletPairs` in `solvertest/pairs_test.go` on both v2606 and v2612: tests all 6 valid pairs (`velocityInlet`, `flowRateInlet`, `massFlowInlet` × `pressureOutlet`; `totalPressureInlet` × `pressureOutlet`, `flowRateOutlet`, `massFlowOutlet`). Every pair ends `Complete` with section pressure drop within 5 % of analytic. Commit.

### Task 2: Rotating Walls and Workbench Wall Condition Controls (F05.2)

**Files:** Create: `flow/panels/wallpanel.go`, `flow/panels/wallpanel_test.go`, `flow/session/walls.go`, `flow/session/walls_test.go`, `solvertest/walls_test.go`, `livetest/walls_test.go`; Modify: `flow/study/{study,quantity,readiness}.go`, `flow/casegen/{fields,movingwall}.go`, `flow/panels/{view,tree,inspector,edit,parts,texts}.go`, `flow/session/{commands,events,picks,marks,edits,studies,studio,openings,probes,streams,forces}.go`.

**Interfaces:**

- Produces:
  - `study.AngularVelocity` dimension with units `rad/s`, `rpm`, `deg/s`.
  - `study.ConditionRotatingWall = "rotatingWall"` and `Condition.Origin [3]float64` (`json:"origin,omitempty"`).
  - `casegen`: `rotatingWallVelocity` with `origin`, `axis`, `omega` (rad/s), `p: zeroGradient`.
  - Commands `Flow.AddWallCondition` (**Add wall condition**) and removal of wall conditions (`MenuRemove` / **Remove** on wall condition rows under **Walls**).
  - Wall condition pick tool (`accepts: ["face"]`): selects one or more wall faces of the study's body, sets Slip, Moving, or Rotating, speed / angular velocity, and direction / axis (X, Y, Z, and `domain.Face.Axis` of round faces).

- [x] **Step 1:** Failing tests: `TestAngularVelocityUnits`, `TestRotatingWallDictionary`, `TestRotatingWallNeedsAxis`, `TestAddSlipWallInSession`, `TestAddMovingWallInSession`, `TestAddRotatingWallUsesCylinderAxis`, `TestRemoveWallConditionRestoresDefaultWallCount`, `TestTreeListsWallConditionsUnderWalls`.
- [x] **Step 2:** `make test`. Expected: FAIL. **Step 3:** Implement. **Step 4:** `make gate` and `make test-race` PASS.
- [x] **Step 5:** Solver test `TestRotatingPipeWall` on both v2606 and v2612 (bore rotating at 1.0 rad/s -> interior `mean(u_theta/r)` within 5 % of `1.0 rad/s` and axial section pressure drop within 5 % of analytic). Live test `TestWallConditions` in `livetest/walls_test.go` (picture `walls.png`). Commit.

### Task 3: Outermost-Rim Rule, Domain Preview, and Movable Inside Point (F03.1, F03.2, F03.4)

**Files:** Create: `flow/domain/outermost.go`, `flow/domain/outermost_test.go`, `flow/picture/preview.go`, `flow/picture/preview_test.go`, `flow/session/preview.go`, `flow/session/preview_test.go`, `docs/adr/0020-outermost-rim-opening-rule.md`, `livetest/domain_test.go`; Modify: `flow/study/{study,readiness}.go`, `flow/domain/{front,front_test,seed}.go`, `flow/casegen/generate.go`, `flow/panels/{view,inspector,edit,texts}.go`, `flow/session/{commands,events,marks,sections,studio,display,meshview,documents}.go`, `docs/features/INDEX.md`.

**Interfaces:**

- Produces:
  - `study.Study.InsidePointM *[3]float64` (`json:"insidePointM,omitempty"`): nil means automatic `domain.FindSeeds`; non-nil is validated by `domain.CheckInsidePoint(s, snap, cellM, point)` to lie in the fluid and at least 1 surface cell from all patches.
  - `domain/outermost.go`: full outermost-rim check replacing the axis-extent heuristic in `roomInFront`. A rim is flagged with `CodeFrontInPart` only when its front point is enclosed laterally by solid walls (for example a stepped bore or deep counterbore). An opening on the inner side of an L (`AngleSnapshot`) or U-channel escapes laterally to exterior space and gets no warning. Documented in ADR-0020.
  - `picture.PreviewClient = "flow.preview"` and `picture.DomainPreview(surface domain.Surface, inside *domain.Point) wire.SetClientGraphicsArgs`: semi-transparent fluid walls + lids + inside-point marker in centimetres, registered in `drawings` of `marks.go`.
  - Commands `Flow.PreviewDomain` (**Preview domain**) and `Flow.HidePreview` (**Hide preview**), plus `Flow.ResetInsidePoint` (**Reset inside point**). While preview is active, manipulator handle group `flow.insidePoint` lets the user drag the inside point in 3D (reverting with a message if dragged outside the fluid), and the Study panel shows editable X, Y, Z in mm.

- [x] **Step 1:** Failing tests: `TestAngleInnerOpeningHasNoFrontWarning`, `TestSteppedAndCounterboreStillWarn`, `TestTiltedOuterRimRuleIsInvariant`, `TestCustomInsidePointIsUsedInSnappy`, `TestCustomInsidePointInSolidIsRefused`, `TestDomainPreviewShowsWallsAndInsidePoint`, `TestDragInsidePointUpdatesStudy`, `TestDragInsidePointIntoSolidReverts`, `TestPreviewClearsOnFinishAndDocumentSwitch`.
- [x] **Step 2:** `make test`. Expected: FAIL. **Step 3:** Implement. **Step 4:** `make gate` and `make test-race` PASS.
- [x] **Step 5:** Live test `TestDomainPreviewAndInsidePoint` in `livetest/domain_test.go` (picture `domain-preview.png`) and re-run `TestPortIntoAChamberIsTold` to confirm it still passes. Commit.

### Task 4: Local Mesh Size, Layer Growth Control, and Memory Estimate (F06.1)

**Files:** Create: `flow/casegen/localmesh.go`, `flow/casegen/localmesh_test.go`, `flow/pipeline/memory_linux.go`, `flow/pipeline/memory_windows.go`, `flow/pipeline/memory_darwin.go`, `flow/pipeline/memory_other.go`, `flow/pipeline/memory_test.go`, `flow/panels/localmeshpanel.go`, `flow/panels/localmeshpanel_test.go`, `flow/session/localmesh.go`, `flow/session/localmesh_test.go`, `solvertest/localmesh_test.go`; Modify: `flow/study/{study,readiness}.go`, `flow/casegen/{snappy,sizing}.go`, `flow/panels/{view,inspector,edit,tree,meshpanel,texts}.go`, `flow/session/{commands,events,picks,deletion,queue,studio,stale,openings,probes,streams,forces,walls}.go`.

**Interfaces:**

- Produces:
  - `study.LocalMeshSize`: `{ ID, Name string; Patches []PatchID; Level int }` in `study.MeshRequest.LocalSizes` (`json:"localSizes,omitempty"`). `Level` is the surface refinement level (`1..6`, at least `SurfaceLevel`).
  - `casegen.LocalCellM(mesh study.MeshRequest, smallestOpeningM float64, level int) float64`: resulting cell size in metres (`BackgroundM / 2^level`).
  - `casegen.EstimateMemoryBytes(size Sizing, ranks int) int64`: `max(2500*EstimatedCells, 1000*bgCells) + 150 MiB` vs `2000*EstimatedCells + 30 MiB*ranks + 150 MiB`.
  - `pipeline.AvailableMemoryBytes() (int64, bool)`: stdlib-only portable available memory (`MemAvailable:` from `/proc/meminfo` on Linux, `GlobalMemoryStatusEx` on Windows, `vm_stat` on macOS, `0, false` on WASM).
  - Mesh panel gains editable **Layer growth**, **Estimated memory** readout, **Add local size** (`Flow.AddLocalMesh`) face-pick tool showing the resulting cell size in mm, and pre-solve confirmation prompt when estimated memory exceeds available memory (injectable memory probe on `session.Deps` for deterministic tests!).

- [x] **Step 1:** Failing tests: `TestLocalMeshRefinementInSnappyDict`, `TestLocalMeshIncreasesCellEstimate`, `TestEstimateMemoryBytes`, `TestAvailableMemoryLinux`, `TestLayerGrowthEditInPanel`, `TestAddAndRemoveLocalMeshInSession`, `TestHighMemoryAsksConfirmationBeforeSolve`.
- [x] **Step 2:** `make test`. Expected: FAIL. **Step 3:** Implement. **Step 4:** `make gate` and `make test-race` PASS.
- [x] **Step 5:** Solver test `TestLocalMeshRefinesSelectedFace` on both v2606 and v2612: refining the bore face by +1 level produces more cells and more wall faces on that patch than the default mesh and converges `Complete`. Commit.

### Task 5: Relaxation Control and Continue from Last Result (F07.3)

**Files:** Create: `flow/pipeline/continue.go`, `flow/pipeline/continue_test.go`, `flow/pipeline/monitorfiles.go`, `flow/pipeline/monitorfiles_test.go`, `solvertest/continue_test.go`; Modify: `flow/study/{study,readiness}.go`, `flow/casegen/{solver,programs,monitors}.go`, `flow/pipeline/{run,solve,report}.go`, `flow/panels/{view,inspector,edit,results,texts}.go`, `flow/session/{commands,queue,runs,studio,monitor}.go`.

**Interfaces:**

- Produces:
  - `study.StopRules.VelocityRelaxation float64` (`json:"velocityRelaxation,omitempty"`): `0` uses default (`0.7` with total pressure inlet, else `0.9`); explicit value in `(0, 1]` overrides it.
  - `casegen.DecomposeLatest = Step{Program: "decomposePar", Args: []string{"-force", "-latestTime"}}`.
  - `pipeline.MonitorRows(caseFolder, monitor, fileName string) ([]foamlog.Row, error)`: concatenates rows across sorted start-time subdirectories (`0/`, `40/`, ...).
  - `func (e Engine) Continue(ctx context.Context, s study.Study, snap domain.Snapshot, ranks int) (Report, error)` and `ContinueOnCores(ctx, s, snap, physicalCores int) (Report, error)`:
    - Refuses with `NotReadyError` when no existing case/report exists, when `lastTime == ""`, when `MeshKey` does not match, or when `Fingerprint` does not match.
    - Rewrites only solver dictionaries (`controlDict`, `fvSolution`, `fvSchemes`, `decomposeParDict`), cleans `postProcessing/*/<lastTime>/` so OpenFOAM does not create `<name>_<lastTime>.dat`, and runs solver (with `DecomposeLatest` + `ReconstructPar` when `ranks > 1`).
  - Command `Flow.Continue` (**Continue**) shown on a `Stopped` or `NotConverged` run whose mesh key matches; **Velocity relaxation** field in the **Solve** panel.

- [x] **Step 1:** Failing tests: `TestVelocityRelaxationInFvSolution`, `TestVelocityRelaxationRangeCheck`, `TestMonitorRowsJoinsStartTimeFolders`, `TestContinueReusesMeshAndWritesNewSolverDicts`, `TestContinueRefusesChangedMeshKey`, `TestContinueCleansRestartMonitorFolder`, `TestContinueButtonShownOnlyWhenMeshMatches`.
- [x] **Step 2:** `make test`. Expected: FAIL. **Step 3:** Implement. **Step 4:** `make gate` and `make test-race` PASS.
- [x] **Step 5:** Solver test `TestContinueAfterStopAndRelaxationChange` on both v2606 and v2612 (both 1-rank and parallel 2-rank): solve stops at 30 iterations (`NotConverged`), raise `MaxIterations` to 200 and set `VelocityRelaxation = 0.7`, continue without re-meshing -> `Complete` with pressure drop within 5 % of analytic. Commit.

### Task 6: Live Monitor Reported-Value Curves and Live Surface Updates (F07.2)

**Files:** Create: `flow/session/livesurface.go`, `flow/session/livesurface_test.go`, `livetest/monitor_test.go`; Modify: `flow/casegen/{monitors,monitors_test}.go`, `flow/panels/{monitor,monitor_test}.go`, `flow/session/{monitor,monitor_test,display,runs,studio}.go`, `flow/flowtest/pipescripts.go`.

**Interfaces:**

- Produces:
  - `casegen`: `wallSurfaces()` writes `surfaceFormat vtp` (no `formatOptions`) to `postProcessing/surfaces/<time>/walls.vtp`; exports `LiveSurfaceFolder = "postProcessing/surfaces"` and `LiveSurfaceFile(time string) string`.
  - `panels.MonitorView`: adds `Values []Series` (live pressure drop and flow error / opening flows) rendered as a second `PanelPlot` (`ID: "reportedValues"`) beside residuals in the **Flow run** dockable window.
  - `session/monitor.go`: `caseEyes` tails opening pressure and flow monitor files incrementally across active start-time folders (never reloading complete files) and watches `postProcessing/surfaces/` for new `<time>/walls.vtp`.
  - `session/livesurface.go`: updates the viewport `flow.result` graphics from the latest live `walls.vtp` at write times (respecting `picture.Budget`, reusing geometry / updating scalars when point and triangle counts match, with `"Running"` in the legend title, and never overwriting a finished result after the run ends).

- [x] **Step 1:** Failing tests: `TestWallSurfacesUsesVTP`, `TestMonitorShowsReportedValueCurves`, `TestCaseEyesFollowsContinuedStartTimeFolder`, `TestLiveSurfaceUpdatesViewportDuringRun`, `TestLiveSurfaceRespectsTriangleBudget`, `TestLiveSurfaceNeverOverwritesFinishedResult`.
- [x] **Step 2:** `make test`. Expected: FAIL. **Step 3:** Implement. **Step 4:** `make gate` and `make test-race` PASS.
- [x] **Step 5:** Live test `TestLiveMonitorCurvesAndSurface` in `livetest/monitor_test.go` (picture `live-surface.png`) verifying live value curves in the monitor and live surface update during a run. Commit.

### Task 7: User-Ordered Run Queue (F07.1)

**Files:** Create: `flow/panels/queuepanel.go`, `flow/panels/queuepanel_test.go`; Modify: `flow/panels/{view,monitor,inspector}.go`, `flow/session/{commands,queue,queue_test,monitor,studio}.go`.

**Interfaces:**

- Produces:
  - `panels.QueueItem{StudyID, Name string}` on `panels.RunView` (`WaitingItems []QueueItem`) and `panels.MonitorView`.
  - Commands `Flow.QueueUp` (**Move up**), `Flow.QueueDown` (**Move down**), and `Flow.CancelQueued` (**Remove from queue**) operating on the selected waiting study (or row buttons in the Solve/Monitor panel).
  - `runQueue.moveUp(key)` and `runQueue.moveDown(key)` reorder waiting runs within the queue without affecting the currently running study.

- [x] **Step 1:** Failing tests: `TestQueueOrderChangesNextRun`, `TestMoveUpAtTopIsNoOp`, `TestCancelQueuedStudyRemovesIt`, `TestRunningStudyCannotMoveInQueue`, `TestMonitorShowsWaitingQueueOrder`.
- [x] **Step 2:** `make test`. Expected: FAIL. **Step 3:** Implement. **Step 4:** `make gate` and `make test-race` PASS. Commit.

### Task 8: Live Certification, MCPBridge Run, and Documents (F12.4)

**Files:** Create: `livetest/control_test.go`; Modify: `docs/verification/{workbench,laminar-pipe}.md`, `README.md`, `AGENTS.md`, `GLOSSARY.md`, `docs/features/{INDEX,03-flow-domain-and-patches,05-boundary-conditions,06-meshing,07-solve-and-monitor,12-host-integration-and-verification}.md`, `docs/superpowers/plans/2026-12-24-roadmap.md`, `docs/superpowers/plans/2026-12-26-flow-control.md`.

- [x] **Step 1:** `TestControlWorkflowEndToEnd` in `livetest/control_test.go`: mass flow inlet + pressure outlet, local mesh refinement + layer growth, domain preview + inside point, Stop -> change relaxation -> Continue -> Complete, plus queue ordering with two studies.
- [x] **Step 2:** Run full `make test-solvers` and `make test-live` on both v2606 and v2612. Inspect every generated screenshot in full size against the 12-point Design System list. Do not relax any limit.
- [x] **Step 3:** One live run through `Oblikovati.AddIns.MCPBridge` driving a Plan 2c workflow (Stop -> change relaxation -> Continue).
- [x] **Step 4:** Update all verification, feature, roadmap, README, and AGENTS documents with story states and measured values. Run `make gate` and `make test-race`. Commit.
