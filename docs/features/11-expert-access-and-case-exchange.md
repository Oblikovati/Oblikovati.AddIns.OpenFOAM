# Epic E11: Expert Access and Case Exchange

**Sources:** `foamDictionary`, OpenFOAM dictionary syntax, ADR-0004 and ADR-0005 of this repository.

---

## F11.1 — Export a Complete Case (M1)

### User Stories

- **US-11.01:** As a CFD user, I want to export a normal OpenFOAM case that runs without Oblikovati, so that I am never locked in.

### Functional Requirements and Acceptance Criteria

- The export has a short run script, the patch map, and a text file with study name, units, and versions. It runs in a terminal with an unmodified installation.
- The export works without a runtime.
- Two exports of one study are byte-equal. Dates and local paths are not in the case files.

---

## F11.2 — Case Overlay (M2)

### User Stories

- **US-11.02:** As a CFD expert, I want to add or replace a dictionary entry and keep it when the study changes, so that I can use features that the panels do not have.

### Functional Requirements and Acceptance Criteria

- The overlay is a list of file, entry path, and value. The preview shows the generated value and the new value.
- The add-in applies the overlay last. An overlay entry whose target does not exist any more is an error and is not dropped.
- Results show **Overlay active** and the number of entries.
- Dynamic code (`codeStream`, `#calc`, `coded` types, `systemCall`) and extra libraries are refused in an overlay from automation or from a document of a different user. The local user can permit them for one study after a warning, because this code runs on the computer.

---

## F11.3 — Import a Mesh or a Case (M5)

### User Stories

- **US-11.03:** As a CFD user, I want to use a mesh from Gmsh or a different tool with the setup of the add-in.
- **US-11.04:** As a CFD user, I want to open the results of an existing case on my part.

### Functional Requirements and Acceptance Criteria

- An imported mesh keeps its patch names. The user connects a name to a CAD face or uses it without CAD identity.
- A foreign case opens for results only. The add-in does not try to read a complete study from it.
