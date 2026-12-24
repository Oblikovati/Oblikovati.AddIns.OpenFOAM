# Epic E04: Fluids and Physics Models

**Sources:** OpenFOAM v2612 solvers and turbulence models, OpenFOAM tutorials, Generative `interop.FlowStudy`.

---

## F04.1 — Fluids (M1)

### User Stories

- **US-04.01:** As a designer, I want to select water, air, or oil at a temperature, so that I do not search for viscosity values.

### Functional Requirements and Acceptance Criteria

- The library gives density and viscosity with source and temperature range. A value outside the range gives a readiness message.
- Host materials can be used when they have the necessary fluid values. A missing value is named and is not replaced by zero.
- All fields show units. The case is in SI units. The study stores a value with its unit.

---

## F04.2 — Laminar and Turbulent Steady Flow (M1 laminar, M2 turbulent)

### User Stories

- **US-04.02:** As a designer, I want the add-in to calculate the Reynolds number and to recommend a flow model, so that I start with a reasonable choice.
- **US-04.03:** As a CFD user, I want to select the model and see the reason for the default.

### Functional Requirements and Acceptance Criteria

- The panel shows the Reynolds number for each opening, with the length and the velocity that it uses.
- Steady flow uses `simpleFoam`. Turbulence uses `kOmegaSST` as the default. `SpalartAllmaras`, `realizableKE`, and `kOmegaSSTLM` are optional.
- A turbulent request in a release that has no verified turbulence case is refused by name. It does not run as laminar.
- Inlet turbulence uses intensity and length scale. The add-in calculates `k`, `omega`, and `epsilon` and shows them.

---

## F04.3 — Heat Transfer (M4)

### User Stories

- **US-04.04:** As an electronics designer, I want the temperature of a heat sink with fan or natural cooling, so that I can check the limit of a component.

### Functional Requirements and Acceptance Criteria

- First: heat transport in the fluid with buoyancy. Second: solid bodies with their own conductivity in one conjugate study (`chtMultiRegionSimpleFoam`).
- Each solid body takes its material from the host. Heat sources are given in watts for each body.
- The report has an energy balance. An error above the limit makes the outcome **Not Converged**.

---

## F04.4 — Transient Flow (M5)

### User Stories

- **US-04.05:** As a CFD user, I want a transient study with a time step that obeys a Courant limit, so that I can see vortex shedding or a start-up.

### Functional Requirements and Acceptance Criteria

- Transient flow uses `pimpleFoam` with an adjustable time step. The panel shows an estimate of the disk size before the run.
- The time slider shows written times only. Averages have a start time that the user can see and change.

---

## F04.5 — Rotating, Porous, and Free-Surface Flow (M5)

### User Stories

- **US-04.06:** As a pump or fan designer, I want to select a body as the rotating zone and give its speed, so that I get pressure rise and torque.
- **US-04.07:** As a designer, I want to give a filter a pressure loss, so that I do not model its fibers.
- **US-04.08:** As a tank designer, I want to see a liquid surface move.

### Functional Requirements and Acceptance Criteria

- A steady rotating study uses a multiple reference frame zone. The zone comes from a CAD body, and the axis comes from a CAD axis or a cylinder face.
- A porous zone uses Darcy and Forchheimer values, or a pressure-loss table that the add-in fits. The panel shows the fit error.
- Free-surface flow uses `interIsoFoam` with two fluids from the library.
