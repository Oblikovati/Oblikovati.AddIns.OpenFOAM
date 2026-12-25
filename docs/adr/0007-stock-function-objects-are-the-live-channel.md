# Stock Function Objects Are the Live Channel

A good user interface needs residuals, forces, and surfaces during the run, and it must be able to stop the solver without a loss of data. OpenFOAM already has **function objects** for this. The generator adds `solverInfo`, `surfaceFieldValue`, `forces`, `surfaces`, and `abort` to each case. `yPlus` comes with the turbulence models, because a laminar case has no use for it. The add-in reads their files in `postProcessing/` and writes one stop file. The spike read all of these during a parallel run, and the stop file ended the solver with written fields in 0.4 s.

## Considered Options

- **Read the numbers from the solver log:** Rejected as the main path. The log is text for persons and changes between solvers. We use it only for fatal messages and progress.
- **Own C++ function object with a socket:** Rejected for now. It needs a build for each version and cannot be built on MinGW (ADR-0001).
- **ParaView Catalyst or ADIOS:** Rejected. They are large extra modules that a normal installation does not have.

## Consequences

- The channel is the same for a local, a container, and a remote run, because it is only files.
- The add-in polls and does not get events. The period is one second, which is less than the two seconds that feature F07.2 permits, and the reader continues at the last byte.
- A half-written last line is normal. The reader uses only complete lines and complete XML files.
- The stop file is "sticky" in the solver. The add-in removes an old file before each start.
