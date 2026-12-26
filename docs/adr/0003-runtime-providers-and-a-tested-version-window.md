# Runtime Providers and a Tested Version Window

OpenFOAM has native packages for some Linux distributions, a container image, a MinGW build for Windows without a compiler, and no native macOS package. No single method works on all desktops, and the package cannot be in our bundle (ADR-0001). We define one Go interface, **`Runtime`**, that changes a program request into a process description. Providers are native Linux, container (Docker or Podman), WSL, Windows MinGW, and SSH. Each provider reads the version from `META-INFO/api-info`, and the add-in accepts only a **version window**: the current and the previous openfoam.com release, first v2606 and v2612. All providers must pass one common self-test that meshes and solves a small case.

## Considered Options

- **Container only:** One environment for all, but it forces a container engine on users who already have a native installation.
- **Native only:** The best start time, but macOS has no package and Windows has limits.
- **Accept each version:** Rejected. Dictionary entries and defaults change between releases, and the result can be wrong without an error.
- **Support openfoam.org also:** Rejected. It is a different line with different solver names and dictionaries. It would double the test matrix.

## Consequences

- Differences between versions are in one capability table and not in `if` statements in the generators.
- Windows MinGW cannot compile, so dynamic code is not available there. The add-in never needs it (ADR-0005).
- A container runs as the user (`--user uid:gid`), mounts only the case folder, and has no network. The spike proved user ownership and four MPI ranks on v2512. Runs on v2606 and v2612 are the first gate of the plan.
- A new upstream release needs one change of the window, the complete solver tests, and a release of the add-in. Upstream releases come in June and December.
