# Epic E09: Parameters, Design Points, and Design Decisions

**Sources:** `Oblikovati.API` v0.172.0 (`parameters`), OpenVSP ADR-0007, Generative scheduler.

---

## F09.1 — Parameters In and Out (M3)

### User Stories

- **US-09.01:** As a designer, I want to use a model parameter or a formula in a study field, so that inlet speed follows the design.
- **US-09.02:** As a designer, I want the pressure drop to be a parameter of the document, so that a table or a drawing note can use it.

### Functional Requirements and Acceptance Criteria

- A study field accepts a number with a unit or a parameter name. A change of the parameter makes the study stale.
- Published values are reference parameters (read-only) with the prefix `flow_`. Only the add-in writes them.
- A stale or failed value is not published as current. The parameter keeps its value, and its comment says **stale**.
- A published value cannot drive the geometry that it depends on. The add-in refuses this loop by name.

---

## F09.2 — Design Points (M3)

### User Stories

- **US-09.03:** As a designer, I want to run a table of parameter values during the night and see all results in the morning.
- **US-09.04:** As a designer, I want a failed point to be a failed row and not a stopped table.

### Functional Requirements and Acceptance Criteria

- For each point: set parameters, rebuild, get facets, run, store. After the last point the model has its original values, also after a cancel or an error.
- A point whose geometry fails gives a row with the feature error.
- The mesh request is equal for all points, so that differences come from the design.
- The table can be exported as CSV with units and outcomes.

---

## F09.3 — Goals and Trade-off (M5)

### User Stories

- **US-09.05:** As a designer, I want to give a limit such as "pressure drop below 20 kPa" and see which points obey it.

### Functional Requirements and Acceptance Criteria

- Goals are on reported values. A point that is not **Complete** never counts as a pass.
- An optimizer is not in this scope. The automation interface gives Generative or a script the necessary methods.
