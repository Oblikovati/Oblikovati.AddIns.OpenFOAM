# Epic E05: Boundary Conditions

**Sources:** OpenFOAM v2612 `finiteVolume` and `turbulenceModels` boundary conditions, Generative `interop.FlowStudy`.

---

## F05.1 — Inlets and Outlets (M1)

### User Stories

- **US-05.01:** As a designer, I want to give a flow rate in litres per minute or a pressure in bar, so that I can use the numbers from a data sheet.
- **US-05.02:** As a designer, I want to see an arrow and a value at each opening, so that I find a wrong direction before the run.

### Functional Requirements and Acceptance Criteria

- Inlet kinds: normal velocity, volume flow rate, mass flow rate, total pressure. Outlet kinds: static pressure, outflow rate.
- The user selects an intent, not a boundary type. One intent gives a consistent set of entries for all fields (`U`, `p`, turbulence, temperature).
- Pressure in the user interface is in Pa, bar, or psi. Incompressible solvers use kinematic pressure. The add-in converts with the density in both directions and never shows a kinematic value as Pa. The case files have pressures relative to a reference pressure (the first pressure outlet, or the first total pressure inlet when there is no outlet), `0/p` names it in a comment, and the reported pressures include it.
- An outlet permits a local reverse flow with a safe value. After the run, the engine looks at each opening, also at one with a net flow of 0. A reverse part of more than 1 % gives a warning with the share. The share is relative to all fluid that goes through the opening in the two directions. An opening with 0.5 % or less of the largest of these flows is not judged: such a flow is below the permitted error of the mass balance.
- A net flow against the kind of the opening gives wrong numbers. A converged run is then **Failed** with the reason `flow.reversed`, the opening, its condition, the flow, and the condition that fits: a total pressure inlet for an opening where fluid enters. A net flow of 0.5 % or less of the largest net flow has no known direction. A run that did not converge keeps its reason and gets a warning.

---

## F05.2 — Walls (M1)

### User Stories

- **US-05.03:** As a designer, I want each face without a condition to be a wall, so that I set only what is special.
- **US-05.04:** As a designer, I want a moving or a frictionless wall where I need it.

### Functional Requirements and Acceptance Criteria

- Kinds: no slip (default), slip, moving, and rotating. Roughness is available with turbulence from M2.
- A moving wall moves on itself: its direction is in each part of its face, for example along the axis of a cylinder. A different direction pushes fluid through the wall, and it is refused before the run with the code `condition.notTangent`, the face, and the largest angle. A wall with a speed of 0 can have each direction. The facets of a curved face are approximate. When they have sides along the axis, only the axis passes. With irregular facets, the direction must be 5° or less from the best direction of the facets, and the pattern of the facets must explain the tilt. Then a wrong direction can pass: the largest measured angle was 7° with 9 or more points around a bore, and 17° with 5 to 8 points. Facets that do not show the axis are refused, and the message asks for finer facets. A wall that turns around an axis needs the rotating kind.
- The tree shows the number of default walls, and a click highlights them.

---

## F05.3 — External and Symmetry Conditions (M2)

### User Stories

- **US-05.05:** As a vehicle designer, I want to give speed, direction, and ground motion once, so that the box faces get consistent conditions.

### Functional Requirements and Acceptance Criteria

- One **Free Stream** condition gives the values for all box faces. A symmetry plane can be at a CAD plane.

---

## F05.4 — Thermal Conditions (M4)

### User Stories

- **US-05.06:** As a thermal engineer, I want a fixed temperature, a heat flux, a total power, or a convection value on a face.

### Functional Requirements and Acceptance Criteria

- A total power is divided by the patch area of the mesh. The sum on the patch is equal to the request.

---

## F05.5 — Consistency Checks (M1)

### User Stories

- **US-05.07:** As a designer, I want a warning for an impossible combination before the run, so that I do not wait for a crash.

### Functional Requirements and Acceptance Criteria

- Named declines: no pressure reference, only flow-rate openings with a flow balance that is not zero, two conditions on one face, a condition on a face that is not in the fluid, and an inlet with a flow or a speed of 0 or less.
- Each supported pair of inlet and outlet kinds has a test that starts the solver and gives a stable solution.
