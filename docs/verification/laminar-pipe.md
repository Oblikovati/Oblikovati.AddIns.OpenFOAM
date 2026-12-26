# Verification: Laminar Pipe

This page compares the engine with analytic values. The numbers come from the tests in `solvertest/`.

## Runtimes of the Version Window

| OpenFOAM version | Origin of the runtime | Solver tests of this page, on 2026-12-25 |
|---|---|---|
| v2606 | The official image `opencfd/openfoam-run:2606`, digest `sha256:4229997e74defb81548222d511b8e3b95b98305e5df41b8e88b031813fe47eeb` | 26 of 26 pass, 966 s on a computer with other load, code of commit 3fcad4d |
| v2612 | **Our own build.** No official image and no package existed. The official source tag `OpenFOAM-v2612` (commit `1938cc3c`, 2026-12-16) was compiled with its `Allwmake` in a container of `opencfd/openfoam-default` (Ubuntu 24.04). The local image is `opencfd/openfoam-default:2612-local-build` | 26 of 26 pass, 397 s, code of commit f93f106 |

Later on the same day, the suite had two more tests: [divided end faces](#divided-end-faces) and [pressure on the wall](#pressure-on-the-wall). With the code of commit 8c58a58, 28 of 28 tests passed on v2606 (694 s) and on v2612 (591 s). The two sections have the numbers of that run. All other numbers are from the runs in the table.

On 2026-12-26, with the corrections of the review of pull request 1 (code of commit df268ae), 28 of 28 tests passed on v2606 (590 s). With the code of commit 90bc020, which has the same code of the product, 28 of 28 passed on v2612 (460 s).

Later on 2026-12-26, after plan 2b added five more solver tests (wall shear stress, limited section, streamlines from a line and a point, force on the bore, and bad faces with the mesh view), 33 of 33 tests passed on v2606 (503 s) and on v2612 (458 s). The five sections below have the numbers of those runs.

Later on 2026-12-26, after plan 2c added four more solver tests (all six inlet-outlet pairs, rotating pipe wall, local face refinement, and continue from the last time folder on 1 and 2 ranks), 37 of 37 top-level tests (45 including subtests) passed on v2606 (965 s) and on v2612 (543 s). The four plan 2c sections below have the numbers of those runs.

**Run the tests on v2612 again when an official package exists.** The result of our own build is no evidence for the build of a different person.

To run the tests:

```text
make test-solvers FLOW_RUNTIME="<label>"
make test-solvers FLOW_RUNTIME="docker 2606 opencfd/openfoam-run:2606"
```

Without a label, the target fails and prints the labels of the installations on the computer.

**The numbers on this page are equal for v2606 and v2612, unless the text gives two values or names a version.** Times, the last digits of the mass balance, and the values of a diverged run differ. Some measurements were made by hand with v2512, which is outside the window; no test repeats them, and the text names the version at each of them. Before the window runs, the tests of that time also passed with v2512, in the container image `opencfd/openfoam-default:latest` (digest `sha256:33fb575aa9980d2bc42fd58c75ae698c489293ba30c991380fe3f899c622f319`) and with the native runtime inside a container of that image. An installation directly on a computer is not tested.

## Analytic Case

| Quantity | Value |
|---|---|
| Bore, length | D = 10 mm, L = 100 mm |
| Fluid | water, density 998.2 kg/m³, viscosity 1e-6 m²/s |
| Mean velocity at the inlet | U = 2 mm/s, uniform |
| Reynolds number | 20 |
| Entry length | approximately 1.7 D |
| Pressure gradient | 32 ν U / D² = 6.4e-4 m/s² |
| Pressure drop from x = 50 mm to x = 80 mm | 0.0191654 Pa |
| Center velocity | 2 U = 4 mm/s |
| Area of the bore | 7.854e-5 m² |

The pressure drop is the difference between the area means of the pressure on two sections. The center velocity is on the axis at x = 50 mm. The limit for each of them is 5 %.

## Results of the Pipe

Runs with 12 and 24 cells have 4 ranks if the table does not give a different number. "Cells across" is the bore divided by the size of a cell at the surface. "Core" tells how much larger the cells in the center of the bore are.

| Case | Cells across | Core | Cells | Pressure drop | Difference | Center velocity | Difference |
|---|---:|---|---:|---:|---:|---:|---:|
| Expected | | | | 0.0191654 Pa | | 4 mm/s | |
| **Default mesh of a new study** | 12 | 2 times | 23,124 | 0.0193638 Pa | +1.04 % | 3.985 mm/s | -0.37 % |
| Default mesh, fine core | 12 | equal | 24,960 | 0.0194425 Pa | +1.45 % | 4.004 mm/s | +0.11 % |
| Finer mesh | 24 | 2 times | 112,254 | 0.0191629 Pa | -0.01 % | 3.988 mm/s | -0.29 % |

A pipe with all lengths × 0.1 and the velocity × 10 has the same Reynolds number. Its expected values are 1.91654 Pa and 40 mm/s.

| Case | Cells across | Cells | Pressure drop | Difference | Center velocity | Difference |
|---|---:|---:|---:|---:|---:|---:|
| Small pipe | 12 | 23,124 | 1.93638 Pa | +1.04 % | 39.85 mm/s | -0.37 % |

The differences are equal to those of the large pipe. Thus no limit in the case depends on the size of the part, for a part 10 times smaller.

### Convergence with the Mesh

These pipes have 256 facets around the bore and 8 ranks. The pipes above have 64 facets. A bore of 64 facets is 0.16 % smaller than the circle, and a finer mesh does not remove this difference.

| Core | Cells across | Cells | Pressure drop | Center velocity |
|---|---:|---:|---:|---:|
| 2 times | 12 | 23,004 | +0.74 % | -0.89 % |
| 2 times | 24 | 112,254 | -0.35 % | -0.78 % |
| 2 times | 48 | 522,585 | -0.20 % | -0.50 % |
| equal | 12 | 24,960 | +1.14 % | -0.32 % |
| equal | 24 | 156,000 | +0.31 % | -0.30 % |

The error of the pressure drop gets smaller with each step. Two facts are important for a reader:

- **The error changes its sign** between 12 and 24 cells when the core is coarser. Two errors with opposite signs are then in the result: one from the cell size, and one from the change of the cell size between the wall and the core. The -0.01 % of the finer mesh above is thus partly good luck. With one cell size, the sign does not change.
- **The error does not decrease with the square of the cell size.** Do not use these numbers for an extrapolation. A residual target of 1e-8 gave the same values as the default, so the iterations are not the reason. This was one measurement by hand with v2512, and no test repeats it.

### Accuracy of the Default Mesh and Feature F06.1

An earlier text of F06.1 said that an opening has at least 12 cells across it at the medium level. This was not exact. The mesher makes the cells **at the surface** 1/12 of the bore, and the core is one level coarser.

**Decision: the default mesh stays, and the text of F06.1 is corrected.** The default is within 1.1 % for the pressure drop and 0.4 % for the center velocity. A fine core makes the center velocity better, but the pressure drop becomes worse (+1.45 %). In this pipe the difference is small, because the coarse core has only approximately 260 cells, or 4 in each section. In a part with much more space than wall, a fine core can need up to 8 times the cells there.

## Sections and Streamlines

Default mesh, 23,124 cells, section at x = 50 mm, 40 start points on the inlet.

| Quantity | Expected | Limit | Obtained | Difference |
|---|---:|---:|---:|---:|
| Area of the section | 7.854e-5 m² | 2 % | 7.78031e-5 m² | -0.94 % |
| Largest velocity | 4 mm/s | 5 % | 3.994 mm/s | -0.15 % |
| Streamlines longer than 90 mm | 1 or more | | 40 | |

Each start point gives one long line and one very short line, thus the file has 80 lines.

## Pipes with a Total Pressure at the Inlet

The pipe is 100 mm long, and the outlet is at 0 Pa. The expected velocity U comes from the correlation of Shah (1978) for the entry length of a round pipe with a uniform inlet, together with the pressure that becomes velocity:

```text
total pressure = (density U² / 2) (1 + 4 x+ F)
F  = 3.44/sqrt(x+) + (1.25/(4 x+) + 16 - 3.44/sqrt(x+)) / (1 + C/x+²)
x+ = L / (D Re),  Re = U D / viscosity,  C = 0.00021
```

The paper itself was not read. A second source confirms the constant 3.44 and gives C = 2.12e-4. This value of C changes the expected velocities by 0.03 % or less.

The mesh is the default mesh with 23,124 cells. All runs are Complete.

| Total pressure | Reynolds number | Iterations | Expected mean velocity | Obtained | Difference |
|---:|---:|---:|---:|---:|---:|
| 0.1 Pa | 28 | 241 | 2.849 mm/s | 2.821 mm/s | -0.99 % |
| 1 Pa | 187 | 299 | 19.09 mm/s | 18.73 mm/s | -1.88 % |
| 20 Pa | 1315 | 337 | 131.6 mm/s | 131.5 mm/s | -0.06 % |

## Other Conditions

These tests use the pipe of the analytic case, with 4 ranks. The mesh is coarse (8 cells across: 8,960 cells, and 8,763 for the fluid body), because these tests check the entries of a condition and not the accuracy of the mesh. The case with the moving wall has the default mesh.

| Case | Quantity | Expected | Obtained | Difference |
|---|---|---:|---:|---:|
| Velocity inlet of 2 mm/s | flow at the inlet: speed × area of the inlet in the mesh | 1.54038e-7 m³/s | 1.54038e-7 m³/s | 0.00 % |
| | pressure drop from x = 50 mm to x = 80 mm | 0.0191654 Pa | 0.0194011 Pa | +1.23 % |
| | center velocity | 4 mm/s | 3.862 mm/s | -3.44 % |
| Slip wall | pressure drop from x = 50 mm to x = 80 mm | 0 Pa | -3.7e-12 Pa | |
| | largest velocity, compared with the mean velocity of the mesh | 2.04068 mm/s | 2.04069 mm/s | +0.00 % |
| Bore that moves with 1 mm/s along its axis | pressure drop: 32 ν (U - 1 mm/s) / D², one half of the usual pipe | 0.0095827 Pa | 0.0097764 Pa | +2.02 % |
| | center velocity: 1 mm/s + 2 (U - 1 mm/s) | 3 mm/s | 3.013 mm/s | +0.44 % |
| `fluidBody`: a solid cylinder is the fluid | pressure drop from x = 50 mm to x = 80 mm | 0.0191654 Pa | 0.0197984 Pa | +3.30 % |
| | center velocity | 4 mm/s | 3.962 mm/s | -0.94 % |

With the coarse mesh, the pressure drop of the moving wall was 5.23 % too high (measured with v2512), which is outside the limit of 5 %. The limit did not change. The bore of the coarse mesh is 2 % too small, and the inlet has a fixed flow rate. The velocity is thus 2 % higher, and this is 4 % of the difference between the fluid and the wall.

### All Six Inlet-Outlet Pairs

`TestAllInletOutletPairs` solves every supported pair of inlet and outlet kinds on the default mesh (23,124 cells, 4 ranks) for the laminar pipe with water and mean velocity 2 mm/s (`Re = 20`, expected section pressure drop `0.0191654 Pa`, expected center velocity `4 mm/s`, limit 5 %). Every pair ends **Complete**, and the values are equal on v2606 and v2612.

| Inlet and outlet pair | Pressure drop | Difference | Center velocity | Difference |
|---|---:|---:|---:|---:|
| Velocity inlet (`2 mm/s`) × pressure outlet (`0 Pa`) | 0.0191775 Pa | +0.06 % | 3.947 mm/s | -1.33 % |
| Volume flow inlet (`0.00942478 l/min`) × pressure outlet (`0 Pa`) | 0.0193638 Pa | +1.04 % | 3.985 mm/s | -0.37 % |
| Mass flow inlet (`0.156797 g/s`) × pressure outlet (`0 Pa`) | 0.0193638 Pa | +1.04 % | 3.985 mm/s | -0.37 % |
| Total pressure inlet (Shah, `0.0691 Pa`) × pressure outlet (`0 Pa`) | 0.0191845 Pa | +0.10 % | 3.948 mm/s | -1.31 % |
| Total pressure inlet (`100 Pa`) × volume flow outlet (`0.00942478 l/min`) | 0.0193636 Pa | +1.03 % | 3.985 mm/s | -0.38 % |
| Total pressure inlet (`100 Pa`) × mass flow outlet (`0.156797 g/s`) | 0.0193636 Pa | +1.03 % | 3.985 mm/s | -0.38 % |

### Rotating Pipe Wall

`TestRotatingPipeWall` rotates the bore of the default pipe (23,124 cells, 4 ranks) at `1.0 rad/s` around the X axis while water flows through it at `Re = 20`. In laminar Poiseuille flow, the axial pressure gradient matches the stationary pipe, and the developed interior fluid rotates as a rigid body at `u_theta / r = 1.0 rad/s` (limit 5 %). The values are equal on v2606 and v2612.

| Quantity | Expected | Obtained | Difference |
|---|---:|---:|---:|
| Axial section pressure drop from x = 50 mm to x = 80 mm | 0.0191654 Pa | 0.0195203 Pa | +1.85 % |
| Mean interior rotation rate `u_theta / r` at x = 80 mm (`1,008` points in `1 mm < r < 4.5 mm`) | 1.0 rad/s | 0.994462 rad/s | -0.55 % |

### Local Face Refinement

`TestLocalMeshRefinesSelectedFace` adds a local refinement size (`Level 2`) on the bore face `F0001` of the default pipe (4 ranks). The mesh passes `checkMesh` and ends **Complete**. The values are equal on v2606 and v2612.

| Quantity | Default mesh | Local size Level 2 on bore | Difference from analytic |
|---|---:|---:|---:|
| Total cells | 23,124 | 108,968 | |
| Faces on bore patch `F0001` | 3,720 | 15,665 | |
| Pressure drop from x = 50 mm to x = 80 mm | 0.0193638 Pa (+1.04 %) | 0.019153 Pa | -0.06 % |
| Center velocity at x = 50 mm | 3.985 mm/s (-0.37 %) | 3.958 mm/s | -1.04 % |

### Continue from Last Result

`TestContinueAfterStopAndRelaxationChange` runs the default pipe (23,124 cells) to `MaxIterations = 30` (`NotConverged`), verifies that a changed mesh (`CellsAcrossOpening`) is refused with `NotReadyError`, then sets `VelocityRelaxation = 0.7` and `MaxIterations = 200` and continues without re-meshing (`blockMesh`, `snappyHexMesh`, and `checkMesh` do not run, `polyMesh/points` is unchanged, `simpleFoam` resumes at `Time = 31`, and `MonitorRows` joins the monitor history from iteration 1 past 30). Both 1-rank and parallel 2-rank runs (`decomposePar -force -latestTime` → `mpirun -np 2 simpleFoam -parallel` → `reconstructPar -latestTime`) end **Complete** with identical values on v2606 and v2612.

| Ranks | Initial outcome | Continued outcome | Pressure drop | Difference | Center velocity | Difference |
|---:|---|---|---:|---:|---:|---:|
| 1 | NotConverged (30 iters) | Complete | 0.0193636 Pa | +1.03 % | 3.985 mm/s | -0.38 % |
| 2 | NotConverged (30 iters) | Complete | 0.0193636 Pa | +1.03 % | 3.985 mm/s | -0.38 % |

### Divided End Faces

`TestDividedEndFacesAreTheSameFlow` has the same pipe with end rings that are divided into parts. The lids then come from the wall of the bore and not from the rings. The mesh is the coarse one with 8,960 cells. The values are equal on v2606 and v2612.

| Quantity | Expected | Obtained | Difference |
|---|---:|---:|---:|
| Pressure drop from x = 50 mm to x = 80 mm | 0.0191654 Pa | 0.0197842 Pa | +3.23 % |
| Center velocity | 4 mm/s | 3.93849 mm/s | -1.54 % |
| Pressure drop from the inlet to the outlet, compared with the usual pipe | 0.0700112 Pa | 0.0700073 Pa | -0.01 % |

### Pressure on the Wall

`TestWallPressureOfThePipe` samples the wall of the bore, as the workbench does for its colors. The values are equal on v2606 and v2612.

| Quantity | Expected | Obtained | Difference |
|---|---:|---:|---:|
| Area of the wall | 0.00314159 m² | 0.00313304 m² | -0.27 % |
| Pressure at x = 50 mm | 0.0319424 Pa | 0.0321132 Pa | +0.53 % |

### Wall Shear Stress

`TestWallShearStressOfThePipe` runs `simpleFoam -postProcess` with `wallShearStress` (`writeFields false`) before `surfaces` on the default mesh (23,124 cells). The expected value is `density × 6.4e-4 m/s² × D / 4 = 1.5971e-3 Pa`, with a limit of 5 %. The value is equal on v2606 and v2612.

| Quantity | Expected | Obtained | Difference |
|---|---:|---:|---:|
| Mean wall shear stress between x = 45 mm and x = 55 mm | 1.5971e-3 Pa | 1.5933e-3 Pa | -0.24 % |

### Limited Section Beside a Different Branch

`TestSectionBesideAnOpeningOfADifferentBranch` solves a tee (10 mm bore, 37,164 cells) and places a section in the plane of the end of the branch. Without a limit, the plane touches the opening of the branch and is refused. With a cube limit around the main pipe, it cuts only the main pipe, with a limit of 2 %. The value is equal on v2606 and v2612.

| Quantity | Expected | Obtained | Difference |
|---|---:|---:|---:|
| Area of the limited section in the main pipe | 7.854e-5 m² | 7.78031e-5 m² | -0.94 % |

### Streamlines from a Line and a Point

`TestStreamlinesFromALineAndAPoint` samples two sets on the default mesh (23,124 cells). The values are equal on v2606 and v2612.

| Case | Expected | Limit | Obtained | Difference |
|---|---:|---:|---:|---:|
| Single point on the axis at x = 50 mm (2 tracks, upstream and downstream) | 50.0 mm each | 2 % | 50.000 mm each | +0.00 % |
| Line of 5 points from y = -4 mm to y = 20 mm across the pipe | 4 tracks from the 2 points in the fluid, warning `3 of 5` | | 4 tracks (total length 200.1 mm), warning `3 of 5 start points are not in the fluid` | |

### Force on the Bore

`TestForceOnTheBore` calculates the force and moment on the bore of the default pipe (23,124 cells) with `simpleFoam -postProcess`. The expected axial force is the pressure drop times the area of the bore (`0.0690489 Pa × 7.854e-5 m² = 5.4231e-6 N`, limit 5 %). The moment about the Z axis through `(0, -10 mm, 0)` has a limit of 1 %. The values are equal on v2606 and v2612.

| Quantity | Expected | Obtained | Difference |
|---|---:|---:|---:|
| Total axial force along X | 5.4231e-6 N | 5.29313e-6 N | -2.40 % |
| Pressure part along X | | -2.9692e-9 N | |
| Viscous part along X | > 99 % of total | 5.2961e-6 N (100.06 % of total) | |
| Moment about Z through (0, -10 mm, 0) | -5.29313e-8 N·m | -5.29065e-8 N·m | -0.05 % |

### Bad Faces and Mesh View

`TestBadFacesAreAtTheirPlace` moves the mesh point nearest to `(50, 0, 0)` mm (point 12,087) by `(2, 1.2, 0)` mm and runs `checkMesh -writeSets vtp` and `MeshView` without a solution. The values are equal on v2606 and v2612.

| Quantity | Expected | Obtained |
|---|---|---|
| `checkMesh` verdict | Refused (`OK = false`) | Refused (`1` non-orthogonality error, `1` face pyramid error) |
| Largest / mean non-orthogonality, largest skewness | | 100.824° / 7.088°, 2.546 |
| Distance from moved point to nearest point of `nonOrthoFaces` | < 3 mm | 0.748 mm |
| `MeshView` without a solution | Wall edges and section edges | 8,287 wall edges, 3,492 section edges |

### Local Reverse Flow

The elbow has a bend radius of 7.5 mm, an outlet leg of 5 mm, and the Reynolds number 1900. A vortex after the bend goes through the outlet. The report has the warning `local reverse flow` with 2.93e-7 m³/s, or 1.9 % of the fluid that goes through the outlet in the two directions. The sum of the negative face fluxes in the result file is equal.

## A Shape That Is Not Straight

The elbow has a bore of 10 mm, a bend of 90° with a radius of 15 mm at the center line, and two legs of 40 mm. It has the flow of the usual pipe.

| Quantity | Reference | Obtained |
|---|---:|---:|
| Outcome | Complete | Complete |
| Cells | | 24,198 |
| Layers on the two legs and the bend | 3 of 3, limit 80 % | 3 of 3, 100 % of the thickness |
| Largest number of cells during the mesher run | 111,005 (estimate) | 58,909 |
| Cells of one level on a line through the surface (`BandCells`) | 4 (constant) | 2.55 |
| Area of the section in the bend | 7.854e-5 m² | 7.80056e-5 m² (-0.68 %) |
| Pressure drop from the inlet to the outlet | 0.0713446 Pa (straight pipe of equal length) | 0.0719261 Pa (+0.82 %) |

The estimate is above the real number of cells, so it refuses a mesh that is too large before the run. An expansion, a branch, and a narrow gap are not measured.

## Failures

| Case | Expected | Obtained |
|---|---|---|
| Pipe of 20 mm, 20 Pa at the inlet, relaxation 0.9 for U | Diverged | Diverged. The solver stops with a floating point exception (exit code 136) |
| The same case with a limit of 200 iterations | Diverged | Diverged. **The exit code is 0**, and the pressure is above 1e59 m²/s² |
| Outlet lid with one triangle | Failed, with a path | Failed, `leak: postProcessing/constant/leakPath.vtp`, 6,759 points |
| Stop after 20 iterations | Stopped, with fields | Stopped. The last result has `U` and `p`. The stop was at iteration 104 (v2606, computer with other load) and 29 (v2612) |
| Total pressure inlet at 0 Pa, outlet at 1 Pa | Failed, `flow.reversed` | Failed, `flow.reversed` with the two openings and 1.256e-6 m³/s. The solver itself converges |
| Bore that moves across its axis | refused, `condition.notTangent` | refused before the first program |

The first two cases have a relaxation that the engine does not use for this inlet. Its own value is 0.7, and the table above shows that it converges. The progress comes one time each second, so the stop is at some iteration after 20.

## CAD Faces and Patches

The bore of the usual pipe is divided into many CAD faces, which continue each other without a corner. The tests compare the area of each patch with the area of its CAD face.

| Faces in the bore | Cells across | Size of a face | Patches | Largest difference | Faces above 5 % |
|---:|---:|---|---:|---:|---:|
| 200 | 12 | 3.1 mm × 5 mm | 200 | 2.2 % | 0 |
| 1,000 | 24 | 1.6 mm × 2 mm | 1,000 | 6.4 % | 63 |

The limit of 5 % is for the case with 200 faces. A face of the second case has only approximately 4 × 5 cells. Two of its 1,000 faces also have a warning about their layers.

The engine makes the same comparison after each mesh run, for all openings and all walls. A difference of more than 5 % is a warning in the report, with the patch, its CAD face, and the two areas. The report lists the 10 worst patches and gives the number of all of them. The case with 1,000 faces has these warnings, and the case with 200 faces has none. One measurement by hand with v2512 gave 0.04 s for the comparison of 1,000 faces, in a mesh run of 17.8 s.

A CAD face that goes through an opening is only in part at the fluid, and it takes a part of the opening. The engine does not compare such a face and such an opening, and one warning line names them with the reason. A test has a rod of 3 mm that comes out of the outlet: the side of the rod has 50 % of its CAD area in the mesh, the outlet has 90 %, and the report has only this line about areas.

These tests found a defect with v2512. The mesher did not move its points to the edge between two smooth faces, and areas were up to 17 % (200 faces) and 27 % (1,000 faces) wrong. The entry `multiRegionFeatureSnap` in `snapControls` is now `true`.

### Cost of Many Faces (Input for ADR-0006)

The mesher runs on 1 rank and the solver on 4 ranks. **The times depend on the computer and its load.** The v2606 run was on a computer with other load: its row with 200 faces and 24 cells needed more mesh time than its row with 1,000 faces. Compare only the rows of one version with each other.

| Faces in the bore | Cells across | Cells | Mesh v2606 | Mesh v2612 | Solve v2606 | Solve v2612 | Mesh files | Complete case |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 1 | 12 | 23,124 | 6.5 s | 3.5 s | 4.2 s | 2.6 s | 4.0 MB | 17.8 MB |
| 200 | 12 | 23,724 | 8.1 s | 3.7 s | 3.5 s | 2.8 s | 4.2 MB | 19.6 MB |
| 1 | 24 | 112,254 | 36.1 s | 12.4 s | 13.7 s | 5.9 s | 20.9 MB | 71.8 MB |
| 200 | 24 | 114,386 | 60.4 s | 14.0 s | 16.7 s | 6.5 s | 21.4 MB | 74.5 MB (v2606), 74.6 MB (v2612) |
| 1,000 | 24 | 117,506 | 37.2 s | 16.8 s | 15.7 s | 7.9 s | 22.2 MB | 98.2 MB |

The case with 200 faces and 12 cells needed 111 iterations with v2606 and 112 with v2612. The case with 1,000 faces needed 107 iterations. It thus has two written results (100 and 107), and the other cases with 24 cells have one. This is a part of the larger case. For this part, one patch for each CAD face is not expensive: with 1,000 faces, the mesh needed approximately 35 % more time than with one face, in this one run with v2612. The time of a mesh changes from run to run, so this percentage is only approximate.

## Mesh Checks

The pipeline accepts a mesh that `checkMesh` accepts. All meshes on this page pass.

With `-allGeometry -allTopology`, one check fails for the default mesh: **"Concave cells (using face planes)"** with 236 of 23,124 cells. All other checks pass. With one cell size, and thus without a change of the refinement level, no check fails. One look at the cell set with v2512 gave the reason: 228 of the 236 cells have 9 or more faces, and no other cell of the mesh has so many. These are large cells beside smaller cells. Such a side has 4 small faces, and they are not exactly in one plane.

**This is not important for a laminar flow.** The solver does not need convex cells. It uses the face pyramids, the weights, the non-orthogonality (largest value 49°), and the skewness (largest value 2.5), and these checks pass (values of the look with v2512). The values above show the effect of the change of the level: less than 1 %.

## Binary Files

The header of a binary array names the number of bytes that follow it. `TestByteCountOfBinaryConnectivity` reads the cell arrays (lines and polygons) of one section and of one streamline file, and it fails when one of their headers is wrong. It does not read the headers of the points and of the fields. `flow/vtp` checks the header of each array that it reads, and it refuses a wrong one with an error that names the array and the two numbers.

| Version | Header of `connectivity` |
|---|---|
| v2606, v2612 | correct |
| v2512 (outside the window) | 4 times too large |

An earlier rule of `flow/vtp` accepted the v2512 header. It is removed. Thus the tests and the command that read sampled files now fail with v2512, also in a development check with `FLOW_WINDOW=2512`.
