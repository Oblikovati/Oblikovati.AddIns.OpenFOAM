# Verification: Workbench in the Desktop

This page shows what the workbench does in the real desktop. The numbers come from the tests in `livetest/` and from four runs through MCPBridge, on 2026-12-25 and, for commits df268ae, 90bc020, 0d5eea6, the plan 2b runs, and the plan 2c runs, on 2026-12-26. The desktop had a window of 1440 × 900 pixels, a display without a screen (Xvfb), and the software Vulkan driver. Other programs also used the computer. We recorded the load for all runs with API 0.171 from the full runs on: 14 to 94 on 32 threads. For the full runs of commit d7a3496, we recorded it only at the end: 25 to 43. For the later runs of that day, we did not record it. For the full run of commit df268ae, we read it only at its end: 12. For the later runs on 2026-12-26, we did not record it. Read each time as an approximate value.

## API and Desktop

| API of Flow | Desktop | Runs |
|---|---|---|
| 0.171 | A copy of a debug build of the branch `next/live`. Its source is **about** commit 2c4865d44: nobody recorded the exact commit | All runs on this page that the next row does not name |
| 0.172 | A private test build. Its source is exactly commit 2c4865d44 with API 0.172 and with the changes that the next list names | The full runs of commit d7a3496, and the second [run through MCPBridge](#run-through-mcpbridge) |
| 0.172 | A private build of the unchanged local branch `next/live` at commit 701d52a39. This branch has API 0.172 itself | The full runs of commits 461e918, df268ae, and 90bc020, and the runs of commit 7eb1a32 |
| 0.172 | A copy of a debug build of the local branch `next/preview`. Its source is commit 1990da9f1: the working tree was clean, and no source file was newer than the program | The full run of commit 0d5eea6 |
| 0.172 | A debug build of the local branch `next/preview` at commit b1eabb2b1 | The full plan 2b runs (44 tests) and the third [run through MCPBridge](#run-through-mcpbridge) |
| 0.172 | A debug build of the local branch `next/preview` at commit 03b1cc8ad | The full plan 2c runs (48 tests) and the fourth [run through MCPBridge](#run-through-mcpbridge) |

- **The changes of the test build of commit 2c4865d44:** it uses API 0.172, it has empty values for the new fields of the API, and it does not have the new functions. Flow uses none of them.
- **No published desktop has API 0.172.** On 2026-12-26, the branch `rust` has API 0.171. The open pull request Oblikovati #4444 brings API 0.172 into it. [F12.3](../features/12-host-integration-and-verification.md#f123--host-prerequisites) gives the state of the branches.
- **A desktop with API 0.171 refuses this version of Flow.** We started `TestAddInStartsQuietly` one time in the first desktop. Flow did not start, and the desktop wrote: `add-in API 0.172: expected nonnegative version with major 0 and minor <= 171 for host 0.171`.
- `TestAddInStartsQuietly` also reads the automation methods of Flow with `automation.describe`. The list is empty, because Flow has no other method yet.

## Runtimes

| OpenFOAM version | Runtime |
|---|---|
| v2606 | `docker 2606 opencfd/openfoam-run:2606`, the official image |
| v2612 | `docker 2612 opencfd/openfoam-default:2612-local-build`, our own build ([origin](laminar-pipe.md#runtimes-of-the-version-window)) |

The full runs of `make test-live`:

| Code | API | Budget | v2606 | v2612 |
|---|---|---:|---|---|
| 3a419c3 | 0.171 | 100,000 triangles | 34 of 34 pass, 832 s | 34 of 34 pass, 749 s |
| d7a3496 | 0.172 | 50,000 triangles | 34 of 34 pass, 1068 s | 34 of 34 pass, 1094 s |
| 461e918, desktop of commit 701d52a39 | 0.172 | 50,000 triangles | 34 of 34 pass, 1267 s | not run |
| df268ae, desktop of commit 701d52a39 | 0.172 | 50,000 triangles | 37 of 37 pass, 941 s | not run |
| 90bc020, desktop of commit 701d52a39 | 0.172 | 50,000 triangles | not run | 37 of 37 pass, 838 s |
| 0d5eea6, desktop of commit 1990da9f1 | 0.172 | 50,000 triangles | 37 of 37 pass, 821 s | not run |
| Plan 2b, desktop of commit b1eabb2b1 | 0.172 | 50,000 items | 44 of 44 pass, 1,323 s | 44 of 44 pass, 1,186 s |
| Plan 2c, desktop of commit 03b1cc8ad | 0.172 | 50,000 items | 48 of 48 pass, 1,440 s | 48 of 48 pass, 1,323 s |

46 of the 48 tests start a desktop. The other two, `TestDesktopKeepsItsFilesInTheTestFolder` and `TestFaultLines`, check the harness and need none.

**Plan 2b added seven live tests:** `TestDragASection`, `TestStreamlines`, `TestReadAValue`, `TestShowTheMesh`, `TestLeakShowsTheOpenEnd`, `TestFromAPressureDropToAForce`, and `TestManyViewsStayQuick`. All 44 tests passed on both v2606 and v2612.

**Plan 2c added four live tests:** `TestWallConditions`, `TestDomainPreviewAndInsidePoint`, `TestLiveMonitorCurvesAndSurface`, and `TestControlWorkflowEndToEnd`. All 48 tests passed on both v2606 and v2612.

**After the full run of commit 461e918, Flow changed.** Each result now says **Checking** until Flow has compared the part, and an opening that looks into the part gives a warning. For the code of commit 7eb1a32, only these 7 tests ran, and they passed on both versions: `TestPortIntoAChamberIsTold` (new, thus there were then 35 tests), `TestChangedPartIsStale`, `TestChangedPartAfterAnOwnSaveIsStale`, `TestStopARun`, `TestQuestionBeforeADelete`, `TestFromAPartToAPressureDrop`, and `TestSaveAndOpenKeepsTheValues`. The full runs of commits df268ae (v2606) and 90bc020 (v2612) have these changes too.

**The review of pull request 1 changed Flow again.** The full run of commit df268ae has all its corrections of the code and two new tests: `TestPressuresInBar` and `TestFlowAboveTheLimitNamesTheOpening`. Commit 90bc020 changes only documents, and its full run was on v2612. Commit 0d5eea6 has the last small corrections after the review, and its full run was on v2606 with a newer desktop.

Between the full runs of commits 3a419c3 and d7a3496, the tests ran in parts, with API 0.171. After the change of the budget to 50,000 ([ADR-0016](../adr/0016-budget-of-50000-triangles.md)), these tests ran again on both versions, and all of them passed: `TestDeactivateDuringARun`, `TestChangedPartIsStale`, `TestSolveAfterACrash`, `TestPressureOnTheWalls`, `TestColorsOnBothSidesOfTheReference`, and `TestPressureWithALargeReference`. The section [Limits](#limits) gives the runs of `TestLargeResultIsReducedAndQuick`, also the failed ones.

[AGENTS.md](../../AGENTS.md#make-targets) gives the command for the tests. AI agents looked at the pictures, and no person did. They looked at most of them only as small pictures on a sheet, also at the 54 pictures of each version from the full runs of commit d7a3496. Those showed no defect. One agent looked at these in full size, from the runs with API 0.171: the reduced result, the three pictures of the deactivation, and the part after a reversed change. For the 7 tests of commit 7eb1a32, one agent looked at 16 of the 46 pictures in full size and at the others on a sheet, and saw no defect. For the full run of commit df268ae, one agent looked at the inlet above the limit and at the waiting study in full size, at the tree and the table in bar enlarged, and at all 62 pictures on sheets, and saw no defect. For each of the full runs of commits 90bc020 and 0d5eea6, one agent looked at all 62 pictures only on sheets, and saw no new defect. For the full plan 2b runs on both v2606 and v2612, one agent looked in full size at all pictures of the new tests (`section`, `section-moved`, `streamlines`, `probe`, `mesh`, `leak`, `force-panel`, `results-reopened`, and `many-views`), and saw no defect. For the full plan 2c runs on both v2606 and v2612, one agent looked in full size at all six pictures of the new tests (`walls`, `domain-preview`, `domain-preview-moved`, `live-surface`, `continue-complete`, and `queue-ordered`), and saw no defect. The pictures are not in git.

## Workflow

| Test | Result on v2606 and v2612, if the row does not name only one |
|---|---|
| `TestFromAPartToAPressureDrop` | A pipe (bore 10 mm, outer diameter 16 mm, length 100 mm), water at 20 °C, 2 mm/s at the inlet, and 0 Pa at the outlet. The run is **Complete**. The pressure drop is 0.0691958 Pa. |
| `TestChangedPartIsStale` | With a length of 120 mm, the tree, the legend, the callout, and each row of the table say **Stale**. A second study with a result, which is not selected, also says **Stale** in the tree. After Undo, all of them are fresh again. The same is true after a change to 120 mm and back to 100 mm without Undo. |
| `TestPortIntoAChamberIsTold` | A port of 10 mm goes into a chamber of 20 mm. A click on the wall of the port selects its outer end. A click on the step selects the inner end, with a warning in the panel. The row of the outlet says "1 warning". The run is **Complete** for the port only, and the result has the warning "The space in front of Outlet 1 is within the outer limits of the part, and Flow does not calculate the flow there". |
| `TestDeactivateDuringARun` | Flow is deactivated while the solver runs. No container, no window, and no legend stay. After the next activation, the workbench opens, and the solver of a new run writes its residuals. |
| `TestPressuresInBar` | The outlet has 1.01325 bar. The table has 1.01326 bar, 1.01325 bar, and a pressure drop of 9.89e-6 bar, and the legend is in bar. The solver has 2 ranks for the 23,724 cells of the mesh. |
| `TestFlowAboveTheLimitNamesTheOpening` | An inlet with a total pressure of 100 Pa. The run is **Failed**: "Inlet 1 gives Reynolds number 3341: expected 2000 or less for laminar flow." A click on **Select Inlet 1** selects the inlet in the tree. |
| `TestSaveAndOpenKeepsTheValues` | After save, close, and open, the table has the same values and the same outcome. |
| `TestDragASection` | A section at x = 50 mm is switched to **Velocity** (largest speed 3.917 mm/s, -2.07 % from 4 mm/s) and dragged by its handle with the real mouse to 63.6 mm (longest window pause 66 ms on v2606, 67 ms on v2612; largest speed 3.924 mm/s, -1.89 %). |
| `TestStreamlines` | Two clicks across the middle section create a line of 20 streamlines. The **Velocity** legend peak is 4.023 mm/s (+0.58 % from 4 mm/s). |
| `TestReadAValue` | A click on the axis gives 3.901 mm/s (-2.49 % from 4 mm/s, 0.1 mm away) and is kept as **Complete** in the table. After halving the inlet flow and solving again, the kept probe updates to 1.951 mm/s (-2.44 % from 2 mm/s). |
| `TestShowTheMesh` | The inspector shows the mesh report (23,724 cells, largest non-orthogonality 45.77°, mean 6.54°, largest skewness 2.27, 4 walls with layers). **Show mesh** hides the result legend and draws the mesh edges. |
| `TestLeakShowsTheOpenEnd` | A tee with an open end is **Failed** with a leak path of 2,337 points through the open end (x >= 95 mm) and **Add inlet** / **Add outlet** buttons below the callout. Clicking **Add outlet** and the open end closes the leak and removes the path. |
| `TestFromAPressureDropToAForce` | A solved pipe gets a section, streamlines, a probe, and a force group on the bore (axial force 5.316e-6 N, 99.97 % viscous; 6 rows in the table; clicking a row shows its definition with the reference pressure). After save, close, and open, all views and values are **Complete** (fresh), and **Show results** draws the same legend and graphics nodes. |
| `TestManyViewsStayQuick` | A 128,664-triangle wall, 3 sections, and 100 streamlines (322,035 raw items) reduce to 48,846 drawn items across 5 nodes (budget 50,000), the legend says **reduced**, and the window never pauses for more than 1 s. |
| `TestWallConditions` | **Add wall condition** picks the bore face, switches it to **Rotating** at `1 rad/s` around the cylinder axis, updates the tree to `Walls (3)` with `Rotating, face 1`, solves **Complete**, and keeps the rotating condition after save, close, and open (`walls.png`). |
| `TestDomainPreviewAndInsidePoint` | **Preview domain** shows the translucent fluid surface and automatic inside point (`2.51 mm` along X, `domain-preview.png`). Dragging the 3D handle moves the inside point to `(22.95, 0.02, 0.01) mm` (`domain-preview-moved.png`), persists across save, close, and open, and solves **Complete**. |
| `TestLiveMonitorCurvesAndSurface` | During an active solve, the monitor plots both residuals and live reported-value curves (`Pressure drop (Pa)` and `Flow error (%)`), and the viewport updates the wall pressure surface with `"Running"` in the legend title (`live-surface.png`). **Stop** ends cleanly as **Stopped** with reported values. |
| `TestControlWorkflowEndToEnd` | Mass flow inlet (`0.000156797 kg/s`) + pressure outlet (`0 Pa`), layer growth `1.15`, local mesh size `Level 2` on the bore (memory estimate updates from `~679 MB` to `~1.0 GB`), domain preview toggle, solve with `Iterations = 30` (`Not converged` with **Continue** button), set `Velocity relaxation = 0.7` and `Iterations = 200`, **Continue** -> **Complete** with pressure drop `0.0699962 Pa` (`+1.37 %` from `0.0690489 Pa`, `continue-complete.png`). Then 3 studies in the queue (`Run 1` solving, `Wait A` and `Wait B` waiting): **Move up** swaps the monitor label from `Waiting: 1. Wait A, 2. Wait B` to `Waiting: 1. Wait B, 2. Wait A` (`queue-ordered.png`), and cancel/stop leave no container. |

The pressure drop is 0.21 % above 0.0690489 Pa, the value of the same pipe without the desktop. `TestDefaultMeshIsAccurate` in `solvertest/` measures that value on both versions. The two pipes are not fully equal: the workbench uses the viscosity of water at 20 °C (1.0034e-6 m²/s) and `solvertest` uses 1e-6 m²/s.

## A Crash of the Desktop

`TestSolveAfterACrash` ends the desktop with SIGKILL while the solver runs. It then starts a new desktop with the same settings and the same case store.

- **The solver goes on after the crash.** Its container was there 15 s after the kill and also immediately before the next **Solve**. Flow has no time limit for it. By its design, it ends when the solver converges or gets to the largest iteration of the study, and Docker then removes the container. No test measured this end.
- **The next Solve of the same study ends it.** In the full runs of commit d7a3496, it was gone 3.8 s (v2606) and 3.5 s (v2612) after **Solve**. An earlier run gave 5.0 s and 3.8 s, the full run of commit 461e918 gave 3.2 s (v2606), and that of commit df268ae gave 2.7 s (v2606). Those of commits 90bc020 and 0d5eea6 gave 2.8 s (v2612) and 2.6 s (v2606). In the full plan 2b runs, it was gone 2.6 s (v2606) and 2.6 s (v2612) after **Solve**. In the full plan 2c runs, it was gone 2.6 s (v2606) and 2.5 s (v2612) after **Solve**. The new run was Complete, and no container stayed.
- Until then, the solver uses the processor without a sign in the window. This is the decision of [ADR-0011](../adr/0011-study-in-the-document-and-cases-in-a-user-store.md).

When a person closes the window during a run, the desktop deactivates Flow first. The desktop ended after 3.1 s (v2606) and 2.7 s (v2612), and no container stayed (`TestClosedWindowLeavesNoSolver`, code of commit d7a3496). With the code of commit 3a419c3, it was 2.6 s and 2.8 s, in the full run of commit 461e918 it was 4.8 s (v2606), and in that of commit df268ae it was 1.8 s (v2606). In those of commits 90bc020 and 0d5eea6, it was 1.7 s (v2612) and 1.7 s (v2606). In the full plan 2b runs, it was 1.8 s (v2606) and 1.6 s (v2612). In the full plan 2c runs, it was 1.8 s (v2606) and 1.6 s (v2612).

## Limits

The longest time without an answer of the window, for a wall with 128,664 triangles. The view gets 46,760 of them, and the legend says "reduced". The first two numbers are from the code of commit 30ac316 with API 0.171. The third number is from the full run of commit d7a3496 with API 0.172. The fourth and the fifth number, only for v2606, are from the full runs of commits 461e918 and df268ae with the desktop of commit 701d52a39. The next number of each version is from the full runs of commits 0d5eea6 (v2606, desktop of commit 1990da9f1) and 90bc020 (v2612, desktop of commit 701d52a39). The last two numbers of each version are from the full plan 2b runs (desktop of commit b1eabb2b1) and the full plan 2c runs (desktop of commit 03b1cc8ad).

| Part of the workflow | v2606 | v2612 |
|---|---:|---:|
| Nothing | 90, 79, 77, 69, 67, 50, 61, and 49 ms | 75, 208, 72, 63, 101, and 49 ms |
| Opening of the workbench | 675, 776, 880, 747, 673, 634, 693, and 583 ms | 798, 827, 794, 742, 661, and 530 ms |
| Run | 178, 223, 243, 249, 136, 162, 288, and 694 ms | 248, 263, 156, 175, 195, and 400 ms |
| Drawing of the result | 408, 434, 521, 453, 461, 317, 353, and 324 ms | 493, 442, 429, 354, 389, and 306 ms |

The longest time without an answer of the window for the wall with 128,664 triangles together with 3 sections and 100 streamlines (`TestManyViewsStayQuick`, first plan 2b on commit b1eabb2b1, then plan 2c on commit 03b1cc8ad). The 322,035 raw items are reduced to 48,846 drawn items across 5 nodes, and the legend says "reduced".

| Part of the workflow | v2606 | v2612 |
|---|---:|---:|
| Nothing | 50 and 47 ms | 56 and 41 ms |
| Opening of the workbench | 583 and 590 ms | 589 and 587 ms |
| Run | 171 and 747 ms | 123 and 382 ms |
| Drawing of the combined result | 367 and 340 ms | 367 and 326 ms |

A part with 303 faces, first with the code of commit 3a419c3, then with that of commit d7a3496, for v2606 then with those of commits 461e918, df268ae, 0d5eea6, plan 2b, and plan 2c, and for v2612 then with commit 90bc020, plan 2b, and plan 2c:

| Measurement | v2606 | v2612 |
|---|---:|---:|
| Facets only | 271, 359, 538, 300, 242, 254, and 241 ms | 271, 312, 248, 246, and 227 ms |
| Facets and the geometry of each face | 19.7, 41.0, 46.8, 22.2, 17.5, 19.4, and 17.8 s | 20.2, 23.7, 18.8, 20.3, and 16.1 s |
| From **Solve** to the start of the mesher | 1.5, 1.9, 1.7, 1.5, 1.6, and 1.5 s | 1.5, 1.7, 1.5, and 1.4 s |

- **Large result.** The test permits 1 s without an answer. **The window does not always keep this limit when the computer has a high load.** With the budget of 50,000 triangles, the test ran 14 times for this page and failed 2 times, with 1.10 s and 1.46 s. The 1.46 s were at the opening. The 1.10 s started 4 s before the picture was there, which is near the drawing. These two runs were in the time with the highest load, up to 94 on 32 threads. The other 12 runs passed, 8 of them with a separate number for each part.
- **The budget makes only the drawing shorter.** With 100,000 triangles, the drawing needed 699 to 758 ms in 4 runs with the same test. One of these 4 runs failed, because its opening needed 1122 ms. With all digits, the first drawing in a new desktop without a run needed 870 ms, and the next two 558 and 586 ms. With 7 digits, the three needed 409, 428, and 431 ms, but they were not the first in their desktop. [ADR-0016](../adr/0016-budget-of-50000-triangles.md) has all measurements.
- **The pause at the opening comes from the desktop.** The first text and the first clear surface in a new desktop stop its window, also when the workbench is closed.
- **Many faces.** The desktop answers one call for each frame of its window, so the geometry of one face needs approximately 70 ms (154 ms in the slowest of the runs above). Flow asked for each face, and the mesher started 21.1 s after **Solve**. Now Flow asks only for the walls that move. A study with many moving walls still waits for each of them.

## Colors Around the Reference Pressure

- **Values on both sides** (`TestColorsOnBothSidesOfTheReference`): behind a step from 6 mm to 10 mm, the pressure is below that of the outlet. The legend has `obk.coolwarm` from -3.875 Pa to 3.875 Pa with its center at 0 Pa, and it names the largest value (3.875 Pa) and the smallest value (-1.056 Pa).
- **Large reference** (`TestPressureWithALargeReference`): the outlet has 101325 Pa and the drop is 0.989 Pa. Before the correction, each number of the legend was "1.013e5", because the desktop writes 4 digits. Now the title is "Pressure minus 101325 Pa", and the numbers go from 0.0007552 to 1.117. This occurs when the range is below 1 % of the largest value.

## Defects of Flow That These Tests Found

All of them are corrected, and each correction has a unit test.

| Defect | Effect on the user |
|---|---|
| Each row of the table said "Complete" for a changed part | A copied row gave a number of a different part |
| The largest iteration broke into two lines, "at most 2" and "000" | The number was difficult to read |
| All numbers of the legend were equal at a large reference pressure | The colors had no usable scale |
| The table showed 101000 Pa for 101325 Pa | A value that the user typed looked wrong |
| Flow read the geometry of each face | A wait of 21 s before the mesher, for 303 faces |
| The last line of the log in the monitor had the IDs of the opening and of the condition | The user does not know these IDs |
| Flow sent all digits of each number of a surface | A longer pause of the window before the picture |

## Run Through MCPBridge

Four runs drove the workflow with `Oblikovati.AddIns.MCPBridge` on v2606. The first one used 0.4.0 with API 0.171 and the code before commit 0439d95, thus before the 7 digits and the budget of 50,000 triangles. The second one used API 0.172 and the code of commit 79561c6. The third one (plan 2b) used MCPBridge built from commit 53f0647 (723 tools, `oblikovati.org/api v0.172.0`) and the desktop of commit b1eabb2b1. The fourth one (plan 2c) used MCPBridge (723 tools, `oblikovati.org/api v0.172.0`) and the desktop of commit 03b1cc8ad. The desktop loads the two libraries from one folder, because the manifest of an add-in is in its library. The result of all four runs was **Complete** with a pressure drop of 0.0692 Pa (+0.22 % with the 3 digits of the table).

In the third run, after the solve, MCPBridge also added a section (`Flow.AddSection`), switched the quantity to **Velocity** (`set_panel_value` on `view.quantity`, peak 3.917 mm/s), moved the section from 50 mm to 65 mm through the inspector (`set_panel_value` on `section.position.V0001`, peak 3.918 mm/s), and then the real mouse dragged the section handle to 78.59 mm (peak 3.924 mm/s). Both screenshots (`mcp-section-initial.png` and `mcp-section-moved.png`) were inspected in full size and showed no defect.

In the fourth run (plan 2c), MCPBridge built the pipe, added a mass flow inlet (`0.000156797 kg/s`) and pressure outlet (`0 Pa`, with the real mouse clicking **OK** on the two task panels), set `Iterations = 30`, and ran `Flow.Solve` to **Not converged** with the **Continue** button visible. It then set `Velocity relaxation = 0.7` and `Iterations = 200`, ran `Flow.Continue`, reached **Complete** at iteration 61 with pressure drop `0.0692 Pa` and flow error `< 0.0001 %`, captured `mcp-continue-complete.png` (inspected in full size with no defect), and ended cleanly via `Flow.Finish` with 0 errors on stderr.

| Step | Tool |
|---|---|
| Part with a sketch without free dimensions | `create_document`, `add_parameter`, `create_sketch`, `add_sketch_entity`, `add_sketch_constraint`, `add_feature` |
| Open Flow, new study, start of the two opening tools, Solve, Add section, Finish | `execute_command` |
| Click on the two ends of the pipe | `set_camera`, `viewport_click` |
| Fluid, volume flow, installation of OpenFOAM, quantity, section position | `set_panel_value`, also for the panel **Add inlet** |
| **OK** of the panels **Add inlet** and **Add outlet** | **No tool.** The real mouse did this step |
| Drag the section manipulator handle in the 3D view | **No tool.** MCPBridge has `manipulators_set` and `manipulators_remove`, but no tool to drag a handle. `set_panel_value` moves the section through the inspector, and the real mouse dragged the handle |
| Read the outcome, the table, and the legend | `dockable_windows_list`, `list_viewport_legends` |
| Picture | `capture_window`, `capture_viewport` |
| Automation methods of Flow (second run) | `addins_call_automation` with `automation.describe` gives `{"methods":[]}`. The old name `flow.describe` is refused, and the message names `automation.describe` |

**In the first two runs, the two capture tools of MCPBridge reported a failure, although the picture was there.** In the third run with MCPBridge commit 53f0647, `capture_window` succeeded without error and returned the captured image path.

**An agent cannot send usual arguments to an automation method.** `addins_call_automation` refuses a JSON object as `args` and accepts only a list of byte values. This has no effect today, but the methods of [F10.5](../features/10-ecosystem-integration.md) need arguments.

## The 12 Points of the Design System

"Passed" needs a picture or a test. "Host" means that the desktop does not draw or permit this part today.

| Point | Result | Evidence and reason |
|---|---|---|
| 1. Tier declaration | Passed | The manifest has `workbench`. Flow has one browser pane, one inspector, one monitor, and one task panel |
| 2. Quiet cold start | Passed | `TestAddInStartsQuietly` |
| 3. Explicit command placement | Partly, host | Each command has `PlacementRibbon`, or `PlacementPanelAction` when only a button of a panel starts it. The window draws no command of an add-in in the ribbon ([ADR-0014](../adr/0014-enter-the-workbench-from-the-menu-of-the-part.md)) |
| 4. Continuity between documents | Partly, host | One set of command IDs, only for parts, because Flow works on a part. The ribbon does not show them |
| 5. Parallel environment | Failed, host | Flow registers the environment with **Finish Flow**. The window draws no gallery, no teal bar, and no Finish button. **Finish Flow** is in the header of the inspector. The layout from before comes back (`TestOpenAndFinishWithTheMouse`) |
| 6. Docking and recovery | Partly, host | One pane at each side: 45 % of the width (351 and 294 of 1440 pixels) and 33 % of the height (300 of 900 pixels). **View ▸ User Interface** lists no panel of an add-in. **Open Flow workbench** shows a closed panel again (`TestOpenShowsAHiddenInspectorAgain`) |
| 7. Panel grammar | Partly, host | Accordions and rows with the label at the left are there. The window draws the values without `JetBrains Mono`, and it draws a footer below all controls, so Flow has no pinned footer |
| 8. Modals and task panels | Partly, host | The panel for an opening leaves the view free for the click. The window opens it at the upper right, above a part of the inspector and the ViewCube. The question before a delete has an empty area at its bottom. Flow has no export in the window, so no file dialog |
| 9. Controls and tree | Partly | Lists, segments, tables with row definitions, and badges of the host are there. The tree lists each view below **Results** with its icon, but has no eye symbols: **Hide results** and **Walls** are controls in the inspector. A pick starts with a command, and not with a `PanelReferencePicker` |
| 10. Native 2D views | Passed | Both residuals (log scale) and live reported-value curves (`Pressure drop (Pa)`, `Flow error (%)`) are `PanelPlot`s (pictures `live-surface`, `continue-complete`) |
| 11. Legends and safe zones | Partly | The result has a legend for pressure, velocity, or wall shear stress (and live `"Running"` updates during a solve) with `obk.viridis` or `obk.coolwarm` at the upper left, away from the ViewCube and the triad. The domain preview, inside-point handle, leak path, mesh view, and section handle use color roles of the host. The arrows are at the part, so they can go behind the navigation bar or across the triad (picture `stale`) |
| 12. Icons and clean runtime | Partly, host | The icons are SVG 1.1 without text, with a body layer and an accent layer (`TestIconsHaveTheTwoLayers`). Host calls run on workers. The studies are in an interest record, because the desktop does not save attributes ([ADR-0013](../adr/0013-studies-in-a-document-interest-record.md), `TestAttributesAreStillNotSaved`) |

## Defects of the Desktop

Flow does not correct these. The table gives the effect on a user of Flow.

| Defect | Effect |
|---|---|
| No ribbon, gallery, or Finish button for an add-in | The entry is only in the context menu of the part. A new user does not find it without the manual |
| No add-in panels in **View ▸ User Interface** | A closed panel comes back only with **Open Flow workbench** |
| The first text and the first clear surface of a new desktop stop the window for 0.45 s to 0.63 s and for 0.22 s | The first opening of the workbench has a pause of 0.7 s to 0.9 s, and of more than 1 s with a high load |
| One answer for each frame of the window | Work with many calls is slow, approximately 70 ms for each call |
| A late event after a deactivation | The status bar says "ObkAddInNotify in state Inactive: expected Active". Nothing is lost |
| The readout control cuts long values | Flow uses labels |
| The footer of a panel is out of view | **Solve** and **Stop** are in the header |
| Some letters show as "?", for example the point in "MCP 127.0.0.1 · Active" in the status bar | Flow uses simple letters in its own texts. A name that a user gives can show "?" |
| A green line stays in the view after **Open Flow workbench** (picture `open`) | Probably the highlight of the Y axis below the menu. It has no effect on the study |
