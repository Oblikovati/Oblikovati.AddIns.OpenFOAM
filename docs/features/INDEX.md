# Oblikovati Flow — Features and User Stories

Specification of the add-in that brings OpenFOAM flow and heat-transfer studies into Oblikovati. OpenFOAM® is a registered trademark of OpenCFD Limited. This offering is not approved or endorsed by OpenCFD Limited.

- **Glossary:** [GLOSSARY.md](../../GLOSSARY.md)
- **Roadmap:** [2026-12-24-roadmap.md](../superpowers/plans/2026-12-24-roadmap.md)
- **First implementation plan:** [2026-12-24-internal-laminar-flow.md](../superpowers/plans/2026-12-24-internal-laminar-flow.md)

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
| [E12](12-host-integration-and-verification.md) | 4 | 5 | Isolation, verification cases, host prerequisites, live certification |
| **Total** | **52** | **79** | |

Each feature title has its milestone (M1 to M6). The roadmap describes the milestones.

---

## State of the Stories after Plan 1

Plan 1 made the engine and the command `flowcase`. It has no host connection and no panel. A story that needs the host or the panel is thus not done. The solver tests pass on v2606 (official image) and on v2612 (our own build of the official source tag; run them again when an official package exists). A state is for the story; its feature can have more acceptance criteria.

### Done in the Engine

| Story | What the engine does |
|---|---|
| US-02.04 | A version outside the window is refused before a case is written. The message names the version and the window |
| US-03.07 | The engine finds and proves the inside point. The user types no coordinates |
| US-05.03 | Each face without a condition is a wall without slip |
| US-07.07 | Each run and each reported value has an outcome from evidence, and the exit code shows it |
| US-11.01 | `flowcase export` writes a case with `Allrun`, `patches.txt`, and `README.txt` |

### Partly Done

| Story | Has now | Does not have |
|---|---|---|
| US-02.01 | `flowcase runtimes` finds installations and local images | a user setting and the display in the add-in |
| US-02.02 | `-runtime LABEL` for each run; the report has the version | a choice that the study keeps |
| US-03.01 | the fluid in the holes of a solid, from a snapshot file and the face keys | the selection of the part in the host |
| US-03.02 | the domain kind `fluidBody`, with a solver test of a cylinder | the selection in the host |
| US-03.04 | a lid for a loop that the study file names | the click on a face |
| US-03.05 | one patch for each CAD face, with a check of its area | values for each face in the report |
| US-03.06 | conditions that are bound to face keys; a refusal when the number of a hole can be on a different hole after a change of a dimension | the witness from a selection in the host |
| US-03.08 | the outcome `leak` and a file with the leak path | the display and **Add opening** |
| US-04.02 | the Reynolds number check: above 2000 is refused | the display of the number and a recommendation of a model |
| US-05.01 | flow rate and pressure in user units in the study file | mass flow rate, flow rate at an outlet, the panel |
| US-05.04 | slip wall and moving wall, with a solver test in a pipe | rotating wall, the panel |
| US-05.07 | readiness checks before the run, and a check of the flow directions after it | a check before the mesh run for a condition on a face that is not in the fluid; a solver test for each pair of inlet and outlet kinds |
| US-06.01 | the cell count across the opening in the study file, and a limit for the estimate | one control, and the display of the estimate |
| US-07.05 | Ctrl+C stops the solver, and it writes its fields | the button |
| US-07.08 | the report names the condition or the patch | the step from the report to the face in the panel |
| US-08.02 | `flowcase sample -plane` without a new solve | the manipulator and the display |
| US-08.03 | `flowcase sample -streamlines` from an opening | seeds from a line or a point, and the display |
| US-08.05 | pressure drop, opening pressures, flow rates, mass balance | forces and coefficients in the report |
| US-10.07 | create (a JSON file), run, and read a study from the command line | a tool that makes the snapshot from a CAD model |
| US-12.01 | OpenFOAM runs in its own processes, and a crash is a report | the proof in the host |
| US-12.02 | one Go module; a test permits only the standard library | the add-in and `oblikovati.org/api` |
| US-12.03 | [the verification page](../verification/laminar-pipe.md) with the laminar pipe on v2606 and v2612 | the cases of the later physics models |

### Not Done

| Plan | Stories |
|---|---|
| 2 | US-01.01 to US-01.07, US-02.03, US-04.01 (there is no fluid library), US-05.02, US-06.02, US-06.04, US-07.01 to US-07.04, US-07.06, US-08.01, US-08.04, US-08.08, US-10.01, US-10.08, US-12.04, US-12.05 |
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
