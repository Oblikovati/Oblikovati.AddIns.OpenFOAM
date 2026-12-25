# Verification: Workbench in the Desktop

This page shows what the workbench does in the real desktop. The numbers come from the tests in `livetest/` and from one run through MCPBridge, on 2026-12-25. The desktop was a build of the branch `next/live` with a window of 1440 × 900 pixels, a display without a screen (Xvfb), and the software Vulkan driver. The computer had other load, so read each time as an approximate value.

## Runtimes

| OpenFOAM version | Runtime | Live tests |
|---|---|---|
| v2606 | `docker 2606 opencfd/openfoam-run:2606`, the official image | 32 of 32 pass, 832 s |
| v2612 | `docker 2612 opencfd/openfoam-default:2612-local-build`, our own build ([origin](laminar-pipe.md#runtimes-of-the-version-window)) | 32 of 32 pass, 749 s |

AGENTS.md gives the command for the tests. The AI agent that made this page looked at each picture of the two runs, and no person did. The pictures are not in git.

## Workflow

| Test | Result on v2606 and v2612 |
|---|---|
| `TestFromAPartToAPressureDrop` | A pipe (bore 10 mm, outer diameter 16 mm, length 100 mm), water at 20 °C, 2 mm/s at the inlet, and 0 Pa at the outlet. The run is **Complete**. The pressure drop is 0.0691958 Pa. |
| `TestChangedPartIsStale` | With a length of 120 mm, the tree, the legend, the callout, and each row of the table say **Stale**. After Undo, all of them are fresh again. |
| `TestDeactivateDuringARun` | Flow is deactivated while the solver runs. No container, no window, and no legend stay. After the next activation, the workbench opens and solves again. |
| `TestSaveAndOpenKeepsTheValues` | After save, close, and open, the table has the same values and the same outcome. |

The pressure drop is 0.21 % above 0.0690489 Pa, the value of the same pipe without the desktop. `TestDefaultMeshIsAccurate` in `solvertest/` measures that value on both versions. The two pipes are not fully equal: the workbench uses the viscosity of water at 20 °C (1.0034e-6 m²/s) and `solvertest` uses 1e-6 m²/s.

## A Crash of the Desktop

`TestSolveAfterACrash` ends the desktop with SIGKILL while the solver runs. It then starts a new desktop with the same settings and the same case store.

- **The solver goes on after the crash.** Its container was there 15 s after the kill and also immediately before the next **Solve**. Flow has no time limit for it. By its design, it ends when the solver converges or gets to the largest iteration of the study, and Docker then removes the container. No test measured this end.
- **The next Solve of the same study ends it.** It was gone 3.0 s (v2606) and 3.4 s (v2612) after **Solve**. The new run was Complete, and no container stayed.
- Until then, the solver uses the processor without a sign in the window. This is the decision of [ADR-0011](../adr/0011-study-in-the-document-and-cases-in-a-user-store.md).

When a person closes the window during a run, the desktop deactivates Flow first. The desktop ended after 2.6 s (v2606) and 2.8 s (v2612), and no container stayed (`TestClosedWindowLeavesNoSolver`).

## Limits

| Measurement | v2606 | v2612 |
|---|---:|---:|
| Longest time without an answer of the window, no result | 63 ms | 61 ms |
| The same, from **Solve** to the picture of 128,664 triangles | 684 ms | 787 ms |
| Part with 303 faces: facets only | 271 ms | 271 ms |
| Part with 303 faces: facets and the geometry of each face | 19.7 s | 20.2 s |
| Part with 303 faces: from **Solve** to the start of the mesher | 1.5 s | 1.5 s |

- **Large result.** The wall has more triangles than the budget of 100,000. The view gets 88,710 of them, and the legend says "reduced". **The limit of 1 s is not safe.** `TestLargeResultIsReducedAndQuick` ran 9 times on this day, and 2 runs failed with 1.18 s and 1.36 s. The other 7 runs had 0.68 s to 0.92 s. Other programs used the processor during all runs. Flow now sends 7 digits for each number, which made the pause for 88,000 triangles 0.43 s and not 0.57 s in a separate measurement. One of the 2 failures came after this change. [ADR-0015](../adr/0015-results-in-the-overlay-lane.md) measured 0.20 s for 100,000 triangles, so its budget needs a new decision. In the same measurement, 44,000 triangles needed 0.26 s to 0.40 s.
- **Many faces.** The desktop answers one call for each frame of its window, so the geometry of one face needs approximately 70 ms. Flow asked for each face, and the mesher started 21.1 s after **Solve**. Now Flow asks only for the walls that move. A study with many moving walls still waits for each of them.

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
| Flow sent all digits of each number of a surface | A longer pause of the window before the picture |

## Run Through MCPBridge

One run drove the workflow with `Oblikovati.AddIns.MCPBridge` 0.4.0 on v2606. The desktop loads the two libraries from one folder, because the manifest of an add-in is in its library. The result was **Complete** with a pressure drop of 0.0692 Pa (+0.22 % with the 3 digits of the table).

| Step | Tool |
|---|---|
| Part with a sketch without free dimensions | `create_document`, `add_parameter`, `create_sketch`, `add_sketch_entity`, `add_sketch_constraint`, `add_feature` |
| Open Flow, new study, start of the two opening tools, Solve | `execute_command` |
| Click on the two ends of the pipe | `set_camera`, `viewport_click` |
| Fluid, volume flow, installation of OpenFOAM | `set_panel_value`, also for the panel **Add inlet** |
| **OK** of the panels **Add inlet** and **Add outlet** | **No tool.** The real mouse did this step |
| Read the outcome, the table, and the legend | `dockable_windows_list`, `list_viewport_legends` |
| Picture | `capture_window`, `capture_viewport` |

**The two capture tools of MCPBridge report a failure, but the picture is there.** The desktop writes the file before it answers, and the tool accepts only a file that is newer than the answer. An agent thus gets no picture through MCP. This is a defect of MCPBridge. `capture_viewport` also gives the full window, and not only the 3D view.

## The 12 Points of the Design System

"Passed" needs a picture or a test. "Host" means that the desktop does not draw or permit this part today.

| Point | Result | Evidence and reason |
|---|---|---|
| 1. Tier declaration | Passed | The manifest has `workbench`. Flow has one browser pane, one inspector, one monitor, and one task panel |
| 2. Quiet cold start | Passed | `TestAddInStartsQuietly` |
| 3. Explicit command placement | Partly, host | Each command has `PlacementRibbon`. The window draws no command of an add-in in the ribbon ([ADR-0014](../adr/0014-enter-the-workbench-from-the-menu-of-the-part.md)) |
| 4. Continuity between documents | Partly, host | One set of command IDs, only for parts, because Flow works on a part. The ribbon does not show them |
| 5. Parallel environment | Failed, host | Flow registers the environment with **Finish Flow**. The window draws no gallery, no teal bar, and no Finish button. **Finish Flow** is in the header of the inspector. The layout from before comes back (`TestOpenAndFinishWithTheMouse`) |
| 6. Docking and recovery | Partly, host | One pane at each side: 45 % of the width (351 and 294 of 1440 pixels) and 33 % of the height (300 of 900 pixels). **View ▸ User Interface** lists no panel of an add-in. **Open Flow workbench** shows a closed panel again (`TestOpenShowsAHiddenInspectorAgain`) |
| 7. Panel grammar | Partly, host | Accordions and rows with the label at the left are there. The window draws the values without `JetBrains Mono`, and it draws a footer below all controls, so Flow has no pinned footer |
| 8. Modals and task panels | Partly, host | The panel for an opening leaves the view free for the click. The window opens it at the upper right, above a part of the inspector and the ViewCube. The question before a delete has an empty area at its bottom. Flow has no export in the window, so no file dialog |
| 9. Controls and tree | Partly | Lists, segments, and badges of the host are there. The tree has no eye symbols: **Hide pressure** is a button. A pick starts with a command, and not with a `PanelReferencePicker` |
| 10. Native 2D views | Passed | The residuals are a `PanelPlot` (picture `running`) |
| 11. Legends and safe zones | Partly | The result has a legend with `obk.viridis` or `obk.coolwarm` at the upper left, away from the ViewCube and the triad. The arrows have color roles of the host and not fixed colors. They are at the part, so they can go behind the navigation bar or across the triad (picture `stale`) |
| 12. Icons and clean runtime | Partly, host | The icons are SVG 1.1 without text. Host calls run on workers. The studies are in an interest record, because the desktop does not save attributes ([ADR-0013](../adr/0013-studies-in-a-document-interest-record.md), `TestAttributesAreStillNotSaved`) |

## Defects of the Desktop

Flow does not correct these. The table gives the effect on a user of Flow.

| Defect | Effect |
|---|---|
| No ribbon, gallery, or Finish button for an add-in | The entry is only in the context menu of the part. A new user does not find it without the manual |
| No add-in panels in **View ▸ User Interface** | A closed panel comes back only with **Open Flow workbench** |
| One answer for each frame of the window | Work with many calls is slow, approximately 70 ms for each call |
| A late event after a deactivation | The status bar says "ObkAddInNotify in state Inactive: expected Active". Nothing is lost |
| The readout control cuts long values | Flow uses labels |
| The footer of a panel is out of view | **Solve** and **Stop** are in the header |
| Some letters show as "?", for example the point in "MCP 127.0.0.1 · Active" in the status bar | Flow uses simple letters in its own texts. A name that a user gives can show "?" |
| A green line stays in the view after **Open Flow workbench** (picture `open`) | Probably the highlight of the Y axis below the menu. It has no effect on the study |
