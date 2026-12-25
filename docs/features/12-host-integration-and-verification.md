# Epic E12: Host Integration, Contracts, and Verification

**Sources:** `/git/oblikovati-workspace/AGENTS.md`, `Oblikovati.API` v0.171.0 (analysis) and v0.172.0 (now in use), open issues of `Oblikovati/Oblikovati` (state on 2026-12-24).

---

## F12.1 — Isolation and Process Safety (M1)

### User Stories

- **US-12.01:** As a maintainer, I want an OpenFOAM crash to end only the study, so that the user never loses CAD work.
- **US-12.02:** As a maintainer, I want one Go module that links only `oblikovati.org/api`, so that the add-in builds without OpenFOAM.

### Functional Requirements and Acceptance Criteria

- The add-in links no OpenFOAM library. A test fails if a source file imports a package outside the standard library and `oblikovati.org/api`.
- Host exports return at once. Workers are in a wait group, and deactivation waits for all of them.
- Programs start with an argument list and never through a shell. File names in a case come from patch IDs and not from user text.
- The browser build gives setup, checks, and case export. It says that a solve needs the desktop.

---

## F12.2 — Verification (M1 and each milestone)

### User Stories

- **US-12.03:** As an engineer, I want to see the verification cases of the add-in, so that I can judge its results.

### Functional Requirements and Acceptance Criteria

- Unit tests run without OpenFOAM and without the network. Solver tests have the build tag `solvers` and run for each version in the window.
- Each physics model has an analytic case or a published case before a user can select it: laminar pipe (M1), turbulent flat plate and pipe friction (M2), heated channel (M4), rotating cylinder (M5).
- The documentation shows, for each case: expected value, obtained value, mesh, and version.
- Coverage is more than 80 %, and duplication is less than 3 %.

---

## F12.3 — Host Prerequisites

### User Stories

- **US-12.04:** As a platform architect, I want each host gap to be an issue with a test in the host, so that the add-in has no workaround that stays for ever.

### Functional Requirements and Acceptance Criteria

The analysis found no gap in the API contract v0.171.0 for M1 and M2. The live desktop needs the items below. On 2026-12-24 all of these issues are open. Commits for #4415, client graphics, panels, events, and face keys exist on `next/live` and other branches. They are not on `rust`, and no pull request is open.

Since 2026-12-25, Flow uses API v0.172.0. **The desktop must have API 0.172 before it loads Flow**, because it refuses an add-in with a higher minor number (`crates/addin-host/src/compatibility.rs`). On 2026-12-25, only the branch `next/preview` (commit 4dc7c093e) has it, and it is not on GitHub. The branches `rust` and `next/live` have API 0.171.

| Host item | Issue | Necessary for |
|---|---|---|
| API 0.172 in the desktop | no issue yet | M1 workbench: without it, the desktop does not load Flow |
| Add-in state stays between calls | #4387 | M1 workbench |
| Dockable windows and task panels are drawn | #4411 | M1 workbench |
| Client graphics and legends are drawn | #4389 | M1 results |
| `body.list` face keys have the facet order | #4418 | M1 patches (`face.calculateFacets` is the safe path) |
| Correct direction of reversed faces | #4419 | M1 inside point and forces |
| Modal dialogs and add-in methods are served | #4391 | M1 workbench |
| Add-in to add-in automation | #4415 | M1 hand-off |
| Click on a plot point | #4412 | M3 design points |
| Assembly facets with transforms | new issue, after a check of the contract | M3 assemblies |
| Native add-ins load on macOS and Windows | to be checked; the runtime source in `crates/addin-host` is only for Linux | M6 |
| Large meshes as binary buffers in client graphics | new issue, only if the M1 measurement shows a need | M2 large surfaces |

---

## F12.4 — Live Certification (M1 and each milestone)

### User Stories

- **US-12.05:** As a quality engineer, I want each workflow to be driven in the real desktop, so that we find errors that unit tests cannot find.

### Functional Requirements and Acceptance Criteria

- A live test through `Oblikovati.AddIns.MCPBridge` makes the part, the study, the mesh, and the solve. It checks the numbers and takes screenshots of the viewport and the panels.
- The add-in passes the 12-point list of the Design System before a release.
