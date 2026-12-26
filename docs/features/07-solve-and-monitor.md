# Epic E07: Solve, Monitor, and Control

**Sources:** function objects `solverInfo`, `surfaceFieldValue`, `forces`, `surfaces`, `abort`, `runTimeControl` (v2612 source), spike on v2512.

---

## F07.1 — Run in the Background (M1)

### User Stories

- **US-07.01:** As a designer, I want to continue to model while the solver runs, so that a run costs me no time.
- **US-07.02:** As a designer, I want the add-in to use a reasonable number of cores and to leave some for my work.

### Functional Requirements and Acceptance Criteria

- No host call waits for a solver. The host session thread returns at once from each export.
- Default ranks: physical cores minus two, at least one, and not more than one rank for 10,000 cells of the final mesh. The mesher runs on 1 rank and has several times as many cells during its run, so the engine decides the number after the mesh stage. A number that the user gives (`flowcase -ranks`) stays exact.
- One run at a time for each computer. More runs wait in a queue that the user can order.
- A model change during a run does not change the run. The run uses the facets that it started with.

---

## F07.2 — Live Monitor (M1)

### User Stories

- **US-07.03:** As a CFD user, I want live curves of residuals and of the values that I care about, so that I can stop a bad run early.
- **US-07.04:** As a designer, I want the pressure on the part to update during the run, so that I see the flow develop.

### Functional Requirements and Acceptance Criteria

- The bottom dock shows residuals (log scale) and reported values. An update comes at least each 2 seconds and does not reload the complete file.
- The surface in the viewport updates at write times. Scalars update without a new mesh when the surface is equal.
- The log view keeps the complete log on disk and shows a window of it.

---

## F07.3 — Stop, Continue, and Restart (M1)

### User Stories

- **US-07.05:** As a designer, I want **Stop and keep results**, so that I can use what is ready.
- **US-07.06:** As a CFD user, I want to change a relaxation value and continue from the last result.

### Functional Requirements and Acceptance Criteria

- **Stop** keeps the results: it writes the stop file. The solver writes its fields and ends. If it does not end in the grace time, the add-in ends the process group or the container by name.
- **Continue** starts from the last time that is complete without re-meshing, after rewriting solver dictionaries (`controlDict`, `fvSolution`, `fvSchemes`, `decomposeParDict`) for any updated iteration limit or **Velocity relaxation** (`(0, 1]`, or automatic default). It is not available when the mesh key or geometry fingerprint changed, and monitor curves join across sorted start-time folders.
- When the host closes, the add-in asks a local solver to stop and to write. No process and no container stays without an owner. After a crash of the host, the next **Solve** of the study ends the old solver ([ADR-0011](../adr/0011-study-in-the-document-and-cases-in-a-user-store.md)).

---

## F07.4 — Honest Outcome (M1)

### User Stories

- **US-07.07:** As a designer, I want the add-in to say clearly if I can trust the result, so that I do not use numbers from a failed run.

### Functional Requirements and Acceptance Criteria

- Outcomes: **Complete**, **Not Converged**, **Diverged**, **Stopped**, **Failed**.
- An exit code of 0 is not sufficient. The spike ran a case that ended with exit code 0 and a pressure of `1.9e21`. This input is a permanent regression test and must give **Diverged**.
- **Complete** needs: expected files, no fatal text, finite and bounded values, residual targets, and stable reported values in the last iterations.
- Mass balance between openings is in each report. An error above 0.5 % prevents **Complete**.

---

## F07.5 — Errors that Point to the Model (M1)

### User Stories

- **US-07.08:** As a designer, I want an error to name my face or my setting and not a dictionary line, so that I can repair it.

### Functional Requirements and Acceptance Criteria

- The add-in reads the fatal block (message, file, line) and uses the source map of the generated case to find the study object. Example: `0/U/boundaryField/F0003` opens the condition on that face.
- The original text is always one click away. An unknown error shows the original text and does not guess.
