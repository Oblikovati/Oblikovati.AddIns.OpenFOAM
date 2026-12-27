# Epic E05: Boundary Conditions

**Sources:** OpenFOAM v2612 `finiteVolume` and `turbulenceModels` boundary conditions, Generative `interop.FlowStudy`.

---

## F05.1 — Inlets and Outlets (M1)

### User Stories

- **US-05.01:** As a designer, I want to give a flow rate in litres per minute or a pressure in bar, so that I can use the numbers from a data sheet.
- **US-05.02:** As a designer, I want to see an arrow and a value at each opening, so that I find a wrong direction before the run.

### Functional Requirements and Acceptance Criteria

- Inlet kinds: normal velocity (`m/s`, `mm/s`, `km/h`), volume flow rate (`m3/s`, `m3/h`, `l/s`, `l/min`), mass flow rate (`kg/s`, `g/s`, `kg/h`), total pressure. Outlet kinds: static pressure, outflow rate (volume flow or mass flow).
- The user selects an intent, not a boundary type. One intent gives a consistent set of entries for all fields (`U`, `p`, turbulence, temperature).
- Pressure in the user interface is in Pa, kPa, bar, or psi. Incompressible solvers use kinematic pressure. The add-in converts with the density in both directions and never shows a kinematic value as Pa. The case files have pressures relative to a reference pressure (the first pressure outlet, or the first total pressure inlet when there is no outlet), `0/p` names it in a comment, and the reported pressures include it.
- An outlet permits a local reverse flow with a safe value. After the run, the engine looks at each opening, also at one with a net flow of 0. A reverse part of more than 1 % gives a warning with the share. The share is relative to all fluid that goes through the opening in the two directions. An opening with 0.5 % or less of the largest of these flows is not judged: such a flow is below the permitted error of the mass balance.
- A net flow against the kind of the opening gives wrong numbers. A converged run is then **Failed** with the reason `flow.reversed`, the opening, its condition, the flow, and the condition that fits: a total pressure inlet for an opening where fluid enters. A net flow of 0.5 % or less of the largest net flow has no known direction. A run that did not converge keeps its reason and gets a warning.

---

## F05.2 — Walls (M1)

### User Stories

- **US-05.03:** As a designer, I want each face without a condition to be a wall, so that I set only what is special.
- **US-05.04:** As a designer, I want a moving or a frictionless wall where I need it.

### Functional Requirements and Acceptance Criteria

- Kinds: no slip (default), slip, moving, and rotating (`rad/s`, `rpm`, or `deg/s`, with origin and axis from X, Y, Z, or a round CAD face). Roughness is available with turbulence from M2.
- A moving wall moves on itself: its direction is in each part of its face, for example along the axis of a cylinder. A different direction pushes fluid through the wall, and it is refused before the run with the code `condition.notTangent`, the face, and the largest angle. A wall with a speed of 0 can have each direction. The snapshot can have the axis of a cylinder or a cone from the CAD kernel. The angle is then the angle to the axis, and irregular facets have no effect. A cone never passes, because it does not move on itself along its axis: the angle is at least its half angle. The next limits and the table are for a curved face without an axis in the snapshot. Its facets are approximate. When they have sides along the axis, only the axis passes. With irregular facets, the direction must be 5° or less from the best direction of the facets, and the pattern of the facets must explain the tilt. Then a wrong direction can pass, and a correct axis can be refused (see the table). Facets that do not show the axis are refused, and the message asks for finer facets. A wall that turns around an axis needs the rotating kind.

  The table is measured with random facets, not proved. The facets go from one end of the face to the other. The lengths are 0.5 to 20 times the radius, with 40,000 faces for each of 9 lengths (10,000 for 21 to 30 points). The angles are rounded up.

  | Irregular facets | Largest wrong angle that passed | Correct axis refused |
  |---|---:|---|
  | Bore, 3 or 4 points around | 31° | 37 % to 100 % |
  | Bore, 5 to 8 points | 24° (14° from length 2, 8° from length 5) | 81 % at length 0.5, 23 % at 1, 1.3 % at 2, below 0.1 % from 3 |
  | Bore, 9 to 20 points | 11° (5° from length 2) | below 0.1 % |
  | Bore, 21 to 30 points | 2° | 0 % |
  | Rounding of 90°, 2 facets | 28° (7° from length 5) | 12 % to 81 % |
  | Rounding of 90°, 3 facets | 13° (3° from length 5) | 15 % at length 0.5, 1 % at 0.75, 0 % from 1 |
  | Rounding of 90°, 8 facets | 1° | 0 % |

  Rows of random points between the two ends make a refusal of the correct axis more frequent. A bore with 12 points around and 20 rows was refused in all of 300 cases for each length up to 2, and in none from length 5. A rounding with a different number of facets (3 to 8) at each end was refused in 2 % to 20 % of the cases.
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

- Named declines: no pressure reference (`pressure.noReference`), only flow-rate openings with a flow balance that differs by more than 0.5 % (`flow.imbalance`), two conditions on one face (`condition.duplicatePatch`), a condition on a face that is not in the fluid, and an inlet or outflow-rate outlet with a flow or a speed of 0 or less (`condition.notAbove0`).
- Each supported pair of inlet and outlet kinds (all 6 valid combinations) has a test (`TestAllInletOutletPairs`) that starts the solver and gives a stable solution within 5 % of analytic on v2606 and v2612.
