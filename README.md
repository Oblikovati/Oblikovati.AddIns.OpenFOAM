# Oblikovati Flow

Flow and heat-transfer studies on [Oblikovati](https://github.com/Oblikovati) CAD models. The add-in uses an unmodified OpenFOAM® installation from openfoam.com as its solver.

**Status:** the repository has the engine and the command `flowcase`. There is no connection to the CAD host yet, thus there is no panel and no display in the viewport. The solver tests pass on the two versions of the version window (see [Versions](#versions)).

- [Features and user stories](docs/features/INDEX.md), with the state of each story
- [Architecture decisions](docs/adr/)
- [Roadmap](docs/superpowers/plans/2026-12-24-roadmap.md)
- [Verification: laminar pipe](docs/verification/laminar-pipe.md)
- [Glossary](GLOSSARY.md)

## Design in Short

```text
CAD faces ──► Flow Study ──► Case files ──► OpenFOAM processes
   ▲          (in .opd)      (generated)     native, container
   │                                              │
   └── colors, sections, reported values ◄── monitors, sampled surfaces
```

This is the design of the complete add-in. Today the CAD faces and the study come from two files, and the results are JSON and files in the case folder.

A fatal error in the solver ends a study and not the calling program. An expert can export a normal OpenFOAM case at any time.

## Limits of This Release

- **Laminar, internal, steady** flow of one incompressible fluid. A Reynolds number above 2000 is not laminar. An inlet with a flow rate or a velocity is refused before the run. For a total pressure inlet, the flow is known only after the solve, and the outcome is then Failed. **The check looks at the openings only**: a narrow place inside the part can be turbulent without a message.
- **No host connection.** No tool makes a snapshot from a CAD model yet. The example below uses a pipe from the test code.
- **Linux only is tested.** `runtimes`, `run`, and `sample` are not tested on macOS. **Windows containers are not supported**, and a solve on Windows is not supported.
- Each condition kind and the two domain kinds have a solver test, which passes on v2606 and v2612 (see [Versions](#versions)). The velocity inlet, the slip wall, the moving wall, and the domain kind `fluidBody` have a test only in a straight pipe.
- There is no fluid library: the study gives the density and the viscosity.

## Versions

The version window is **v2606 and v2612** from openfoam.com. On 2026-12-25, all 26 solver tests passed on both ([verification](docs/verification/laminar-pipe.md)). v2606 was the official image. **v2612 was our own build** of the official source tag `OpenFOAM-v2612` in a container, because no official package existed. The tests on v2612 must run again when an official package exists.

`flowcase run` and `flowcase sample` refuse each version outside the window. An exported case is a normal case: you can start it with a different version on your own responsibility.

## What You Need

To build: Go 1.27.

To use `run` and `sample`, one of these, **already installed**. The program downloads and installs nothing.

- An openfoam.com installation: the environment of `WM_PROJECT_DIR`, or a package in `/usr/lib/openfoam/`. More than one rank also needs `mpirun`.
- Docker or Podman with a local image `opencfd/openfoam-run`, `opencfd/openfoam-dev`, or `opencfd/openfoam-default`.

`runtimes`, `check`, and `export` need no OpenFOAM installation.

## Build

```sh
GOWORK=off go build -o build/flowcase ./cmd/flowcase
```

`GOWORK=off` is necessary when a `go.work` file above the repository does not list this module.

## Commands

```text
flowcase runtimes
flowcase check <study.json>
flowcase export <study.json> <snapshot.json> <folder> [-ranks N]
flowcase run <study.json> <snapshot.json> [-ranks N] [-runtime LABEL] [-store FOLDER]
flowcase sample <study.json> [-plane NAME:X,Y,Z:NX,NY,NZ]... [-streamlines NAME:PATCH:COUNT]...
                [-runtime LABEL] [-store FOLDER]
```

Standard output has the result as JSON. Standard error has progress and messages. `flowcase help` gives the usage text. Without `-ranks`, the run uses 1 rank. Without `-runtime`, the engine takes the first installation in the version window.

### Exit Codes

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

## Example

The files [`study.json`](docs/examples/pipe/study.json) and [`snapshot.json`](docs/examples/pipe/snapshot.json) describe water in a pipe with a bore of 10 mm and a length of 100 mm. The inlet has a flow rate of 0.00942 l/min (2 mm/s, Reynolds number 20), and the outlet has 0 Pa. A test makes these files from the pipe of the test code.

### Check and Export

```sh
build/flowcase check docs/examples/pipe/study.json
build/flowcase export docs/examples/pipe/study.json docs/examples/pipe/snapshot.json build/pipe-case -ranks 4
```

`check` prints `{"findings":[]}`. `export` needs a new or empty folder. To run the exported case, load the OpenFOAM environment and type:

```sh
cd build/pipe-case && sh Allrun
```

The folder also has `README.txt` (units and the pressure rule) and `patches.txt` (patch ID, area, and face key).

### Run and Sample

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

The report also lists the faces that are not in the fluid (`dryPatches`: the outer face and the two end faces).

The samples take `X,Y,Z` and the normal in m. `PATCH` is an opening, such as `L0001`. A plane must be one cell or more away from an opening that is parallel to it. The study file must be the same as at the last run.

## The Two Input Files

**`study.json`** is the flow study. The reader refuses unknown fields.

| Field | Content |
|---|---|
| `format`, `id`, `name` | `format` is 1. The `id` has ASCII letters, digits, `-`, and `_`; it names the case folder |
| `domain` | `internal` (the fluid is in the holes of the solid) or `fluidBody` (the solid is the fluid) |
| `fluid` | `name`, `densityKgM3`, `kinematicViscosityM2S` |
| `faces` | patch ID (`F0001`) and face key for each CAD face |
| `openings` | patch ID (`L0001`), face key, and `loop`. Loop 1 and higher are the holes in the face, the largest first. With the domain `internal`, loop 0 is the outline of the face, for example one end of the wall of a bore. With `fluidBody`, loop 0 is the face itself. The optional `witness` has the area center `centerM` and the area `areaM2` of the hole, and the number of `holes` in the face, at the time of the selection |
| `conditions` | `id`, `kind`, `patch`, `value` with `unit`, `direction` |
| `mesh` | `cellsAcrossOpening`, `surfaceLevel`, `layers`, `layerGrowth`, `maxCells` |
| `stop` | `maxIterations`, `stableWindow`, `residualTarget`, `stableTolerance` |
| `nextFace`, `nextLid` | numbers of the last patch IDs that were given |

| Condition `kind` | Units |
|---|---|
| `flowRateInlet` | `m3/s`, `m3/h`, `l/s`, `l/min` |
| `velocityInlet`, `movingWall` (with `direction`) | `m/s`, `mm/s`, `km/h` |
| `totalPressureInlet`, `pressureOutlet` | `Pa`, `kPa`, `bar`, `psi` |
| `slipWall` | no value |

A face without a condition is a wall without slip. The value of a `flowRateInlet` and of a `velocityInlet` must be above 0. A pressure can be below 0. Fluid must enter through each inlet and leave through each `pressureOutlet`: a result with the opposite direction is Failed with `flow.reversed`. A `movingWall` with a speed below 0 moves against its `direction`. The `direction` must be in the face, for example the axis of a bore. `check` has no snapshot and cannot see this; `export` and `run` refuse a different direction.

The number of a hole comes from the sizes of all holes in the face, so a change of the part can give it to a different hole. When an opening has a `witness`, `export` and `run` compare it with the snapshot. They refuse the study with `opening.loopChanged` when the hole with this number is not there, or is not clearly the nearest one to the witness. When the face has a different number of holes than the witness, the hole must also have almost the same place and size: the limit is 10 % of the square root of its area. If a face had and has one hole, this hole can move and grow. It is refused when the outline of the face is clearly nearer to the witness, or has almost its place and size and the hole has not. This finds most cases in which the two ends of a cylinder side changed their numbers. The same rules are for an opening at the outline. An opening that is a complete face always passes.

This check has limits. A wrong hole can pass after these changes. Examine the opening, or select it again:

- A hole is removed and a different one is added.
- A cylinder side turns, or its selected end becomes larger while the side is short or wide.

The correct hole can also be refused. Select the opening again. For a face with one hole this can occur when the hole moves far along a narrow face, when a cylinder side moves far along its axis or becomes more than two times as long, or when the outline gets the size that the hole had, for example in a thin ring.

**`snapshot.json`** has the facets of one body: `format` 1, `unit` `m`, `bodyKey`, and for each face its `key`, `vertices`, and `triangles`. Seen from outside the body, the corners of a triangle are counterclockwise. A cylinder or a cone can also have an `axis` with an `origin` in m and a `direction`. The check of a `movingWall` then uses the axis and not the facets.

## The Case Store

`run` keeps one folder for each study ID. **A new run of the same ID replaces the folder.** The folder has the case, the logs, `postProcessing/`, and `flowReport.json`. The report has the member `format`, at present 1. `sample` refuses a report with a different format: run the study again. In each stage, `source` is `null` or has the `kind` (`condition`, `patch`, or `field`) and the `id` of the part of the study that is the cause. In each stage, `reason` has only sentences of Flow, and `detail` has the text of the program, of its log, or of the system, which can have paths of this computer. A lock file `<study ID>.lock` beside it keeps a second run out.

- **Two documents with the same study ID share one case folder**, and the run of the second document replaces the results of the first. Give each study its own `id`, also after you copy a study file, or use a different folder with `-store`.
- **After a crash of `flowcase`, or after a kill, the solver continues** and uses the processor. The next `run` or `sample` of the same study in the same store ends it before it starts. Without this next command, it runs until its own end.

| System | Default folder |
|---|---|
| Linux and other Unix | `$XDG_DATA_HOME/oblikovati-flow/cases` if the variable has an absolute path, else `~/.local/share/oblikovati-flow/cases` |
| macOS | `~/.oblikovati/flow/cases` |
| Windows | `%LOCALAPPDATA%\oblikovati-flow\cases` |

The path of the case folder must have only ASCII letters, digits, and `/._-` (on Windows also the drive and `\`). A home folder with a space or a letter such as `é` is refused: use `-store`.

## Pressures

The result files have the kinematic pressure in m²/s², relative to a reference pressure: the first pressure outlet, else the first total pressure inlet. The pressure in Pa is the reference pressure plus density × p. The JSON results of `flowcase` are in Pa and include the reference pressure.

## Development

`make gate` runs all local checks, and it needs Go, `golangci-lint`, Python 3, and `npx`. See [AGENTS.md](AGENTS.md).

## License and Trademark

GPL-3.0-or-later. See [LICENSE](LICENSE).

OPENFOAM® is a registered trademark of OpenCFD Limited, producer and distributor of the OpenFOAM software via [www.openfoam.com](https://www.openfoam.com/). This offering is not approved or endorsed by OpenCFD Limited.
