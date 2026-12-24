# AGENTS.md — Oblikovati Flow

Communicate with the user in **ASD-STE100 Simplified Technical English** at all times.

## Architectural Invariants

- **OpenFOAM is a separate program.** Start unmodified OpenFOAM programs as processes and exchange files. Link no OpenFOAM library, and compile no C++ (ADR-0001).
- **The study is the source.** The case is a deterministic output. Never read a case back into a study (ADR-0004).
- **One region for each CAD face.** Use face keys and patch IDs. Never match a face by position or normal (ADR-0006).
- **Evidence gives the outcome.** An exit code of 0 proves nothing. Each number carries its outcome (ADR-0009).
- **The host thread is free.** Host exports return at once. Do host calls, file work, and process work on workers in a wait group.
- **Only `oblikovati.org/api` and the standard library.** Use `api/client` for each host call. A missing host function starts in `../Oblikovati.API`.
- **No text from outside becomes a program.** Start programs with an argument list from the permitted list. Refuse dynamic dictionary code (ADR-0005).
- **License:** GPL-3.0-or-later. Do not copy code from the GPL-2.0-only Elmer and CalculiX add-ins without the permission of the owner (ADR-0002).
- **Name:** the product is **Oblikovati Flow**. Do not use the OpenFOAM mark as the product name.

## Implementation Loop

1. **Ground.** Read `GLOSSARY.md`, the feature, its ADRs, and the related OpenFOAM source in `reference/OpenFOAM/` (local, not in git).
   - **Gate:** names agree with the glossary, and each dictionary entry exists in the source of all versions in the window.
2. **Build the pure Go part** with tests first.
   - **Gate:** `make test` and `make lint` pass, coverage is above 80 %, and duplication is below 3 %.
3. **Prove it with OpenFOAM.** Add or extend a case in `solvertest/`.
   - **Gate:** `make test-solvers` passes on all versions in the window. Do not change a limit to make a test pass.
4. **Connect the host** (from plan 2) and drive the workflow with `Oblikovati.AddIns.MCPBridge`.
   - **Gate:** the live test passes, and the screenshots show no defect.

## Context Pointers

- **Names of types, packages, and fields** → [`GLOSSARY.md`](GLOSSARY.md)
- **Stories and acceptance criteria** → [`docs/features/INDEX.md`](docs/features/INDEX.md)
- **Decisions** → [`docs/adr/`](docs/adr/)
- **Order of the work** → [`docs/superpowers/plans/2026-12-24-roadmap.md`](docs/superpowers/plans/2026-12-24-roadmap.md)
- **Current plan** → [`docs/superpowers/plans/2026-12-24-internal-laminar-flow.md`](docs/superpowers/plans/2026-12-24-internal-laminar-flow.md)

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
