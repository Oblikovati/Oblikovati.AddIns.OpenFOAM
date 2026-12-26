# Epic E01: Flow Workbench, Study Lifecycle, and Persistence

**Sources:** Oblikovati Design System v1.1, `Oblikovati.API` v0.172.0 (`ui`, `dockableWindows`, `attributes`), Elmer, Generative, and OpenVSP add-ins.

---

## F01.1 — Flow Environment (M1)

### User Stories

- **US-01.01:** As a designer, I want to open **Flow** from the menu of my part and leave it with **Finish Flow**, so that flow work feels like a part of Oblikovati and not like a different program.
- **US-01.02:** As a designer, I want one tree, one inspector, and one bottom dock, so that I always know where to look.

### Functional Requirements and Acceptance Criteria

- The add-in registers one Tier 4 parallel environment (`uiTier: workbench`). Ribbon order: Study, Domain & Fluid, Boundary Conditions, Mesh, Solve, Results & Probes, Finish. A panel comes with its first command. **Stop the other run**, **Show the cause**, and **Use the found result** are not in the ribbon: each one repairs a state that a panel shows, and its button is there (`PlacementPanelAction`).
- The entry is the row **Open Flow workbench** in the context menu of the part in the Model browser, until the host draws the environments list and the ribbon of an add-in ([ADR-0014](../adr/0014-enter-the-workbench-from-the-menu-of-the-part.md)). Without a part in front, nothing opens, and the status bar shows "Open a part to use Flow."
- The tree and the inspector exist only while the workbench is open. **Finish Flow** removes them.
- Dock budget is `1 + 1 + 1`: study tree (left), inspector (right), monitor and log (bottom).
- Activation makes no pane, no window, no dialog, no message, and no process start. The runtime search runs on a worker and shows its result only in the study tree and in the section **Solve** of the inspector.
- 3D picks use a task panel. Settings use a modal dialog. Each long operation has progress and a cancel control.
- Icons are SVG 1.1 with the classes of the theme, so they are correct in the light and the dark theme. They have the layers `layer-body` and `layer-accent`. The third layer of the Design System, `layer-badge`, is optional ("Icon Design Guidelines", sections "Three-Layer Icon Anatomy" and "10-Point Icon QA Release Checklist", in the documentation of the host). Flow does not use it, because a row of the tree has its own badge.

---

## F01.2 — Studies in a Document (M1)

### User Stories

- **US-01.03:** As a designer, I want to have several flow studies in one part, copy one, and rename it, so that I can compare ideas.
- **US-01.04:** As a designer, I want the study to be in the `.opd` file, so that a colleague who opens the part sees the same setup and the same reported values.

### Functional Requirements and Acceptance Criteria

- All studies of a document are in one versioned JSON envelope in a document interest record of Flow, because the host does not save attributes ([ADR-0013](../adr/0013-studies-in-a-document-interest-record.md)). A save, a close, and an open give an equal study.
- A copy is independent. A change to the copy does not change the original.
- Deletion of a study with results asks for confirmation and tells the user the size of the case folder that it removes.
- An envelope from a newer add-in version opens as read-only with a message that names both format numbers. The add-in never writes such an envelope, so no entry gets lost.
- After the first release, each new field needs a new format number ([ADR-0013](../adr/0013-studies-in-a-document-interest-record.md#consequences)).
- Mesh and field files are not in the document. The document keeps the reported values. It has no path: the ID of the study names the case folder in the case store of the computer.

---

## F01.3 — Guided Readiness (M1)

### User Stories

- **US-01.05:** As a designer without CFD experience, I want to see what is still missing and select it to go to the correct field, so that I can complete a study without a manual.

### Functional Requirements and Acceptance Criteria

- The tree shows a state for each node: complete, incomplete, warning, error, stale, or checking. The state has text and an icon, not only a color.
- **Mesh** and **Solve** stay available when a check fails. They then open the first missing item and start no process.
- Each check has a stable code, one sentence, and a target field. The automation interface gives the same list.

---

## F01.4 — Stale Results and Undo (M1)

### User Stories

- **US-01.06:** As a designer, I want the add-in to tell me when the model changed after the solve, so that I do not use old numbers.
- **US-01.07:** As a designer, I want undo to restore a deleted condition, so that a mistake is cheap.

### Functional Requirements and Acceptance Criteria

- After a model change, the add-in calculates the geometry fingerprint again on a worker, for each study with a result and not only for the selected one. Until then the result says **Checking**, and when the add-in cannot read the part it says **Not checked**. If the fingerprint is different, results become **Stale** in the tree, in the legend title, and in the reported values.
- A change that does not alter the facets, for example a new color, does not make results stale.
- A lost face key makes only its own condition incomplete. All other conditions stay valid. The add-in never binds a condition to a near face without the user.
- Each study edit is one step in the undo history.
