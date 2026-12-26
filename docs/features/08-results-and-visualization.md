# Epic E08: Results in the Viewport

**Sources:** `Oblikovati.API` v0.172.0 (`clientGraphics`, `ViewportLegend`, `view.setClippingPlanes`), function objects `surfaces` and `streamLine`, spike on v2512.

---

## F08.1 — Fields on the CAD Model (M1)

### User Stories

- **US-08.01:** As a designer, I want to see pressure and velocity on my part in the same viewport, so that I do not need ParaView for normal work.

### Functional Requirements and Acceptance Criteria

- Fields in M1: pressure, velocity magnitude, wall shear stress. More fields come with their physics.
- The legend shows quantity, unit, range, study name, and outcome. A stale, stopped, or not converged result has this word in the legend, and so has a result that the add-in checks or could not check.
- When the pressures differ by less than 1 % of their size, for example by 1 Pa at 101325 Pa, the legend shows the differences from the reference pressure, and its title names this pressure.
- Colormaps: `obk.viridis` for magnitudes, `obk.plasma` for temperature, `obk.coolwarm` for signed values with the center at zero or at the reference.
- A result is in the overlay lane of the view ([ADR-0015](../adr/0015-results-in-the-overlay-lane.md)). The add-in keeps all visible layers together within the budget of 50,000 triangles and line segments ([ADR-0016](../adr/0016-budget-of-50000-triangles.md), [ADR-0018](../adr/0018-views-in-the-book-and-samples-by-stock-programs.md)) and says **reduced** in the legend when it reduces them. Numbers in the report always come from the complete data.

---

## F08.2 — Sections and Streamlines (M1)

### User Stories

- **US-08.02:** As a designer, I want to move a section plane through a finished result.
- **US-08.03:** As a designer, I want streamlines from an opening, so that I see where the flow separates.

### Functional Requirements and Acceptance Criteria

- A new plane or streamline set runs stock OpenFOAM post-processing on the last time (`postProcess` for pressure and velocity, `simpleFoam -postProcess` for wall shear stress and forces; [ADR-0018](../adr/0018-views-in-the-book-and-samples-by-stock-programs.md)). It does not run the solver again.
- The plane follows a manipulator and supports an optional cube limit so a plane in one branch does not touch an opening in a different branch. Sampling starts when the user releases the handle. The old plane stays until the new one is ready.
- Streamline seeds come from a patch, a line, or a point. A set with no line that has a length gives a message and not an empty view.
- The function object files are generated with all mandatory entries and with the list of fields to load.

---

## F08.3 — Probes and Reports (M1 probe and table, M3 report)

### User Stories

- **US-08.04:** As an engineer, I want to click a point and read the value, and keep it as a named reported value.
- **US-08.05:** As an engineer, I want a table of pressure drop, flow rates, forces, and coefficients with units.
- **US-08.06:** As an engineer, I want a report with images, settings, versions, and mesh quality, so that I can send evidence to a customer.

### Functional Requirements and Acceptance Criteria

- A probe gives the value of the sampled data and the distance to the nearest sample point. It does not extrapolate.
- Each reported value has its definition, for example "mean total pressure at Inlet minus Outlet".
- Force values give total, pressure part, and viscous part, for each patch group and about an axis from the model.

---

## F08.4 — Compare (M3)

### User Stories

- **US-08.07:** As a designer, I want two studies with the same color range side by side, and the difference in a table.

### Functional Requirements and Acceptance Criteria

- A compare view locks range, unit, and camera. The table shows absolute and relative differences and marks results that are not **Complete**.

---

## F08.5 — External Post-Processing (M1)

### User Stories

- **US-08.08:** As a CFD user, I want to open the case in ParaView with one click, so that I am not limited by the add-in.

### Functional Requirements and Acceptance Criteria

- The add-in makes the `.foam` file and opens ParaView if it is installed. If it is not installed, it shows the folder.
