# Epic E03: Flow Domain, Openings, and Patch Identity

**Sources:** `Oblikovati.API` v0.172.0 (`body.calculateFacets`, `face.calculateFacets`, `interaction.beginPick`), `snappyHexMesh` source, spike on v2512.

---

## F03.1 — Kind of Domain (M1 internal and fluid body, M2 external)

### User Stories

- **US-03.01:** As a designer of a valve or a manifold, I want to select the solid part and get the space inside it as the fluid, so that I do not model the fluid by hand.
- **US-03.02:** As a designer who already has a fluid body, I want to use this body directly.
- **US-03.03:** As a vehicle designer, I want a wind tunnel box around my part that uses good default distances, so that I can start with an external study quickly.

### Functional Requirements and Acceptance Criteria

- **Internal:** the fluid is the space that the solid and the lids enclose. **Fluid Body:** the solid is the fluid. **External:** a box minus the solids.
- The preview shows the domain in the viewport before a mesh run.
- The external box has sizes in multiples of the body length, optional symmetry, and an optional moving ground. A blockage above 5 % gives a readiness message.
- The CAD model does not change. The add-in makes no feature for the domain or for a lid.

---

## F03.2 — Openings (M1)

### User Stories

- **US-03.04:** As a designer, I want to click the end face of a pipe and get the opening in it closed, so that I do not make cover parts.

### Functional Requirements and Acceptance Criteria

- One click on a face finds the openings whose rim the face touches. A click on the end face of a pipe, or on a part of a divided one, gives the end of the bore. A click on the wall of the bore gives its two ends. One opening: it is accepted. More openings: the task panel lists them with a highlight for each.
- An opening needs one CAD face that has the complete rim: the face around the opening, or the wall in it. When both have two or more parts, the add-in tells the user that it cannot close the opening.
- A lid can look into the part and not out of it, for example where a port goes into a wider chamber. The run then has only the flow up to this lid. The add-in checks free space in front of the center of the lid, at most one diameter away, with room for one cell, and casts lateral rays in the plane of the lid ([ADR-0020](../adr/0020-outermost-rim-opening-rule.md)). If any lateral ray escapes to exterior space, the rim is an outermost rim (such as an exterior opening on the inner side of an L or U-channel) and gets no warning. If every lateral ray hits a solid wall (such as a stepped bore or deep counterbore), the opening gets the warning `opening.frontInPart` in the task panel, in the tree, in the inspector, and in the report of the run. The answer is invariant under rigid rotations of the part. The warning does not stop a run. A step that is less deep than approximately 1/8 of the diameter gives no warning. When a click finds more openings, the first selection is one without this warning, if there is one.
- The lid looks out of the fluid, also when the face is the wall of the channel. The two angles at the rim, between the lid and the faces at each side, decide which side is the wall.
- The lid uses the same boundary points as the face facets. The surface of the domain then has no free edge at the lid.
- A loop that is not flat within the resolution of the facets gives a named decline and suggests a fluid body.
- An opening keeps its identity after a parameter change when its face key stays. The number of a hole comes from the sizes of the holes in the face. The study thus also keeps a witness: the area center and the area of the lid, and the number of holes in the face. When the hole with this number is not clearly the nearest one to the witness, the study is refused before the run with the code `opening.loopChanged`, and the user selects the opening again. The same occurs when the number of holes changed and the hole does not have almost the same place and size. If a face had and has one hole, this hole can move and grow. It is refused when the outline is clearly nearer to the witness, or has almost its place and size and the hole has not. The README gives the limits of this check. An opening that is a complete face always passes.

---

## F03.3 — Patches Follow CAD Faces (M1)

### User Stories

- **US-03.05:** As a designer, I want results for each CAD face, so that I can ask for the force on one blade and not on the complete body.
- **US-03.06:** As a designer, I want my conditions to stay on the correct faces when I change a dimension.

### Functional Requirements and Acceptance Criteria

- Each CAD face becomes one flow patch with its patch ID. The patch map gives the face key for each patch ID.
- The add-in uses face keys from the host. It does not match faces by position or normal.
- A test with a part of 200 faces proves that each patch has the area of its CAD face within the facet tolerance.
- The user can give a name to a group of faces. The case keeps the short IDs, and the user interface shows the names.

---

## F03.4 — Inside Point and Leaks (M1)

### User Stories

- **US-03.07:** As a designer, I want the add-in to find the inside of the domain, so that I do not type coordinates.
- **US-03.08:** As a designer, I want to see where the domain leaks, so that I can close the forgotten opening.

### Functional Requirements and Acceptance Criteria

- The add-in proposes the inside point from a lid and proves that the point is not in the solid. The user can move the point.
- The case also has a point outside the domain. If the mesher finds a path between the two points, the stage ends as **Failed (leak)**. The viewport shows the leak path, and the panel offers **Add inlet** and **Add outlet**.
- The leak test uses the detection in `snappyHexMesh`. The add-in does not make a second one.

---

## F03.5 — Assemblies and Simplification (M3)

### User Stories

- **US-03.09:** As a machine designer, I want to select several parts of an assembly as walls, so that I can study the flow through a complete device.

### Functional Requirements and Acceptance Criteria

- Each occurrence gives its facets with its transform. A patch map entry has the occurrence path and the face key.
- A small gap between parts can be closed by a minimum gap size. The study records this size, and the preview shows the closed gaps.
- This feature needs assembly facets from the host. See **F12.3**.
