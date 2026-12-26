# Epic E12: Host Integration, Contracts, and Verification

**Sources:** `/git/oblikovati-workspace/AGENTS.md`, `Oblikovati.API` v0.171.0 (analysis) and v0.172.0 (now in use), issues of `Oblikovati/Oblikovati` and `Oblikovati/Oblikovati.AddIns.MCPBridge` (state on 2026-12-25).

---

## F12.1 — Isolation and Process Safety (M1)

### User Stories

- **US-12.01:** As a maintainer, I want an OpenFOAM crash to end only the study, so that the user never loses CAD work.
- **US-12.02:** As a maintainer, I want one Go module that links only `oblikovati.org/api`, so that the add-in builds without OpenFOAM.

### Functional Requirements and Acceptance Criteria

- The add-in links no OpenFOAM library. A test fails if a source file imports a package outside the standard library, this module, and `oblikovati.org/api`.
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
- Coverage is more than 80 %, and duplication is less than 3 %. On 2026-12-26 after plan 2b, both limits were kept: `make cover` gives 94.5 % of the statements of `./flow/...` and 90.8 % of `./tools/...`, and `make dup` finds 0.66 % duplicated lines in all 480 Go files, also in the tests. [AGENTS.md](../../AGENTS.md#make-targets) has the commands.

---

## F12.3 — Host Prerequisites

### User Stories

- **US-12.04:** As a platform architect, I want each host gap to be an issue with a test in the host, so that the add-in has no workaround that stays for ever.

### Functional Requirements and Acceptance Criteria

The analysis found no gap in the API contract v0.171.0 for M1 and M2. Flow now uses API v0.172.0. **The desktop must have API 0.172 or later before it loads Flow**, because it refuses an add-in with a higher minor number (`crates/addin-host/src/compatibility.rs`).

**State on 2026-12-26, 11:30.** We read the host repository on this computer, the branches on GitHub, and the state of the issues that have a commit in the first table below. A commit on a branch does not close an issue: these issues are open. The gaps and their issues are from the reading on 2026-12-25.

| Branch of the host | Commit | API | On GitHub |
|---|---|---|---|
| `rust` | a4ffb8f23 | 0.171 | yes |
| `fix/issues-from-4377`, the open pull request Oblikovati #4444 into `rust` | c888ad071 | 0.172 | yes |
| `next/preview` | b1eabb2b1 | 0.172 | no |
| `next/live` | 1347f4f67 | 0.172 | no |

**The merge of #4444 gives `rust` all items of the next table.** We checked this for commit 4c82ec27a of that branch.

No published build of the desktop has API 0.172: the newest nightly build is from 2026-12-15.

#### Items That `next/live` Has

The branch `rust` has none of these commits. The [live tests](../verification/workbench.md) used the items of M1 with a build of commit 2c4865d44, which is an ancestor of `next/live`, and then with a private build of the unchanged commit 701d52a39. This build has API 0.172 itself. The newest full run used a build of `next/preview` at commit 1990da9f1.

| Host item | Issue | Commits on `next/live` | Necessary for |
|---|---|---|---|
| API 0.172 in the desktop | no issue yet | 4dc7c093e. Its new functions are not connected | M1 workbench: without it, the desktop does not load Flow |
| Add-ins get the events of the workspace, so their commands start. By its source, `rust` already keeps the state of an add-in between calls | #4387 | 0e96c5ad4 | M1 workbench |
| Dockable windows and task panels are drawn | #4411 | a5f519427, 18d090551 | M1 workbench |
| Client graphics and legends are drawn | #4389 | 398c515ae, 76f4ded65, fb0365560, e11ba05b9 | M1 results |
| `body.list` face keys have the facet order | #4418 | dd4723f80 | M1 patches |
| Correct direction of reversed faces | #4419 | e06963192 | M1 inside point and forces |
| Modal dialogs are drawn, and `addins.callAutomation` gets to the add-in | #4391 | a5f519427, 23dc67bd9 | M1 workbench |
| Add-in to add-in automation | #4415 | 23dc67bd9 | M1 hand-off |

#### Gaps of the Host

We saw these gaps with a build of commit 2c4865d44 or in the source. The source of `next/live` at commit 701d52a39 does not correct them. With a build of this commit, the opening of the workbench had a pause of 747 ms, but nobody measured the pause of the first text alone again. "No issue yet" means that a search of the tracker found none.

| Gap | Issue | Effect on Flow |
|---|---|---|
| The attributes of a document are not saved | #4441 | The studies are in an interest record ([ADR-0013](../adr/0013-studies-in-a-document-interest-record.md)). `TestAttributesAreStillNotSaved` fails when the host corrects this |
| The window does not draw the commands of an add-in in the ribbon. It draws no gallery of environments and no Finish button | no issue yet | The entry is the context menu of the part ([ADR-0014](../adr/0014-enter-the-workbench-from-the-menu-of-the-part.md)), and **Finish Flow** is in the inspector |
| **View ▸ User Interface** lists no panel of an add-in | no issue yet | A closed panel comes back only with **Open Flow workbench** |
| The first text and the first clear surface of a new desktop stop its window, for 0.45 s to 0.63 s and for 0.22 s | no issue yet | A pause at the first opening of the workbench ([ADR-0016](../adr/0016-budget-of-50000-triangles.md)) |
| An add-in that waits for each answer gets one answer for each frame of the window, approximately each 70 ms | no issue yet | Flow asks for the geometry of a face only when its wall moves |
| No event comes before a save, and none after it | no issue yet | A save less than 0.4 s after a key does not have the last value |
| The readout control cuts a long value | no issue yet | Flow uses labels |
| The footer of a panel is below all its controls, so it can be out of view | no issue yet | **Solve** and **Stop** are in the header |
| Letters outside ASCII show as "?", except a short list of symbols such as ° and × (`crates/gui/src/ui_scale.rs`) | no issue yet | A name that the user gives can show "?" |
| The calls for client graphics and legends have no document (`clientGraphics.set`, `clientGraphics.delete`, and the calls for a legend). They work only on the document in front | no issue yet | After **Finish Flow**, the arrows, lids, and colors in a document behind it go away when this document comes to the front. After a deactivation, no code of Flow runs, and they can stay until the document closes. Flow needs a delete with a document ID, or the host must remove the graphics of an add-in that it deactivates |
| An event that comes after a deactivation gives an error in the status bar | no issue yet | No loss, only the text |
| In the browser build, the pane, the menu row, and the windows stay after a deactivation. The cause is in `wasmaddin` of `Oblikovati.API`: it holds its lock during `Deactivate`, and each host call needs this lock | no issue yet | Known from the source and from unit tests. Nobody tested it in a browser |
| A click on a plot point does not go to the add-in. The contract has the keys since API 0.172, but the host does not connect them | #4412 | M3 design points |
| No facets of an assembly with the transform of each part | no issue yet, after a check of the contract | M3 assemblies |
| No binary buffers for large meshes in client graphics | no issue yet | Not necessary for M1: 50,000 triangles with 7 digits are sufficient ([ADR-0016](../adr/0016-budget-of-50000-triangles.md)). M2 can need it |
| Native add-ins on macOS and Windows | #3966 (the port of the desktop) | M6. `crates/addin-host` has a loader for Linux, Windows, and macOS on `rust` and on `next/live`. Nobody tested Flow there |

#### Gaps of MCPBridge

These gaps are in `Oblikovati.AddIns.MCPBridge` 0.4.0 (commit `53f0647`, 723 tools). They are important for F12.4 and F10.5.

| Gap | Issue |
|---|---|
| No tool presses **OK** in a task panel | no issue yet |
| No tool drags a manipulator handle in the viewport (`manipulators_set` and `manipulators_remove` exist, but no drag action) | no issue yet |
| `addins_call_automation` refuses a JSON object as `args` | MCPBridge#112 has the same cause: the schema comes from the Go fields, and `args` is a `json.RawMessage`. Its list of tools does not have this one. MCPBridge#113 is about the same methods |

In an earlier build of MCPBridge 0.4.0, `capture_window` and `capture_viewport` reported a failure although the picture was written; with commit `53f0647`, `capture_window` succeeded without error.

---

## F12.4 — Live Certification (M1 and each milestone)

### User Stories

- **US-12.05:** As a quality engineer, I want each workflow to be driven in the real desktop, so that we find errors that unit tests cannot find.

### Functional Requirements and Acceptance Criteria

- A live test through `Oblikovati.AddIns.MCPBridge` makes the part, the study, the mesh, and the solve. It checks the numbers and takes screenshots of the viewport and the panels.
- The add-in passes the 12-point list of the Design System before a release.

---

## F12.5 — Checks and Releases on GitHub (M1)

### User Stories

- **US-12.06:** As a maintainer, I want a tested build of Flow for each release of the API, so that a user finds an add-in that their desktop can load.

### Functional Requirements and Acceptance Criteria

- Each pull request runs `make gate` and the race detector on Linux, and the unit tests and the library with its exports on macOS and Windows. A pull request from a fork gets no secret and no token that can write.
- A release has the tag `api-vX.Y.Z`, belongs to exactly one commit, and has all six platforms. The checks and the solver tests on v2606 pass before it is public ([ADR-0017](../adr/0017-a-release-for-each-api-version-from-a-tool-in-go.md)).
- Each release has its own version of Flow, so that the catalogue keeps the bundle for each older API.
- Each bundle has the license texts of Flow, of the API module, and of Go.
- A fault that is known before the long tests stops a release before them: a draft, a used version, a different API, or workflow files that differ from `main`.
- Two builds of one commit with the same tools give the same bytes.
- A release that failed does not start again without an end, and the error tells what to do.
- A developer can do all steps on their computer without a change on GitHub (`make rehearse`).

**State on 2026-12-26:** the workflow for pull requests runs on GitHub (`make gate`, the race detector, and the checks on macOS and Windows passed for commit `7a1a582d`), and the workflow **Solvers** passed on GitHub for commit `0239fc2` (run `51947478728`, OpenFOAM v2606). The workflow for a release did not run on GitHub yet, and the release is switched off. [RELEASING.md](../../RELEASING.md#what-is-not-proved) has the list of the parts that are not proved.
