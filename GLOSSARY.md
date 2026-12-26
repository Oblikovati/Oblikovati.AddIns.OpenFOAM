# Oblikovati Flow Workbench

Flow and heat-transfer studies on Oblikovati CAD models, solved by an unmodified OpenFOAM installation.

## Language

### Study

**Flow Study**:
The complete, typed description of one simulation on one document: domain, fluid, physics, conditions, mesh request, and stop rules.
_Avoid_: Case, project, analysis, simulation file

**Readiness Check**:
The list of facts that a **Flow Study** still needs before a stage can start, each with the field that repairs it.
_Avoid_: Validation error list, warnings

**Design Point**:
One set of host parameter values, the **Flow Study** that ran with it, and its **Reported Values**.
_Avoid_: Configuration, variant, run number

**Geometry Fingerprint**:
A digest of the facets and face keys that a **Case** was made from. A different digest makes the results **Stale**.
_Avoid_: Version, revision

**Stale**:
The state of results whose **Geometry Fingerprint** or **Flow Study** digest is not equal to the current one. Stale results stay visible and marked. Before the add-in compared the present part, the results are **Checking**. When it could not read the part, they are **Not checked**.
_Avoid_: Dirty, invalid, outdated

### Domain

**Flow Domain**:
The volume that the fluid fills. Its kind is **Internal**, **External**, or **Fluid Body**.
_Avoid_: Control volume, enclosure, region

**Opening**:
A closed boundary loop of a CAD face through which fluid enters or leaves an internal **Flow Domain**. The face can be the one around the opening, or the wall of the channel that ends there. The add-in refuses a loop that cannot be an end of a channel. It accepts a loop inside the part, for example where the channel goes into a wider chamber, and gives a warning when the free space in front of the **Lid** is enclosed laterally by solid walls ([ADR-0020](docs/adr/0020-outermost-rim-opening-rule.md)).
_Avoid_: Port (Generative uses this word), hole, vent

**Lid**:
The triangulated surface that the add-in makes to close an **Opening**. Its normal points out of the fluid. It is never a feature in the CAD model.
_Avoid_: Cap, cover, plug

**Loop Witness**:
The area center and the area of a **Lid**, and the number of holes in its face, at the time of the selection. It shows when a change of the part gives the number of an **Opening** to a different hole.
_Avoid_: Loop signature, loop hash

**Inside Point**:
A point that is in the fluid. The mesher keeps the cells that connect to it.
_Avoid_: Material point, seed, locationInMesh (in the user interface)

**Leak**:
A path from the **Inside Point** to a point outside the **Flow Domain**.
_Avoid_: Gap, hole

### Identity

**Flow Patch**:
One named boundary surface of the mesh. It comes from one CAD face or from one **Lid**.
_Avoid_: Boundary, group, zone

**Patch ID**:
The short identifier that the add-in owns for a **Flow Patch** (`F0001` for a face, `L0001` for a **Lid**). It is stable for the life of the **Flow Study**.
_Avoid_: Face name, face index

**Patch Map**:
The stored relation between each **Patch ID** and its host face key or **Opening**.
_Avoid_: Lookup table

### Execution

**Runtime**:
One usable OpenFOAM installation and the method to start programs in it: native, container, WSL, or remote.
_Avoid_: Backend, engine, solver path

**Version Window**:
The OpenFOAM API numbers that this add-in release supports and tests.
_Avoid_: Compatibility list

**Case**:
The folder of files that the add-in generates for a **Runtime**. It is an output of the **Flow Study** and not its source.
_Avoid_: Study, project

**Case Store**:
The user folder that holds the **Cases**, outside the document.
_Avoid_: Temp folder, cache

**Case Overlay**:
The dictionary entries that an expert adds to the generated files. The add-in keeps them apart and applies them last.
_Avoid_: Manual edit, patch file

**Stage**:
One step of a run with its own inputs, programs, and **Evidence**: Surface, Mesh, Decompose, Solve, Sample.
_Avoid_: Phase, task

**Evidence**:
The files, log facts, and convergence values that prove the outcome of a **Stage**. An exit code alone is not **Evidence**.
_Avoid_: Status, success flag

**Outcome**:
The result class of a **Stage**: Complete, Not Converged, Diverged, Stopped, or Failed.
_Avoid_: OK, error

### Results

**Monitor**:
A value that the solver writes during the run, for example a residual, a force, or a mean pressure.
_Avoid_: Plot, probe

**Reported Value**:
One number with a unit, a definition, and an **Outcome** that the study gives to the document, to a **Design Point**, or to another add-in.
_Avoid_: Result, output parameter

**Sampled Surface**:
A triangulated surface with field values: a **Flow Patch**, a section plane, or an iso-surface.
_Avoid_: Plot, slice data

**View**:
One display or reading of the last result of a **Flow Study** (a **Section**, a **Streamline Set**, a **Probe**, or a **Force Group**). It is kept beside the study in the document, so a change to a **View** never makes a result **Stale**.
_Avoid_: Plot, post-processing item, visualization

**Section**:
A planar **View** that cuts through the fluid volume to show a field on a slice without a new solve.
_Avoid_: Slice, cut plane, clip

**Streamline Set**:
A **View** of tracks that follow the velocity field from seed points on an **Opening**, a line, or a point.
_Avoid_: Pathlines, ribbons, traces

**Probe**:
A **View** that reads the exact field values at the nearest point of the complete sample, without interpolation.
_Avoid_: Monitor, sensor, sample point

**Force Group**:
A **View** of fluid walls whose total, pressure, and viscous force and moment are calculated along an axis.
_Avoid_: Load set, wall force report

**Hand-off**:
A typed study or load set that goes from one add-in to a different add-in without a new selection by the user.
_Avoid_: Export, share
