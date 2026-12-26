# A Release for Each API Version, Made by a Tool in Go

The desktop refuses an add-in that needs a newer API, and Oblikovati releases its API often. A user thus needs a build of Flow for the API of their desktop. **Flow has one release for each stable release of `oblikovati.org/api`, with the tag `api-vX.Y.Z`.** A workflow of GitHub Actions makes it, and only after the checks of exactly the commit that it releases.

**The steps are tasks of a program in this repository, `go run ./tools/build <task>`, and the workflow files only call them.** The program uses only the standard library. It starts `go`, `git`, `gh`, and `npx` through one small interface, so its tests start no program and use no network. `make rehearse` does the steps of a release on the computer of a developer and sends nothing.

## Rules

- **One commit goes through all steps.** The jobs get its full ID and not the name of a branch. A commit ID has the length of the object format of the repository. This repository has SHA-256, thus 64 digits.
- **All checks come before the publication:** the local gate, the race detector, the unit tests on macOS and Windows, and the solver tests on v2606. Nothing of a release is public before that.
- **A release is complete or it does not exist.** All six platforms are necessary. A release that exists is never changed.
- **`main` gets a new API version only after the release.** The bump is a commit on the branch `automation/api-vX.Y.Z`. After the release, `main` moves forward to this commit, never with force.
- **A release that failed does not start again each hour.** The schedule stops when a run of the release failed on the same commit of `main` after the release of the API. A new commit on `main`, a new release of the API, or a person who starts the workflow makes a new attempt. All attempts of all runs count, by the time when they started. An attempt that only waited, or that failed in its first job, does not count, because it did no part of a release.
- **Nothing runs before a person sets the variable `FLOW_RELEASE_ENABLED`.**
- **The catalogue is the last step, and nothing depends on it.** When the server does not answer, the run becomes red, so that a person sees it. The release stays complete and public.
- **Each release has its own version of Flow in the manifest.** The catalogue has one entry for each version. The bump thus takes the next patch number that no release has, and the preflight refuses a version that is not higher than that of each release. The versions come from the manifest at the tag of each release.
- **A release has the workflow files of `main`.** GitHub refuses a release on a commit with other ones, so the preflight refuses it before the long tests.
- **Each bundle has the license texts of all its code:** of Flow, of the API module, and of Go, each in the version that made the library.
- **Two builds of one commit are equal** when the tools are equal: fixed times and order in the bundle, and no path or build ID in the library. A person can thus check a release against its source.

## Considered Options

- **The logic in the workflow files, as the other add-ins have it:** Rejected. Nobody can test a script in a workflow file without a push, and an error in a release step shows only during a release.
- **A shell script or more targets of the Makefile:** Rejected. The runners for macOS and Windows would need other commands, and such a script has no unit tests.
- **A release for each version of Flow:** Rejected for now. The API decides if a desktop can load Flow. The limit of our choice is that a correction of Flow between two API versions gets no release of its own ([RELEASING.md](../../RELEASING.md#limits)).
- **The bump on `main` before the checks:** Rejected. When the new API breaks Flow, `main` would be broken for each developer.
- **A step of `main` with force, or a merge by the workflow:** Rejected. The workflow must not decide between two different histories.
- **`pull_request_target`, to give a pull request more rights:** Rejected. The repository is public, and each person can open a pull request from a fork. Its code must get no secret and no token that can write.
- **v2612 in the solver workflow:** Not possible now. No official image exists, and an image of our own would be no evidence.

## Consequences

- A release needs the runners of GitHub for Linux (amd64 and arm64), macOS, and Windows.
- The tests on v2612 stay a task for a person before the first release and after each change of a case.
- The boundary tests read the workflow files. They refuse an action without a fixed commit, a `${{ }}` in a script, a stored token, and `pull_request_target`.
- A protection of `main` can refuse the last step. The release is then complete, and a person merges the branch of the bump.
