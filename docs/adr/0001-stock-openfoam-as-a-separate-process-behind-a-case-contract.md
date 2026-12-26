# Stock OpenFOAM as a Separate Process behind a Case Contract

OpenFOAM is a C++ framework with global state, its own build system (`wmake`), a different ABI in each release, and a design in which a fatal error calls `exit` or `abort`. The host loads an add-in into its own process, so a linked solver could end the CAD session. We therefore run **unmodified OpenFOAM programs as separate processes**. The add-in and OpenFOAM share only a **contract of files**: generated dictionaries and surfaces go in, and fields, monitor files, sampled surfaces, and one stop file come out. The add-in is pure Go. This gives the user a normal case that also runs without Oblikovati, and it lets the user update OpenFOAM without a new add-in.

## Considered Options

- **Link `libOpenFOAM` through cgo:** Rejected. One fatal error stops the host, MPI wants to own the process, two studies cannot share the global state, and each OpenFOAM version needs its own add-in binary.
- **Vendor or fork OpenFOAM in this repository:** Rejected. The source is 247 MB, a build is long, the add-in catalogue accepts about 64 MiB, and a fork must follow two upstream releases in each year.
- **A small C++ server program that links OpenFOAM and speaks a socket protocol:** Rejected for now. It isolates a crash, but it needs one binary for each version and platform. Stock function objects already give the necessary live values (ADR-0007).
- **Port solvers to Go, as OpenVSP does for its methods:** Rejected. Users trust OpenFOAM because of its verification. A port loses this and has no end.

## Consequences

- The boundary is a public, documented format. We test it with golden files and with real programs, for each version in the window (ADR-0003).
- Start of a process and file transfer cost time. The spike measured 1.2 s for a new section plane with four ranks, which is acceptable for a sample on request and not for a drag. The preview during a drag is therefore geometry only.
- `reference/OpenFOAM/` is a local, git-ignored clone. It is a specification and a test oracle and is never compiled into the add-in.
- A C++ function object is the only permitted extension on the OpenFOAM side. It needs a new ADR with a measurement that proves the need.
