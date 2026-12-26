# Oblikovati Flow

Flow studies on [Oblikovati](https://github.com/Oblikovati) CAD models. The add-in uses an unmodified OpenFOAM® installation from openfoam.com as its solver.

You open a part, select where a fluid enters and leaves, and press **Solve**. Flow gives the pressure drop, says if you can trust it, and shows pressure, velocity, and wall shear stress on walls, sections, and streamlines, together with probes, forces, mesh quality, and leak paths.

**Status:** the add-in works in the desktop for laminar, steady flow through one part. Turbulent flow and heat transfer are planned. The desktop must have API 0.172 or later, and on 2026-12-26 no published desktop has it ([what you need](#what-you-need)). The repository also has `flowcase`, a command that solves a study without the desktop.

- [Install the add-in](#install-the-add-in) and [solve your first study](#your-first-study)
- [Features and user stories](docs/features/INDEX.md), with the state of each story
- [Architecture decisions](docs/adr/)
- [Roadmap](docs/superpowers/plans/2026-12-24-roadmap.md)
- Verification: [laminar pipe](docs/verification/laminar-pipe.md) and [workbench in the desktop](docs/verification/workbench.md)
- [Glossary](GLOSSARY.md)

## Design in Short

```text
CAD faces ──► Flow Study ──► Case files ──► OpenFOAM processes
   ▲          (in .opd)      (generated)     native, container
   │                                              │
   └── pressure colors, reported values ◄── monitors, sampled surfaces
```

In the desktop, the CAD faces come from the open part, and the study is in the document. `flowcase` takes the faces and the study from two files. Both use the same engine.

A fatal error in the solver ends a study and not the desktop. The case of each run is a normal OpenFOAM case in the [case store](#the-case-store).

## What You Need

- **The desktop with API 0.172 or later.** A desktop with an older API refuses the add-in and writes the reason on its standard error. On 2026-12-26, no published build of the desktop has API 0.172. The open pull request Oblikovati #4444 brings it into the main branch of the desktop. The [host prerequisites](docs/features/12-host-integration-and-verification.md#f123--host-prerequisites) give the state of each branch.
- **OpenFOAM v2606 or v2612** from openfoam.com, **already installed**. Flow downloads and installs nothing. One of these is sufficient:
  - An openfoam.com installation: the environment of `WM_PROJECT_DIR`, or a package in `/usr/lib/openfoam/`. More than one rank also needs `mpirun`.
  - Docker or Podman with a local image `opencfd/openfoam-run`, `opencfd/openfoam-dev`, or `opencfd/openfoam-default`.
- **To build the add-in:** Go 1.27, `make`, and a C compiler. There is no package to download yet; [RELEASING.md](RELEASING.md) tells how releases will be made. The first build needs the network for the module `oblikovati.org/api`.

You can prepare a study without OpenFOAM, but you cannot solve it.

## Install the Add-In

The desktop loads the add-ins from the folder `addins` beside its program. When the variable `OBK_ADDINS_DIR` has a folder, the desktop uses that folder and not `addins`. Give the same folder to `make install`:

```sh
make install ADDINS_DIR=<folder of the desktop program>/addins
```

This command builds the library and copies `oblikovati-flow.so`, `manifest.json`, and `icon.svg` into the folder. Then start the desktop again. A start with the add-in opens no window and no panel: the only sign is a new row in the menu of a part.

## Your First Study

This study gives the pressure drop of water in a pipe.

1. **Make the part:** a pipe with an outer diameter of 16 mm, a bore of 10 mm, and a length of 100 mm.
2. **Open Flow.** Right-click the part, which is the top row of the **Model** browser, and select **Open Flow workbench**. The tree **Flow** comes at the left and the inspector at the right. The ribbon has no entry for Flow, because the desktop does not draw the commands of an add-in there ([ADR-0014](docs/adr/0014-enter-the-workbench-from-the-menu-of-the-part.md)).
3. **Make a study.** Right-click **Flow** in the tree and select **New study**. A badge in the tree tells how many entries are missing.
4. **Select the fluid.** In the section **Fluid** of the inspector, select **Water**. It has a temperature of 20 °C.
5. **Add the inlet.** Click **Add inlet**, and click the flat ring at one end of the pipe. Flow closes the opening in this face with a lid and shows an arrow. In the panel, select **Inlet, volume flow**, give the value 0.00942 with the unit l/min, and click **OK**. The decimal sign is a point.
6. **Add the outlet.** Click **Add outlet**, click the ring at the other end, keep the pressure of 0 Pa, and click **OK**.
7. **Solve.** Click **Solve** at the top of the inspector. The panel **Flow run** at the bottom shows the residuals and the log. You can continue to model. When an entry is missing, **Solve** starts nothing and goes to this entry.
8. **Read the result.** The inspector shows **Complete** and a pressure drop of approximately 0.069 Pa. Click any row of the table to read its definition. The view shows the pressure on the wall of the bore, with a legend. You can switch the quantity to **Velocity** or **Wall shear stress**, add sections, streamlines, probes, and force groups, or inspect the mesh. **Hide results** removes the colors.
9. **Save the part.** The study and its reported values are in the document. Click **Finish Flow** to leave the workbench.

### What the Words Mean

| Word | Meaning |
|---|---|
| Complete | The run came to its end, and its values are stable |
| Not converged | The run came to its end, but its values are not reliable. The inspector tells the reason |
| Diverged | The numbers of the solver grew without a limit. Do not use the values |
| Stopped | You stopped the run, or you closed the desktop or deactivated the add-in during it. Its values are not final |
| Failed | The run gave no usable result. The inspector tells the reason |
| Stale | The study or the part changed after the run. Solve again |
| Checking | Flow compares the present part with the part of the run. Wait for the end of this check |
| Not checked | Flow could not read the part, so it does not know if the result is for the present part. Do not rely on the values |

- **A closed panel** comes back when you select **Open Flow workbench** again.
- **One run at a time.** More runs wait in a queue that you can reorder (**Move up**, **Move down**, **Remove from queue**).
- **Continue without re-meshing:** after **Stop** or **Not converged**, you can adjust **Iterations** or **Velocity relaxation** and click **Continue** when the mesh did not change.
- **More than one OpenFOAM installation:** the section **Solve** of the inspector has a list. Flow does not keep the choice after the desktop closes.

## Limits of This Release

### Physics

- **Laminar, internal, steady** flow of one incompressible fluid. A Reynolds number above 2000 is not laminar. An inlet with a flow rate or a velocity is refused before the run. For a total pressure inlet, the flow is known only after the solve, and the outcome is then Failed. **The check looks at the openings only**: a narrow place inside the part can be turbulent without a message.
- Each condition kind (including mass flow inlet, outflow rate outlets, and slip, moving, and rotating walls), all six valid inlet-outlet pairs, and the two domain kinds have solver tests, which pass on v2606 and v2612 (see [Versions](#versions)). The velocity inlet, the slip wall, the moving wall, the rotating wall, and the domain kind `fluidBody` have a test only in a straight pipe.
- The fluid library has water, air, and one typical oil (ISO VG 46). For a different fluid, select **Own values** and give the density and the viscosity.

### Workbench

- **One part.** Flow does not work on an assembly.
- **No ParaView launch or case export in the workbench yet.** Use `flowcase export` to export a case, or open the case folder in the [case store](#the-case-store).
- **An opening can be inside the part.** Where a narrow channel goes into a wider chamber, Flow also offers the rim between them as an opening. When you select it, the run has the flow up to this rim only, and it can still be Complete. Flow checks whether the space in front of the lid is laterally enclosed by solid walls ([ADR-0020](docs/adr/0020-outermost-rim-opening-rule.md)). Exterior openings on the inner side of an L or U-channel get no warning. Enclosed internal rims (such as a stepped bore or deep counterbore) get a warning in the panel of the new opening, in the tree, in the inspector, and at the result: "The space in front of this opening is within the outer limits of the part". The warning does not stop a run, and a step less deep than approximately 1/8 of the diameter gives no warning.
- An opening needs one CAD face that has its complete rim: the face around it, or the wall in it. When both have two or more parts, Flow cannot close the opening.
- **An exchanged hole can pass without a message.** When you remove the selected hole and add a different one, and the number of holes in the face stays equal, Flow can use the wrong hole. Examine the lids after such a change. The section [The Two Input Files](#the-two-input-files) has all rules of this check.
- **Wait a moment before you save.** Flow puts a typed value into the document 0.4 s after the last key. A save before that does not have the last value. When you also close the document in this time, the value is lost without a message.
- **After a crash of the desktop, the solver continues** and uses the processor, and the window does not show this. It runs until its own end, or until the next **Solve** of the same study. A normal close of the desktop ends the solver.
- **Two copies of one document file have the same study IDs**, and thus share one case folder. The run of one replaces the result files of the other. **When you delete the study in one copy, the result files of the other are also gone.** Its reported values stay in its document. A study that you copy in the workbench gets its own ID.

### Systems

- **Only Linux is tested**, for the desktop and for `flowcase`. **Windows containers are not supported**, and a solve on Windows is not supported.
- In the browser, a solve is refused with "A solve needs the desktop". The browser build was not tested in a browser.

## Versions

The version window is **v2606 and v2612** from openfoam.com. On 2026-12-26, all 37 top-level solver tests (45 including subtests, [laminar pipe](docs/verification/laminar-pipe.md)) and all 48 live tests ([workbench](docs/verification/workbench.md)) passed on both. v2606 was the official image. **v2612 was our own build** of the official source tag `OpenFOAM-v2612` in a container, because no official package existed. The tests on v2612 must run again when an official package exists.

The workbench, `flowcase run`, and `flowcase sample` refuse each version outside the window. An exported case is a normal case: you can start it with a different version on your own responsibility.

## The Command flowcase

`flowcase` solves a study from two files. No tool makes these files from a CAD model yet. `runtimes`, `check`, and `export` need no OpenFOAM installation.

### Build the Command

```sh
GOWORK=off go build -o build/flowcase ./cmd/flowcase
```

`GOWORK=off` is necessary when a `go.work` file above the repository does not list this module.

### Commands

```text
flowcase runtimes
flowcase check <study.json>
flowcase export <study.json> <snapshot.json> <folder> [-ranks N]
flowcase run <study.json> <snapshot.json> [-ranks N] [-runtime LABEL] [-store FOLDER]
flowcase sample <study.json> [-plane NAME:X,Y,Z:NX,NY,NZ[:SIZE]]... [-streamlines NAME:PATCH:COUNT]...
                [-force NAME[:PATCH,PATCH,...]]... [-runtime LABEL] [-store FOLDER]
```

Standard output has the result as JSON. Standard error has progress and messages. `flowcase help` gives the usage text. Without `-ranks`, the run uses 1 rank. Without `-runtime`, the engine takes the first installation in the version window.

#### Exit Codes

| Code | Meaning |
|---:|---|
| 0 | Complete. For `check`: no finding |
| 2 | Wrong usage, a file that cannot be used, a study that is not ready, or no usable runtime |
| 3 | Not converged |
| 4 | Diverged |
| 5 | Stopped |
| 6 | Failed |

`sample` gives the code of the last run. With 3 or 5, the samples exist and the JSON has them, but they are not a final result. When `sample` itself is stopped or fails, the JSON has `error` and no samples.

Ctrl+C or SIGTERM stops a run. For the solver, the engine writes the stop file, then sends the end signal, then kills the program. The solver writes its fields if it ends in time. All other programs, for example the mesher, get no stop file: the engine sends the end signal and then kills them.

### Example

The files [`study.json`](docs/examples/pipe/study.json) and [`snapshot.json`](docs/examples/pipe/snapshot.json) describe water in a pipe with a bore of 10 mm and a length of 100 mm. The inlet has a flow rate of 0.00942 l/min (2 mm/s, Reynolds number 20), and the outlet has 0 Pa. A test makes these files from the pipe of the test code.

#### Check and Export

```sh
build/flowcase check docs/examples/pipe/study.json
build/flowcase export docs/examples/pipe/study.json docs/examples/pipe/snapshot.json build/pipe-case -ranks 4
```

`check` prints `{"findings":[]}`. `export` needs a new or empty folder. To run the exported case, load the OpenFOAM environment and type:

```sh
cd build/pipe-case && sh Allrun
```

The folder also has `README.txt` (units and the pressure rule) and `patches.txt` (patch ID, area, and face key).

#### Run and Sample

```sh
build/flowcase runtimes
build/flowcase run docs/examples/pipe/study.json docs/examples/pipe/snapshot.json -ranks 4 -store build/store
build/flowcase sample docs/examples/pipe/study.json -plane mid:0.05,0,0:1,0,0 -streamlines jet:L0001:40 -store build/store
```

`flowcase` takes the first installation in the version window; `-runtime LABEL` selects one. The two `run` and `sample` commands above gave the same values with v2606 (official image) and with v2612 (our own build):

| Value | Result |
|---|---|
| Outcome | Complete, 110 iterations, 23,124 cells |
| `pressureDrop`, inlet to outlet | 0.06905 Pa |
| Section at x = 50 mm: area | 7.780e-5 m² |
| Section at x = 50 mm: mean pressure | 0.03226 Pa |
| Section at x = 50 mm: largest speed | 3.994 mm/s |
| Longest streamline | 99.7 mm |

The report also has the number of processes of the solver (`ranks`, 0 when the run ended before the mesh was complete), and it lists the faces that are not in the fluid (`dryPatches`: the outer face and the two end faces).

The samples take `X,Y,Z` and the normal in m. `PATCH` is an opening, such as `L0001`. A plane must be one cell or more away from an opening that is parallel to it. The study file must be the same as at the last run.

## The Two Input Files

**`study.json`** is the flow study. The reader refuses unknown fields.

| Field | Content |
|---|---|
| `format`, `id`, `name` | `format` is 1. The `id` has ASCII letters, digits, `-`, and `_`; it names the case folder |
| `domain` | `internal` (the fluid is in the holes of the solid) or `fluidBody` (the solid is the fluid), with optional `insidePointM` (`[x, y, z]` in m) |
| `fluid` | `name`, `densityKgM3`, `kinematicViscosityM2S` |
| `faces` | patch ID (`F0001`) and face key for each CAD face |
| `openings` | patch ID (`L0001`), face key, and `loop`. Loop 1 and higher are the holes in the face, the largest first. With the domain `internal`, loop 0 is the outline of the face, for example one end of the wall of a bore. With `fluidBody`, loop 0 is the face itself. The optional `witness` has the area center `centerM` and the area `areaM2` of the hole, and the number of `holes` in the face, at the time of the selection |
| `conditions` | `id`, `kind`, `patch`, `value` with `unit`, `direction`, optional `origin` (for `rotatingWall`) |
| `mesh` | `cellsAcrossOpening`, `surfaceLevel`, `layers`, `layerGrowth`, `maxCells`, optional `localSizes` (`id`, `name`, `patches`, `level`) |
| `stop` | `maxIterations`, `stableWindow`, `residualTarget`, `stableTolerance`, optional `velocityRelaxation` |
| `nextFace`, `nextLid` | numbers of the last patch IDs that were given |

| Condition `kind` | Units |
|---|---|
| `flowRateInlet`, `flowRateOutlet` | `m3/s`, `m3/h`, `l/s`, `l/min` |
| `massFlowInlet`, `massFlowOutlet` | `kg/s`, `g/s`, `kg/h` |
| `velocityInlet`, `movingWall` (with `direction`) | `m/s`, `mm/s`, `km/h` |
| `rotatingWall` (with `origin` and `direction`) | `rad/s`, `rpm`, `deg/s` |
| `totalPressureInlet`, `pressureOutlet` | `Pa`, `kPa`, `bar`, `psi` |
| `slipWall` | no value |

A face without a condition is a wall without slip. The value of a `flowRateInlet` and of a `velocityInlet` must be above 0. A pressure can be below 0. Fluid must enter through each inlet and leave through each `pressureOutlet`: a result with the opposite direction is Failed with `flow.reversed`. A `movingWall` with a speed below 0 moves against its `direction`. The `direction` must be in the face, for example the axis of a bore. `check` has no snapshot and cannot see this; `export` and `run` refuse a different direction.

The number of a hole comes from the sizes of all holes in the face, so a change of the part can give it to a different hole. When an opening has a `witness`, `export` and `run` compare it with the snapshot. They refuse the study with `opening.loopChanged` when the hole with this number is not there, or is not clearly the nearest one to the witness. When the face has a different number of holes than the witness, the hole must also have almost the same place and size: the limit is 10 % of the square root of its area. If a face had and has one hole, this hole can move and grow. It is refused when the outline of the face is clearly nearer to the witness, or has almost its place and size and the hole has not. This finds most cases in which the two ends of a cylinder side changed their numbers. The same rules are for an opening at the outline. An opening that is a complete face always passes.

This check has limits. A wrong hole can pass after these changes. Examine the opening, or select it again:

- A hole is removed and a different one is added, and the face has the same number of holes as before.
- A cylinder side turns, or its selected end becomes larger while the side is short or wide.

The correct hole can also be refused. Select the opening again. For a face with one hole this can occur when the hole moves far along a narrow face, when a cylinder side moves far along its axis or becomes more than two times as long, or when the outline gets the size that the hole had, for example in a thin ring.

**`snapshot.json`** has the facets of one body: `format` 1, `unit` `m`, `bodyKey`, and for each face its `key`, `vertices`, and `triangles`. Seen from outside the body, the corners of a triangle are counterclockwise. A cylinder or a cone can also have an `axis` with an `origin` in m and a `direction`. The check of a `movingWall` then uses the axis and not the facets.

## The Case Store

The workbench and `flowcase` use the same case store. Each run keeps one folder for each study ID. **A new run of the same ID replaces the folder.** The folder has the case, the logs, `postProcessing/`, and `flowReport.json`. The report has the member `format`, at present 1. `sample` refuses a report with a different format: run the study again. In each stage, `source` is `null` or has the `kind` (`condition`, `patch`, or `field`) and the `id` of the part of the study that is the cause. In each stage, `reason` has only sentences of Flow, and `detail` has the text of the program, of its log, or of the system, which can have paths of this computer. A lock file `<study ID>.lock` beside it keeps a second run out.

- **Two documents with the same study ID share one case folder**, and the run of the second document replaces the results of the first. For `flowcase`, give each study its own `id`, also after you copy a study file, or use a different folder with `-store`.
- **After a crash of the desktop or of `flowcase`, or after a kill, the solver continues** and uses the processor. The next **Solve**, `run`, or `sample` of the same study in the same store ends it before it starts. Without this, it runs until its own end.

| System | Default folder |
|---|---|
| Linux and other Unix | `$XDG_DATA_HOME/oblikovati-flow/cases` if the variable has an absolute path, else `~/.local/share/oblikovati-flow/cases` |
| macOS | `~/.oblikovati/flow/cases` |
| Windows | `%LOCALAPPDATA%\oblikovati-flow\cases` |

The path of the case folder must have only ASCII letters, digits, and `/._-` (on Windows also the drive and `\`). A home folder with a space or a letter such as `é` is refused. For `flowcase`, use `-store`. The workbench has no such option: start the desktop with `XDG_DATA_HOME` set to a permitted folder. Podman also uses this variable for its images, so it then does not find an image that you already have.

## Pressures

The result files have the kinematic pressure in m²/s², relative to a reference pressure: the first pressure outlet, else the first total pressure inlet. The pressure in Pa is the reference pressure plus density × p. The JSON results of `flowcase` are in Pa and include the reference pressure. The table and the legend of the workbench include it too, but they use the pressure unit of the study: the unit of its first condition with a pressure. A result keeps the unit of its run until the next run. The table has as many digits as the value in Pa, and it writes a value below 0.001 as, for example, `6.9e-7 bar`.

## Development

`make gate` runs all local checks, and it needs Go, a C compiler, `golangci-lint`, Python 3, Node.js, and `npx`. GitHub runs it for each pull request, with the unit tests on macOS and Windows. On these two systems, use `go run ./tools/build native`, which needs no `make`. See [AGENTS.md](AGENTS.md), and [RELEASING.md](RELEASING.md) for the releases.

## License and Trademark

GPL-3.0-or-later. See [LICENSE](LICENSE).

OPENFOAM® is a registered trademark of OpenCFD Limited, producer and distributor of the OpenFOAM software via [www.openfoam.com](https://www.openfoam.com/). This offering is not approved or endorsed by OpenCFD Limited.
