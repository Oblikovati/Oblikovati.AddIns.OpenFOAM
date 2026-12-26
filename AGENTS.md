# AGENTS.md — Oblikovati Flow

Communicate with the user in **ASD-STE100 Simplified Technical English** at all times.

## Architectural Invariants

- **OpenFOAM is a separate program.** Start unmodified OpenFOAM programs as processes and exchange files. Link no OpenFOAM library, and compile no C++ (ADR-0001).
- **The study is the source.** The case is a deterministic output. Never read a case back into a study (ADR-0004).
- **One region for each CAD face.** Use face keys and patch IDs. Never match a face by position or normal (ADR-0006).
- **Evidence gives the outcome.** An exit code of 0 proves nothing. Each number carries its outcome (ADR-0009).
- **The host thread is free.** Host exports return at once. Do host calls, file work, and process work on workers in a wait group. One exception: `ObkAddInDeactivate` waits for the end of each worker, because the ABI wants it ("stop the add-in and join its goroutines") and a solver must not stay. Give each wait of a worker a limit after the cancel. The sum of the limits is 5 min 20 s for a run in which no program obeys. The comment of `Session.Shutdown` has each limit and the two tests that fail when one of them changes.
- **A panic never leaves Flow.** Start each goroutine through `flow/guard`, and run each function that the host calls in it, also one that only gives a constant (a test in `boundary` finds an export without it). A panic would end the desktop with the unsaved work of the user.
- **Only `oblikovati.org/api` and the standard library.** Use `api/client` for each host call. A missing host function starts in `../Oblikovati.API`.
- **No text from outside becomes a program.** Start programs with an argument list from the permitted list. Refuse dynamic dictionary code (ADR-0005).
- **License:** GPL-3.0-or-later. Do not copy code from the GPL-2.0-only Elmer and CalculiX add-ins without the permission of the owner (ADR-0002).
- **The logic of the build is in `tools/build`.** Workflow files only call its tasks. Give an action a fixed commit, put no `${{ }}` into a script, and use no `pull_request_target` (ADR-0017).
- **Name:** the product is **Oblikovati Flow**. Do not use the OpenFOAM mark as the product name.

## Packages

| Package | Responsibility |
|---|---|
| `flow/foamdict` | syntax tree and writer for OpenFOAM dictionaries |
| `flow/study` | study types, units, JSON envelope, readiness checks |
| `flow/fluids` | the fluid library: density and viscosity at a temperature, with source and temperature range |
| `flow/domain` | facets, loops, lids, the openings at a clicked face, the free space in front of a lid, closed surface, STL, fingerprint, inside and outside points, snapshot file |
| `flow/casegen` | study and surface to case files, source map, export, sample requests |
| `flow/foamrun` | runtimes, version window, process start and stop |
| `flow/foamlog` | fatal blocks, monitors, new lines of a log, mesh tables, convergence |
| `flow/vtp` | reader for sampled surfaces, streamlines, and leak paths |
| `flow/pipeline` | case store, stages, evidence, outcomes, samples |
| `flow/studybook` | all studies of a document: format, codec, random IDs, the summary of the last run, and the values for its freshness |
| `flow/flowtest` | pipe geometry and fake runner for tests |
| `flow/hostlink` | typed calls to the host: documents, bodies, facets, stored studies |
| `flow/hosttest` | fake host in memory that refuses what the live host refuses |
| `flow/guard` | the only start of goroutines in the desktop; a panic is logged and stops only Flow |
| `flow/panels` | the tree, the inspector with the results, the monitor, and the panel for a new opening as pure functions of a view, the edits of a study, the texts and icons |
| `flow/picture` | graphics for the view of the desktop as pure functions, in centimetres: lids and arrows, and the colors of a result with their legend and the triangle budget |
| `flow/session` | mailbox, state of the workbench, studies of the open documents, edits, the check of each result against the part, the queue of the runs and their results, new openings by a pick, marks in the view, the pressure on the walls with its samples, events of the host, start and shutdown |
| the root | library for the desktop (`export.go`, `hostcaller.go`, cgo) and module for the browser (`export_wasm.go`). The logic is in `lifecycle.go` and `browser.go`, which need no cgo |
| `cmd/flowcase` | command line: runtimes, check, export, run, sample |
| `boundary` | tests that the module imports only the standard library and itself, that only the host packages import `oblikovati.org/api`, that each package has only its permitted imports, that each goroutine and each function for the host has a guard, and that the workflow files hold the rules of security |
| `tools/build` | the tasks of the checks and of a release: `go run ./tools/build help` |
| `tools/build/program` | the only start of programs in the build, with an argument list. `programtest` has its fake |
| `tools/build/platform` | the six platforms of a release, and the runner of GitHub for each |
| `tools/build/addin` | builds a library, reads its exports from the file, and makes and checks a bundle with its license texts. `librarytest` makes small libraries for tests |
| `tools/build/quality` | the limit of the duplication |
| `tools/build/release` | the steps of a release: request, bump, preflight, publish, sync, catalogue, rehearsal |
| `solvertest` | tests with real OpenFOAM (build tag `solvers`) |
| `livetest` | harness and tests in the real desktop (build tag `live`): start, part, pictures, real mouse and keys, runs and the pressure on the walls with real OpenFOAM, a crash and a close of the desktop, and the times of large parts and results |

**Dependency direction:** `study → domain → casegen → pipeline → cmd`, and an arrow never points back. A package imports only packages above it in this table, and only those of its row. `TestPackagesImportOnlyWhatIsPermitted` has the same list: change both when a new import is necessary.

| Package | Its imports from this module |
|---|---|
| `foamdict`, `foamlog`, `guard`, `study`, `vtp` | none |
| `domain`, `fluids` | `study` |
| `foamrun` | `guard` |
| `casegen` | `domain`, `foamdict`, `study` |
| `pipeline` | `casegen`, `domain`, `foamlog`, `foamrun`, `guard`, `study`, `vtp` |
| `studybook` | `foamlog`, `foamrun`, `pipeline`, `study` |
| `hostlink` | `domain`, `study` |
| `panels` | `domain`, `fluids`, `foamlog`, `pipeline`, `study`, `studybook` |
| `picture` | `domain`, `panels`, `pipeline`, `studybook`, `vtp` |
| `session` | `casegen`, `domain`, `foamlog`, `foamrun`, `guard`, `hostlink`, `panels`, `picture`, `pipeline`, `study`, `studybook`, `vtp` |
| the root | `foamrun`, `guard`, `pipeline`, `session` |
| `cmd/flowcase` | `casegen`, `domain`, `foamrun`, `pipeline`, `study`, `vtp` |
| `flowtest` | `casegen`, `domain`, `foamrun`, `study` |
| `hosttest` | `domain` |

`panels` and `picture` make texts, controls, and graphics as pure functions, and neither calls the host. Only the root uses `session`. `tools/build` imports no package of the product, and no package of the product imports it. Only test code imports `flowtest` and `hosttest`.

## Make Targets

| Target | Action |
|---|---|
| `make gate` | `spdx`, `lint`, `dup`, `test`, `cover`, `symbols`, `build-wasm`, `cross`, `test-wasm`, `docs-lint`, and `actionlint`. Run it before each commit |
| `make test` | unit tests: no network, no OpenFOAM, no container |
| `make test-race` | unit tests with the race detector |
| `make build` | library for the desktop: `build/oblikovati-flow.so` (`.dll`, `.dylib`) |
| `make symbols` | the same as `make build`, which fails when the library does not export a function of the ABI |
| `go run ./tools/build native` | unit tests and library on macOS and Windows, which have no `make` |
| `make rehearse` | all steps of a release on this computer. It reads from GitHub and sends nothing |
| `make build-wasm` | module for the browser: `build/oblikovati-flow.wasm` |
| `make cross` | compiles `./flow/...` for the browser, and all packages with their tests for Windows and macOS |
| `make test-wasm` | the browser build refuses a solve (needs Node.js) |
| `make install ADDINS_DIR=<folder>` | copies the library, the manifest, and the icon. There is no default folder |
| `make lint` | `golangci-lint` (vet, format, duplication), also for the files of the browser build |
| `make cover` | fails when the coverage of `./flow/...` or of `./tools/...` is below 80 % |
| `make dup` | fails when 3 % or more of the Go lines are duplicated (needs `npx`) |
| `make spdx` | SPDX header of each Go file |
| `make docs-lint` | markdownlint |
| `make actionlint` | checks the workflow files |
| `make test-solvers` | tests that start OpenFOAM |
| `make test-live` | tests in the real desktop |

`make test-solvers` needs `FLOW_RUNTIME="<label>"`, the label of an installation. Without it, the tests fail and print the labels of the computer. `FLOW_WINDOW=<API number>`, for example `2512`, permits a development check with a version outside the window. Such a run is no evidence for the window. The window is v2606 and v2612. The [verification page](docs/verification/laminar-pipe.md) tells which code passed the solver tests on which version. The v2612 runtime was our own build of the official source tag, so run the tests again on v2612 when an official package exists. The sampling tests fail with v2512, because it writes a wrong byte count.

`make test-live` needs `FLOW_DESKTOP=<program>`, the absolute path of the desktop, and `FLOW_RUNTIME="<label>"` for the tests that solve. The desktop must have the API minor version of `go.mod` or a higher one. If it does not, it refuses Flow, and each test that needs Flow fails after 1 minute. With the version of today, the desktop must have API 0.172 or later; [F12.3](docs/features/12-host-integration-and-verification.md#f123--host-prerequisites) tells which branch of the host has it. `make test-live` builds the add-in first. The pictures go to `FLOW_LIVE_OUT=<folder>`, or to `build/live` without it. Look at each picture after a run. The tests run only on Linux. They need `xdotool` and a display of their own, and they do not start one. Use the script of the host and the software Vulkan driver:

```sh
<host>/tools/with-xvfb.sh -- env -u WAYLAND_DISPLAY \
  VK_DRIVER_FILES=/usr/share/vulkan/icd.d/lvp_icd.json VK_ICD_FILENAMES=/usr/share/vulkan/icd.d/lvp_icd.json \
  make test-live FLOW_DESKTOP=<host>/target/release/oblikovati FLOW_RUNTIME="docker 2606 opencfd/openfoam-run:2606"
```

Each live test that needs a desktop starts its own with its own settings, case store, and add-in folder. Use Docker or an installation as the runtime: Podman keeps the images of a user below `XDG_DATA_HOME`, and the harness changes this folder. `make gate` does not run the live tests and the solver tests, but it compiles and lints them.

The linter finds duplicated code, but it gives no percentage. `make dup` gives it for all Go files of the repository, also for the tests. It uses the usual limits of jscpd: 50 tokens and 5 lines. The last measurements are in [F12.2](docs/features/12-host-integration-and-verification.md#f122--verification-m1-and-each-milestone).

The `Makefile` sets `GOWORK=off` and `CGO_ENABLED=0`. Use the same values for `go` commands by hand. Only `build`, `test-race`, and `lint` use `CGO_ENABLED=1`. They need a C compiler, and the target `header` copies the C header from the API module into `include/` (not in git).

## Implementation Loop

1. **Ground.** Read `GLOSSARY.md`, the feature, its ADRs, and the related OpenFOAM source in `reference/OpenFOAM/` (local, not in git).
   - **Gate:** names agree with the glossary, and each dictionary entry exists in the source of all versions in the window.
2. **Build the pure Go part** with tests first.
   - **Gate:** `make test` and `make lint` pass, coverage is above 80 % (`make cover`), and duplication is below 3 % (`make dup`).
3. **Prove it with OpenFOAM.** Add or extend a case in `solvertest/`.
   - **Gate:** `make test-solvers` passes on all versions in the window. Do not change a limit to make a test pass.
4. **Connect the host** and drive the workflow in the desktop. During the work, add or extend a test in `livetest/`. Before a pull request, drive the workflow one time with `Oblikovati.AddIns.MCPBridge`.
   - **Gate:** `make test-live` and the run with MCPBridge pass, and the pictures show no defect.

## Context Pointers

- **Names of types, packages, and fields** → [`GLOSSARY.md`](GLOSSARY.md)
- **Stories and acceptance criteria** → [`docs/features/INDEX.md`](docs/features/INDEX.md)
- **Decisions** → [`docs/adr/`](docs/adr/)
- **Releases** → [`RELEASING.md`](RELEASING.md)
- **Order of the work** → [`docs/superpowers/plans/2026-12-24-roadmap.md`](docs/superpowers/plans/2026-12-24-roadmap.md)
- **Current plan** → [`docs/superpowers/plans/2026-12-26-flow-control.md`](docs/superpowers/plans/2026-12-26-flow-control.md) (plan 2c, in progress). Plan 2b is complete; next is plan 2d (not written yet)
- **State of the host and its gaps** → [F12.3](docs/features/12-host-integration-and-verification.md#f123--host-prerequisites)

## Code style

- Functions: 4-20 lines. Split if longer.
- Files: under 500 lines. Split by responsibility.
- One thing per function, one responsibility per module (SRP).
- Names: specific and unique. Avoid `data`, `handler`, `Manager`.
  Prefer names that return <5 grep hits in the codebase.
- Types: explicit. No `any`, no `Dict`, no untyped functions.
- No code duplication. Extract shared logic into a function/module.
- Early returns over nested ifs. Max 2 levels of indentation.
- Exception messages must include the offending value and expected shape.

## Comments

- Keep your own comments. Don't strip them on refactor — they carry
  intent and provenance.
- Write WHY, not WHAT. Skip `// increment counter` above `i++`.
- Docstrings on public functions: intent + one usage example.
- Reference issue numbers / commit SHAs when a line exists because
  of a specific bug or upstream constraint.

## Tests

- Tests run with a single command: `make test`.
- Every new function gets a test. Bug fixes get a regression test.
- Mock external I/O (API, DB, filesystem) with named fake classes,
  not inline stubs.
- Tests must be F.I.R.S.T: fast, independent, repeatable,
  self-validating, timely.

## Dependencies

- Inject dependencies through constructor/parameter, not global/import.
- Wrap third-party libs behind a thin interface owned by this project.

## Structure

- Follow the framework's, sdk's language's convention.
- Prefer small focused modules over god files.
- Predictable paths: controller/model/view, src/lib/test, etc.

## Formatting

- Use the language default formatter (`cargo fmt`, `golangci-lint`, `prettier`,
  `black`, `rubocop -A`). Don't discuss style beyond that.

## Logging

- Structured JSON when logging for debugging / observability.
- Plain text only for user-facing CLI output.
