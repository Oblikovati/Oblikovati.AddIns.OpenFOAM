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

## Not in Scope

- Changes to OpenFOAM source code, or a copy of OpenFOAM in the add-in package.
- The openfoam.org line.
- Shape optimization with adjoint solvers, combustion, and particles. An expert can use the overlay or the exported case.
