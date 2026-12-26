# Epic E02: OpenFOAM Runtime Discovery and Setup

**Sources:** OpenFOAM v2612 source (`etc/openfoam`, `META-INFO/api-info`), OpenFOAM download pages, spike on v2512.

---

## F02.1 — Find a Runtime (M1)

### User Stories

- **US-02.01:** As a CFD user, I want the add-in to find the OpenFOAM that I already have, so that I do not install it again.
- **US-02.02:** As a CFD user with more than one version, I want to select which one a study uses, so that old studies stay repeatable.

### Functional Requirements and Acceptance Criteria

- Search order: user setting, `WM_PROJECT_DIR`, package folders, then a local container image. The list shows label, version, and kind for each runtime.
- The version comes from `META-INFO/api-info`. The add-in does not use `-version` options, because the programs refuse them.
- The search starts no container download and changes no file.
- The study stores the version that it ran with. Results show it.

---

## F02.2 — Set Up a Runtime (M1 for container and guided install, M6 for WSL and Windows)

### User Stories

- **US-02.03:** As a designer who does not have OpenFOAM, I want one page that offers the methods that work on my computer, so that I can run a study without the knowledge of an administrator.

### Functional Requirements and Acceptance Criteria

- The page shows, for each method: download size when the source gives it, license, and what changes on the computer. No download starts without a click that confirms these facts.
- An administrator command is shown for the user to run. The add-in never asks for a password.
- After setup, a self-test meshes and solves a small case and shows the evidence. A runtime is **Ready** only after this test.
- Without a runtime, study setup, readiness checks, and case export stay available.

---

## F02.3 — Version Window (M1)

### User Stories

- **US-02.04:** As a CFD user, I want a clear message when my version is not supported, so that I do not get wrong results from a small dictionary difference.

### Functional Requirements and Acceptance Criteria

- The window contains the current and the previous openfoam.com release. The first window is v2606 and v2612.
- A version outside the window is refused before a case is written. The message names the version found and the versions supported. An expert setting can permit it, and results then show **Unsupported version**.
- An installation from openfoam.org is refused by name, because its dictionaries are different.

---

## F02.4 — Remote Runtime (M6)

### User Stories

- **US-02.05:** As an engineer, I want to run a large study on a workstation or a cluster and close my laptop, so that the computer that I model on stays free.

### Functional Requirements and Acceptance Criteria

- The transport is the SSH client of the user, with the keys and settings of the user. The add-in stores no password and no key.
- A remote run survives a disconnect. After a reconnect, the add-in finds the run and its monitors.
- Only sampled surfaces and monitors are downloaded automatically. Complete fields need a request.
