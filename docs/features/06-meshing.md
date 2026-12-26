# Epic E06: Meshing

**Sources:** `blockMesh`, `snappyHexMesh`, `checkMesh` (v2612 source), spike on v2512 with 38,096 cells and 3 of 3 layers.

---

## F06.1 — Mesh from an Intent (M1)

### User Stories

- **US-06.01:** As a designer, I want one control from coarse to fine and an estimate of the number of cells, so that I can balance time and quality.
- **US-06.02:** As a CFD user, I want to set size, levels, layers, and growth for a face or a zone.

### Functional Requirements and Acceptance Criteria

- The default cell size comes from the smallest opening and not from the size of the complete part. At the medium level, the cells **at the surface** are 1/12 of the hydraulic diameter of the smallest opening. The cells in the core of the bore are one level coarser. With this default mesh, the laminar pipe is +1.04 % from the analytic pressure drop and -0.37 % from the analytic center velocity (v2606 and v2612; see [the verification page](../verification/laminar-pipe.md#accuracy-of-the-default-mesh-and-feature-f061)).
- Local size on a face group gives a refinement level (`1` to `6`, at least `SurfaceLevel`), and the Mesh panel provides editable **Layer growth**. The panel shows the resulting cell size in millimetres (`TestLocalMeshRefinesSelectedFace` on v2606 and v2612).
- All quality limits come from the local cell size. A fixed volume limit such as `1e-13` is not permitted, because it is wrong for small parts.
- Host edges go to the mesher as feature edges, so that corners stay sharp.
- The estimate shows cells and memory (using available memory from `/proc/meminfo` on Linux, `GlobalMemoryStatusEx` on Windows, or `vm_stat` on macOS). A request above the free memory needs a confirmation before solve starts.

---

## F06.2 — Wall Layers and y+ (M1 laminar layers, M2 y+ target)

### User Stories

- **US-06.03:** As a CFD user, I want to give a target y+ and let the add-in calculate the first layer, so that the wall model is valid.

### Functional Requirements and Acceptance Criteria

- The add-in shows the calculated first layer height with its formula inputs.
- After the mesh run, the report gives requested and obtained layers for each patch. Less than 80 % coverage is a visible warning.
- After the solve, the report gives minimum, mean, and maximum y+ for each patch against the target.

---

## F06.3 — Mesh Inspection (M1)

### User Stories

- **US-06.04:** As a CFD user, I want to see the surface mesh, a section, and the bad cells in the viewport, so that I can repair the correct location.

### Functional Requirements and Acceptance Criteria

- The report shows cells, non-orthogonality, skewness, and the text of each failed check. Failed cells show at their position.
- The mesh stage is **Complete** only if `checkMesh` accepts the mesh, all expected patches exist, and each has faces.
- A patch whose area is more than 5 % different from the area of its CAD face or lid is a visible warning, with the worst patch first. Faces that go through an opening do not count.
- A mesh that `checkMesh` does not accept can run only after a confirmation bound to the key of that mesh ([ADR-0019](../adr/0019-a-refused-mesh-runs-by-its-key.md)). The results and legend then show this fact (`bad mesh`).

---

## F06.4 — Mesh Independence (M3)

### User Stories

- **US-06.05:** As an engineer, I want to run three mesh sizes and see how much a value changes, so that I can defend my number.

### Functional Requirements and Acceptance Criteria

- The study gives the values, the observed order, and a grid convergence index. If the series is not monotonic, the report says that no index is possible.
