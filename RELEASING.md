# Releasing Oblikovati Flow

Flow has one release for each stable release of `oblikovati.org/api`. The tag is `api-vX.Y.Z`. The reasons are in [ADR-0017](docs/adr/0017-a-release-for-each-api-version-from-a-tool-in-go.md).

**No release exists yet, and the workflow is off.** [What is not proved](#what-is-not-proved) gives the parts that nobody has seen on GitHub.

## Before the First Release

1. Merge the workflows into `main`. GitHub starts a schedule only from there.
2. Do a rehearsal on a clean source. It reads from GitHub and sends nothing:

   ```sh
   make rehearse
   ```

   The packages are then in `build/rehearsal/`. With changed files, or with workflow files that `main` does not have, use `go run ./tools/build release rehearse --allow-differences`. The rehearsal shows each difference, and a release refuses it.
3. Run the workflow **Solvers** by hand, and run `make test-solvers` and `make test-live` on v2612 on your computer.
4. Set the repository variable `FLOW_RELEASE_ENABLED` to `true`. The next run starts at 23 minutes after the hour, or when you start the workflow **Release** by hand.

To stop all releases, delete the variable or give it a different value. A run that started before continues.

## Settings

| Name | Kind | Necessary | Use |
|---|---|---|---|
| `FLOW_RELEASE_ENABLED` | variable | yes | The workflow runs only with the value `true` |
| `ADDINS_PUBLISH_TOKEN` | secret | no | The token of the add-in catalogue. Without it, the release is complete, and the last job shows a notice |
| `ADDINS_PUBLISH_URL` | variable | no | A different catalogue. The default is `https://addins.oblikovati.org` |

The workflow uses the token that GitHub makes for each job. It needs no other secret.

## The Steps

| Job | Task of `go run ./tools/build` | What it does |
|---|---|---|
| Request | `release request` | Finds the latest stable release of the API. Stops when Flow has a release for it |
| Bump | `release branch` | Stops when a draft of this release exists. When `go.mod` has an older API: makes one commit with `go.mod`, `go.sum`, and `manifest.json` on the branch `automation/api-vX.Y.Z`. Else it uses the commit of `main` |
| Preflight | `release preflight` | Checks the commit, the API of the request, the manifest, the version of Flow, the files, the tag, and the workflow files before the long tests |
| CI and Solvers | | The checks of a pull request, and the solver tests on v2606 |
| Package | `package <platform>` | Builds each platform on its own system |
| Publish | `release publish` | Checks the packages of all platforms, writes `SHA256SUMS`, and makes the release |
| Sync | `release sync` | Moves `main` forward to the released commit and removes the branch of the bump |
| Catalogue | `release catalogue` | Sends the bundles to the catalogue |

To release for a certain API version, start **Release** by hand and give `api_ref`, for example `v0.172.0`. A version that is older than the one in `go.mod` is refused.

**Look at the run that you started by hand.** Only one release runs at a time, and GitHub keeps only one run that waits. When yours waits for a different run, the next run of the schedule (at minute 23) replaces it, and GitHub shows it as cancelled. Then start it again. GitHub has the setting `queue: max` for this, but `actionlint` 1.7.12, which checks our workflow files, does not know it.

## The Version of Flow

**Each release has its own `version` in `manifest.json`.** The catalogue has one entry for each version, and a desktop takes the highest version for its API. With the same version, the bundle for a new API would replace the one for the older API.

- The bump takes the next patch number that no release has: 0.1.0, then 0.1.1.
- When you change the API in `go.mod` by hand, use `go run ./tools/build release bump vX.Y.Z`. It changes `go.mod`, `go.sum`, the API, and the version together. When the source has this API already, it raises only a version that is not higher than that of each release. A free version stays as it is.
- The preflight refuses a version that is not higher than that of each release. It reads the manifest at the tag of each release, because a person can change the title or the files of a release later.
- For a new minor or major number, change `version` by hand on `main`. The next bump adds 1 to the patch number of it.

## Workflow Files

**GitHub refuses a release on a commit whose files in `.github/workflows/` differ from those on `main`.** The token of a workflow cannot get the right for it. The preflight and the job Publish compare the files and name each difference.

- Do not change a workflow file on the branch `automation/api-vX.Y.Z`. Correct it on `main` first, then merge `main` into the branch.
- Do not merge a change of a workflow file into `main` during a release. The job Publish then refuses the release after the long tests. Nothing is public in this case: start **Release** again.

## After a Failure

The error is at the top of the page of the run, and each error names the wrong value and the expected one. **The schedule does not try again on the same commit.** It starts again after a new commit on `main` or a new release of the API. To try now, start **Release** by hand.

| Failed job | State | What to do |
|---|---|---|
| Request | Nothing happened | Nothing, when GitHub did not answer: the next hour tries again |
| Bump | Perhaps the branch `automation/api-vX.Y.Z` exists | When the text says "diverged", merge `main` into the branch, or delete the branch. When it says "draft", look at the draft, and delete it with the command in the text. Then start **Release** by hand |
| Preflight, CI, or Solvers | Nothing is public | When the new API breaks Flow, correct it on the branch `automation/api-vX.Y.Z`: the next attempt uses the branch with your commits. When `main` has the fault, correct `main`, and delete the branch. When the text names workflow files, see [Workflow Files](#workflow-files) |
| Package | Nothing is public | Look at the log of the platform, then select **Re-run failed jobs** |
| Publish | Perhaps a draft exists | A draft, a release, or a tag that exists stops the next attempt before the long tests. Look at it, delete it, then start again |
| Sync | **The release is complete** | Open a pull request from `automation/api-vX.Y.Z` to `main`, and merge it with a merge commit. A squash gives `main` a different commit than the release |
| Catalogue | **The release is complete** | Select **Re-run failed jobs**. The packages stay for 30 days. An upload of the same bundle again does no damage |

**A late repeat of the job Catalogue cannot replace a newer bundle.** The catalogue changes only the entry with the version of the bundle, and each release has its own version. But the catalogue takes the name, the description, the license, and the icon of the add-in from the last upload. After a repeat for an old release, these can be the old ones until the next upload.

**A protection of `main` has an effect on Sync.** Since 2026-12-26, `main` needs a pull request and the checks `make gate`, `make test-race`, and `native (windows-2025)`. GitHub thus refuses the step of the workflow, because the checks of a release belong to the commit on which the run started. Use the pull request of the table. This occurs only when a bump was necessary.

## Check a Release

```sh
sha256sum --check SHA256SUMS
```

A build of the same commit with the same version of Go and of the C compiler gives the same bytes:

```sh
go run ./tools/build package linux-amd64
```

## Limits

- **A correction of Flow between two releases of the API gets no release of its own.** It comes with the next release of the API. A tag `api-vX.Y.Z` never changes.
- **Nobody checked the licenses of the C code in the library for Windows.** Each bundle has the texts of Flow, of the API module (Apache-2.0), and of Go (BSD). The C compiler for Windows also puts parts of its own runtime into the library.
- `make install` copies only the library, the manifest, and the icon. Give other persons the zip file, which has the license texts.
- The libraries have no signature. macOS and Windows can show a warning or refuse them. Nobody loaded Flow into a desktop on these systems.
- The solver tests of a release run only on v2606.

## What Is Not Proved

On the computer of a developer, these parts work: the rehearsal, the request to GitHub, the comparison of the workflow files with `main`, a bump from v0.171.0 to v0.172.0 with the real go tool and a new version of Flow, the packages for `linux-amd64` and `js-wasm` with equal bytes from two folders, a package for Windows from a cross compiler, and the start of the library from a bundle in the desktop.

On GitHub, a pull request has started the workflow **CI**, and run `51947478728` on commit `0239fc2` passed the workflow **Solvers** (OpenFOAM v2606). No run has proved these parts:

- each job of **Release**, the calls of the two other workflows, and the rights of each job
- the packages of `linux-arm64`, `darwin-arm64`, and `darwin-amd64`, and equal bytes on macOS and Windows
- the search for a draft with the token of a job, and the comparison with the versions of releases that exist: this repository has none yet
- the push of a bump, the release, the step of `main`, and an upload to the catalogue
