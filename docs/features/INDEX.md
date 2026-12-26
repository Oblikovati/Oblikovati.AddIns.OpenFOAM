# Oblikovati Flow — Features and User Stories

Specification of the add-in that brings OpenFOAM flow and heat-transfer studies into Oblikovati. OpenFOAM® is a registered trademark of OpenCFD Limited. This offering is not approved or endorsed by OpenCFD Limited.

- **Glossary:** [GLOSSARY.md](../../GLOSSARY.md)
- **Roadmap:** [2026-12-24-roadmap.md](../superpowers/plans/2026-12-24-roadmap.md)
- **Implementation plans:** [plan 1, engine](../superpowers/plans/2026-12-24-internal-laminar-flow.md), [plan 2a, workbench](../superpowers/plans/2026-12-25-flow-workbench.md), [plan 2b, results](../superpowers/plans/2026-12-26-flow-results.md), and [plan 2c, control](../superpowers/plans/2026-12-26-flow-control.md)

## Architecture Decision Records

- [0001 — Stock OpenFOAM as a Separate Process behind a Case Contract](../adr/0001-stock-openfoam-as-a-separate-process-behind-a-case-contract.md)
- [0002 — GPL-3.0-or-later License and an Independent Product Name](../adr/0002-gpl3-license-and-independent-product-name.md)
- [0003 — Runtime Providers and a Tested Version Window](../adr/0003-runtime-providers-and-a-tested-version-window.md)
- [0004 — The Typed Flow Study Is the Authority, and the Case Is an Output](../adr/0004-typed-flow-study-is-the-authority-and-the-case-is-an-output.md)
- [0005 — Expert Overlay instead of Edited Files](../adr/0005-expert-overlay-instead-of-edited-files.md)
- [0006 — One Mesh Region for Each CAD Face, with Patch IDs Owned by the Add-In](../adr/0006-one-mesh-region-per-cad-face.md)
- [0007 — Stock Function Objects Are the Live Channel](../adr/0007-stock-function-objects-are-the-live-channel.md)
- [0008 — `snappyHexMesh` First, with Limits from the Local Cell Size](../adr/0008-snappyhexmesh-first-with-scale-aware-quality.md)
- [0009 — Outcomes from Evidence and Not from the Exit Code](../adr/0009-outcomes-from-evidence.md)
- [0010 — Sampled Surfaces in the Host Viewport, Complete Fields on Disk](../adr/0010-sampled-surfaces-in-the-host-viewport.md)
- [0011 — Study in the Document, Cases in a User Store, and Runs with an Owner](../adr/0011-study-in-the-document-and-cases-in-a-user-store.md)
- [0012 — Versioned Automation Methods for Hand-Offs between Add-Ins](../adr/0012-versioned-automation-for-hand-offs.md)
- [0013 — Studies in a Document Interest Record](../adr/0013-studies-in-a-document-interest-record.md)
- [0014 — Enter the Workbench from the Menu of the Part](../adr/0014-enter-the-workbench-from-the-menu-of-the-part.md)
- [0015 — Results in the Overlay Lane, with a Budget of 100,000 Triangles](../adr/0015-results-in-the-overlay-lane.md)
- [0016 — A Budget of 50,000 Triangles for Results](../adr/0016-budget-of-50000-triangles.md)
- [0017 — A Release for Each API Version, Made by a Tool in Go](../adr/0017-a-release-for-each-api-version-from-a-tool-in-go.md)
- [0018 — Views in the Book, and Samples by Stock Programs](../adr/0018-views-in-the-book-and-samples-by-stock-programs.md)
- [0019 — A Refused Mesh Runs by Its Key](../adr/0019-a-refused-mesh-runs-by-its-key.md)
- [0020 — Outermost-Rim Rule for Openings](../adr/0020-outermost-rim-opening-rule.md)

---

## Principles

1. **The CAD face is the unit of work.** The user gives a condition to a face and reads a result on a face. Mesh regions, dictionaries, and paths are not visible in normal work.
2. **No second program.** Setup, run, monitor, and results are in the Oblikovati window, with its design system, its parameters, and its undo.
3. **An honest number.** Each value has a unit, a definition, and an outcome. A failed, stopped, or stale result never looks like a good one.
4. **Open at each step.** The case is a normal OpenFOAM case. An expert can read it, export it, or add entries to it.
5. **A solver failure is only a solver failure.** OpenFOAM runs in its own processes.
6. **Work continues in the next add-in.** A study from Generative arrives ready to solve, and loads go to CalculiX without a new selection.

---

## Users

| User | Knows | Needs |
|---|---|---|
| Designer | CAD, not CFD | A reliable answer with few choices |
| CFD user | OpenFOAM | Speed, control, and no lock-in |
| Engineer | Verification and reports | Evidence for a decision |
| Script author or agent | The automation interface | Typed methods and stable codes |

---

## Epics

| Epic | Features | Stories | Scope |
|---|---:|---:|---|
| [E01](01-workbench-and-study-lifecycle.md) | 4 | 7 | Tier 4 environment, studies in the document, readiness list, stale results, undo |
| [E02](02-runtime-discovery-and-setup.md) | 4 | 5 | Find, set up, and test a runtime; version window; remote runs |
| [E03](03-flow-domain-and-patches.md) | 5 | 9 | Internal, external, and fluid-body domains; one-click openings; patches with CAD identity; leak display |
| [E04](04-physics-and-fluids.md) | 5 | 8 | Fluid library, laminar and turbulent flow, heat transfer, transient, rotating, porous, free surface |
| [E05](05-boundary-conditions.md) | 5 | 7 | Inlets, outlets, walls, free stream, thermal conditions in user units, consistency checks |
| [E06](06-meshing.md) | 4 | 5 | Mesh from one control, wall layers and y+, mesh inspection, mesh independence |
| [E07](07-solve-and-monitor.md) | 5 | 8 | Background runs, live monitors, stop and continue, honest outcomes, errors that name the CAD face |
| [E08](08-results-and-visualization.md) | 5 | 8 | Fields, sections, streamlines, probes, reports, comparison, ParaView |
| [E09](09-parameters-and-design-points.md) | 3 | 5 | Parameters in and out, design-point tables, goals |
| [E10](10-ecosystem-integration.md) | 5 | 8 | Generative, CalculiX, Elmer, OpenVSP, MotorDesigner, scripts, and agents |
| [E11](11-expert-access-and-case-exchange.md) | 3 | 4 | Complete case export, expert overlay, mesh and case import |
| [E12](12-host-integration-and-verification.md) | 5 | 6 | Isolation, verification cases, host prerequisites, live certification, checks and releases |
| **Total** | **53** | **80** | |

Each feature title has its milestone (M1 to M6). The roadmap describes the milestones.

---

## State of the Stories after Plan 2c

Plan 1 made the engine and the command `flowcase`. Plan 2a made the workbench in the desktop. Plan 2b added result fields (velocity and wall shear stress), sections, streamlines, probes, forces, mesh inspection with bad faces and refused-mesh confirmation, and leak path display. Plan 2c added mass flow inlets, outflow rate outlets, rotating/moving/slip wall controls, the outermost-rim opening rule ([ADR-0020](../adr/0020-outermost-rim-opening-rule.md)), domain preview and movable inside point, local mesh refinement, layer growth, memory estimation with high-memory confirmation, velocity relaxation control and **Continue** from the last time folder, live reported-value curves and live viewport surface updates during a run, and user-ordered run queue controls. This is the state on 2026-12-26.

- **Done** means that each acceptance criterion that belongs to the story has a test or a picture that somebody looked at. A story with one missing criterion is **partly done**.
- The 37 top-level solver tests (45 including subtests) and the 48 live tests pass on v2606 (official image) and on v2612 (our own build of the official source tag; run them again when an official package exists). See the pages for the [laminar pipe](../verification/laminar-pipe.md) and the [workbench](../verification/workbench.md).
- The live tests used private builds of the desktop. No published desktop has the API that Flow needs ([F12.3](12-host-integration-and-verification.md#f123--host-prerequisites)).

Of the 80 stories, 28 are done, 21 are partly done, and 31 are not done.

### Done

| Story | What the user has | Evidence |
|---|---|---|
| US-01.03 | More than one study in a part, a copy, a new name, and a question with the size of the results before a delete | `TestCopyIsIndependent`, `TestDeleteStudyWithResultsAsksFirst`, `TestQuestionBeforeADelete` (live) |
| US-01.04 | The study and its reported values in the document. A save less than 0.4 s after a key does not have the last value | `TestSaveAndOpenKeepsTheValues`, `TestFromAPressureDropToAForce` (live), `TestNewerBookIsNeverWritten` |
| US-01.06 | **Stale** in the tree for each study with a result, in the legend, and in each row of the table | `TestChangedPartIsStale` (live), `TestNewColorIsNotStale`, `TestLostFaceIsAFindingOfItsOpening` |
| US-01.07 | Undo for each edit of a study | `TestUndoRestoresADeletedCondition`, `TestTypingMakesOneUndoStep` |
| US-03.01 | Internal flow domain from the selected solid body with translucent viewport preview before a mesh run and no CAD feature change | `TestDomainPreviewAndInsidePoint` (live, `domain-preview.png`), `TestDomainPreviewShowsWallsAndInsidePoint`, `TestControlWorkflowEndToEnd` (live) |
| US-03.04 | One click on the end face or on the wall of a bore closes the opening. Laterally enclosed internal rims warn (`opening.frontInPart`), while exterior rims on inner L/U faces do not ([ADR-0020](../adr/0020-outermost-rim-opening-rule.md)) | `TestFromAPartToAPressureDrop` and `TestPortIntoAChamberIsTold` (live), `TestAngleInnerOpeningHasNoFrontWarning`, `TestSteppedAndCounterboreStillWarn`, `TestDividedEndFacesAreTheSameFlow` (solver) |
| US-03.06 | Conditions that are bound to face keys, and a witness for each opening. The [README](../../README.md#the-two-input-files) has the limits of the witness: a wrong hole can pass | `TestTwoHundredFacesKeepTheirArea` (solver), `TestWitnessFindsASwappedOrder` |
| US-03.07 | Automatic inside point proven in the fluid, plus 3D drag handle, X/Y/Z inspector fields, and **Reset inside point** with solid-rejection | `TestDomainPreviewAndInsidePoint` (live, `domain-preview-moved.png`), `TestDragInsidePointUpdatesStudy`, `TestDragInsidePointIntoSolidReverts`, `TestCustomInsidePointInSolidIsRefused` |
| US-03.08 | Leak path shown in the viewport after a leak failure, with **Add inlet** and **Add outlet** buttons below the callout | `TestLeakShowsTheOpenEnd` (live), `TestOpenEndLeaks` (solver), `TestLeakPathShowsAfterTheRun` |
| US-05.01 | Velocity, volume flow, mass flow, and total pressure inlets plus static pressure and volume/mass outflow rate outlets in user units | `TestAllInletOutletPairs` (solver, all 6 pairs), `TestMassFlowUnits`, `TestMassFlowOutletUsesRhoOutlet`, `TestPressuresInBar` and `TestControlWorkflowEndToEnd` (live) |
| US-05.02 | An arrow with its value at each opening | `TestArrowsOfTheOpenings`, `TestMarksHaveLidsAndLabels`, live pictures |
| US-05.03 | Each face without a condition is a wall without slip. The tree has their number, and a click highlights them | `TestEachFaceWithoutAConditionIsAWall`, `TestWallsNodeHighlightsTheDefaultWalls` |
| US-05.04 | Slip, moving, and rotating wall conditions with workbench pick tool, cylinder-axis selection, tangent check, and persistence | `TestRotatingPipeWall` and `TestWallThatMovesAlongTheAxis` (solver), `TestWallConditions` (live, `walls.png`), `TestAddRotatingWallUsesCylinderAxis` |
| US-06.01 | Default cell size from the smallest opening, scale-aware quality limits, cell and memory estimates, and pre-solve high-memory confirmation | `TestDefaultMeshIsAccurate` and `TestSmallPipe` (solver), `TestEstimateMemoryBytes`, `TestHighMemoryAsksConfirmationBeforeSolve`, `TestControlWorkflowEndToEnd` (live) |
| US-06.02 | Global cells, layers, editable layer growth, and local face refinement levels (`Add local size`) with cell size readout in mm | `TestLocalMeshRefinesSelectedFace` (solver), `TestLayerGrowthEditInPanel`, `TestAddAndRemoveLocalMeshInSession`, `TestControlWorkflowEndToEnd` (live) |
| US-06.04 | Mesh quality report (cells, non-orthogonality, skewness, layers, failed checks), surface and section mesh view, bad faces at their location, and refused-mesh confirmation by mesh key | `TestShowTheMesh` (live), `TestBadFacesAreAtTheirPlace` (solver), `TestRefusedMeshRunsWithItsKey`, `TestLegendSaysBadMesh` |
| US-07.01 | Background runs using start-time facets, one run at a time, and a user-ordered run queue (**Move up**, **Move down**, **Remove from queue**) | `TestQueueOrderChangesNextRun`, `TestMonitorShowsWaitingQueueOrder`, `TestControlWorkflowEndToEnd` (live, `queue-ordered.png`) |
| US-07.02 | The number of ranks comes from the physical cores and the counted cells of the mesh | `TestRanksComeFromTheCellsOfTheMesh`, `TestSolveUsesTheRanksOfTheFinalMesh`, `TestCountCoresCountsEachSiblingSetOnce` |
| US-07.03 | Live residual curves (log scale), live reported-value curves (`Pressure drop`, `Flow error`), and windowed log updated incrementally | `TestMonitorShowsReportedValueCurves`, `TestCaseEyesFollowsContinuedStartTimeFolder`, `TestLiveMonitorCurvesAndSurface` (live, `live-surface.png`) |
| US-07.04 | Live pressure surface updates in the viewport at write times within the 50,000-triangle budget without overwriting finished results | `TestWallSurfacesUsesVTP`, `TestLiveSurfaceUpdatesViewportDuringRun`, `TestLiveSurfaceNeverOverwritesFinishedResult`, `TestLiveMonitorCurvesAndSurface` (live, `live-surface.png`) |
| US-07.05 | **Stop** keeps the results, and the end of the desktop stops the solver | `TestStopARun` and `TestClosedWindowLeavesNoSolver` (live), `TestStopKeepsTheFields` (solver) |
| US-07.06 | Editable **Velocity relaxation** and **Continue** from the last complete time folder without re-meshing when the mesh key matches | `TestContinueAfterStopAndRelaxationChange` (solver, 1-rank and 2-rank), `TestContinueRefusesChangedMeshKey`, `TestControlWorkflowEndToEnd` (live, `continue-complete.png`), MCPBridge continue run |
| US-07.07 | An outcome from evidence for each run and each value | `TestOnlyCompleteIsASuccess`, `TestMassBalanceIsAPercentageOfTheInflow`, `TestRealDivergenceIsReported` (solver) |
| US-08.01 | Pressure, velocity, and wall shear stress on walls, sections, and streamlines with a shared legend and 50,000-item budget | `TestPressureOnTheWalls`, `TestManyViewsStayQuick` (live), `TestWallShearStressOfThePipe` (solver), `TestOneRangeForAllLayers` |
| US-08.02 | Movable section plane with a manipulator handle, optional cube limit, and sampling without a new solve | `TestDragASection` (live), `TestSectionBesideAnOpeningOfADifferentBranch` (solver), `TestDragOutOfTheFluidGoesBack` |
| US-08.03 | Streamlines from an opening, a line, or a point with deterministic reduction and cut-line / outside-fluid warnings | `TestStreamlines` (live), `TestStreamlinesFromALineAndAPoint` (solver), `TestReducedLinesKeepTheirEnds` |
| US-08.04 | Click a wall, section, or streamline to read the exact nearest sample value without interpolation and keep it as a named probe | `TestReadAValue` (live), `TestReadAtUsesTheCompleteSample`, `TestProbeStaysWhenItsSectionMoves` |
| US-12.02 | One Go module that uses only the standard library and `oblikovati.org/api` | `TestModuleImportsOnlyStandardLibraryAndItself`, `TestOnlyHostPackagesImportTheHostAPI` |

### Partly Done

| Story | Has now | Does not have |
|---|---|---|
| US-01.01 | **Open Flow workbench** in the menu of the part, and **Finish Flow** in the inspector | the ribbon with its panels: the host does not draw it |
| US-01.02 | one tree, one inspector, and one monitor | a picture of the icons in the light theme |
| US-01.05 | the number of missing entries, and **Solve** goes to the first of them | a separate command for the mesh, and the list of the checks for automation |
| US-02.01 | the search for installations and local images, and its result in the tree and in the inspector | the user setting |
| US-02.02 | the choice in the inspector, and `-runtime LABEL` of `flowcase` | a choice that the study keeps, and the version in the shown results |
| US-02.04 | a refusal that names the version and the window, also for openfoam.org | the expert setting |
| US-03.02 | the choice **The body** in the inspector, domain preview, and a solver test of a cylinder | a live test |
| US-03.05 | one patch for each CAD face, with a check of its area, named force groups, and local mesh size face groups | custom names for local mesh face groups and multi-face wall condition groups |
| US-04.01 | water, air, and one oil, with source and temperature range | host materials: they have no viscosity |
| US-04.02 | the Reynolds number, the diameter, and the speed of each opening, and a refusal above 2000 | a recommendation of a flow model |
| US-05.07 | readiness checks (no pressure reference, flow imbalance, duplicate patch, value <= 0), flow-direction check after solve, and solver tests for all 6 valid inlet-outlet pairs (`TestAllInletOutletPairs`) | a check before the mesh run for a condition on a face that is not in the fluid |
| US-07.08 | the error names the opening, and a button selects it | the original text in the inspector. It is only in the log of the panel **Flow run** and in the case folder |
| US-08.05 | a table with pressure drop, pressures, flow rates, flow error, probes, and total, pressure, and viscous forces and moments with row definitions | force coefficients (M2 external flow) |
| US-10.07 | create (a JSON file), run, and read a study from the command line | a tool that makes the snapshot from a CAD model, and the methods `flow.*` |
| US-10.08 | runs through MCPBridge from a new pipe through solve, moved section, and relaxation-changed continue | the methods `flow.*`. MCPBridge has no tool for **OK** in a task panel or for dragging a manipulator handle |
| US-11.01 | `flowcase export` writes a case with `Allrun`, `patches.txt`, and `README.txt` | a test that runs `Allrun` with real OpenFOAM, and a command in the workbench |
| US-12.01 | OpenFOAM runs in its own processes, and the live tests stop, close, and crash during a run | the case export in the browser build, and a test in a browser |
| US-12.03 | the page for the [laminar pipe](../verification/laminar-pipe.md) on v2606 and v2612 | the cases of the later physics models |
| US-12.04 | the [list of the host items](12-host-integration-and-verification.md#f123--host-prerequisites) with their state | an issue and a host test for each gap |
| US-12.05 | 48 live tests on v2606 and v2612, and MCPBridge runs through moved section and continue with pictures | the click on **OK** and handle drag through MCPBridge, and all [12 points of the Design System](../verification/workbench.md#the-12-points-of-the-design-system): 3 passed, 8 passed partly, and 1 failed |
| US-12.06 | the checks of a pull request on GitHub, and all steps of a release as tasks with tests. `make rehearse` does them on a computer | a release. The workflow is off, and [no run on GitHub has proved it](../../RELEASING.md#what-is-not-proved) |

### Not Done

| Plan | Stories |
|---|---|
| 2d | US-02.03, US-08.08, US-10.01 |
| 3 | US-03.03, US-04.03, US-05.05, US-06.03, US-11.02 |
| 4 | US-03.09, US-06.05, US-08.06, US-08.07, US-09.01 to US-09.04, US-10.02, US-10.05 |
| 5 | US-04.04, US-05.06, US-10.03, US-10.04, US-10.06 |
| 6 | US-04.05 to US-04.08, US-09.05, US-11.03, US-11.04 |
| 7 | US-02.05 |

---

## Not in Scope

- Changes to OpenFOAM source code, or a copy of OpenFOAM in the add-in package.
- The openfoam.org line.
- Shape optimization with adjoint solvers, combustion, and particles. An expert can use the overlay or the exported case.
