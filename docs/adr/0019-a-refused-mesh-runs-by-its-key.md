# ADR-0019 — A Refused Mesh Runs by Its Key

## Context

`checkMesh` is the quality gate before every solve (feature F06.4). When a mesh fails one or more `checkMesh` checks, the pipeline fails the Mesh stage and refuses to start the solver.

In engineering work, a CAD part can have local sliver faces or non-orthogonal cells that `checkMesh` flags, while the user still needs an exploratory solution or wants to inspect whether the solver converges despite a local defect. Silently ignoring `checkMesh` would break the evidence principle (ADR-0009), whereas a blanket "ignore mesh checks" boolean would stay active after the user changes the mesh, edits the part, or upgrades OpenFOAM.

## Decision

1. **Deterministic mesh key:** Every run computes `casegen.MeshKey(c, version)` from the OpenFOAM API version and the exact bytes of the five files that define the mesh:
   - `system/blockMeshDict`
   - `system/snappyHexMeshDict`
   - `system/meshQualityDict`
   - `constant/triSurface/domain.stl`
   - `constant/triSurface/features.obj`

   The key has the form `"<version>:<sha256>"` (for example `"2606:..."`). It is recorded on `pipeline.Report.MeshKey` and `studybook.RunSummary.MeshKey`. Changes to boundary values (such as inlet velocity) or solver stop rules do not alter the mesh key.

2. **Explicit permission by key:** `study.MeshRequest.RefusedMesh` stores the `MeshKey` of a refused mesh that the user explicitly permitted after seeing the failed checks in a confirmation prompt.

3. **Automatic expiration:** During `examineMesh`, if `!mesh.OK`, the pipeline accepts the mesh stage only when `study.Mesh.RefusedMesh != "" && study.Mesh.RefusedMesh == report.MeshKey`. Any change to the mesh parameters, the CAD part (including feature edges), or the OpenFOAM version produces a different key, so the refusal and confirmation prompt return automatically.

4. **Visible evidence:** A permitted run keeps `Mesh.OK == false`, records the warning `"checkMesh does not accept the mesh, and the user permitted this run"`, and displays `bad mesh` in the viewport legend (`picture.Shown.BadMesh`).

## Considered Options

- **A boolean `IgnoreMeshChecks` flag on `MeshRequest`:** Rejected. A forgotten boolean would silently accept worse meshes after later CAD edits or OpenFOAM version changes.
- **Allowing any failed mesh to proceed with only a warning:** Rejected. Users without CFD experience must not accidentally rely on results from inverted or severely non-orthogonal cells.

## Consequences

- Older studies without `refusedMesh` and older reports/books without `meshKey` remain valid (ADR-0013).
- Changing inlet velocity or iteration limits on a permitted mesh does not re-prompt the user.
- Every number and legend from a permitted mesh stays visibly marked as coming from a bad mesh.
