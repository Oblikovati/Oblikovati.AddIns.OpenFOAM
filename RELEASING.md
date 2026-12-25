# Releasing Oblikovati Flow

Flow has one release for each stable release of `oblikovati.org/api`. The tag is `api-vX.Y.Z`. The reasons are in [ADR-0017](docs/adr/0017-a-release-for-each-api-version-from-a-tool-in-go.md).

**No release exists yet, and the workflow is off.** [What is not proved](#what-is-not-proved) gives the parts that nobody has seen on GitHub.

## Before the First Release

1. Merge the workflows into `main`. GitHub starts a schedule only from there.
2. Do a rehearsal on a clean source. It reads from GitHub and sends nothing:

   ```sh
   make rehearse
   ```

   With changed files, use `go run ./tools/build release rehearse --allow-dirty`. The packages are then in `build/rehearsal/`.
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
| Bump | `release branch` | When `go.mod` has an older API: makes one commit with `go.mod`, `go.sum`, and `manifest.json` on the branch `automation/api-vX.Y.Z`. Else it uses the commit of `main` |
| Preflight | `release preflight` | Checks the commit, the API, the manifest, the files, and the tag before the long tests |
| CI and Solvers | | The checks of a pull request, and the solver tests on v2606 |
| Package | `package <platform>` | Builds each platform on its own system |
| Publish | `release publish` | Checks the packages of all platforms, writes `SHA256SUMS`, and makes the release |
| Sync | `release sync` | Moves `main` forward to the released commit and removes the branch of the bump |
| Catalogue | `release catalogue` | Sends the bundles to the catalogue |

To release for a certain API version, start **Release** by hand and give `api_ref`, for example `v0.172.0`. A version that is older than the one in `go.mod` is refused.

## After a Failure

The error is at the top of the page of the run, and each error names the wrong value and the expected one. **The schedule does not try again on the same commit.** It starts again after a new commit on `main` or a new release of the API. To try now, start **Release** by hand.

| Failed job | State | What to do |
|---|---|---|
| Request | Nothing happened | Nothing, when GitHub did not answer: the next hour tries again |
| Bump | Perhaps the branch `automation/api-vX.Y.Z` exists | When the text says "diverged", merge `main` into the branch, or delete the branch. Then start **Release** by hand |
| Preflight, CI, or Solvers | Nothing is public | When the new API breaks Flow, correct it on the branch `automation/api-vX.Y.Z`: the next attempt uses the branch with your commits. When `main` has the fault, correct `main`, and delete the branch |
| Package | Nothing is public | Look at the log of the platform, then select **Re-run failed jobs** |
| Publish | Perhaps a draft exists | A release or a tag that exists stops the next attempt. Look at it, delete it, then start again |
| Sync | **The release is complete** | Open a pull request from `automation/api-vX.Y.Z` to `main`, and merge it with a merge commit. A squash gives `main` a different commit than the release |
| Catalogue | **The release is complete** | Select **Re-run failed jobs**. The packages stay for 30 days. An upload of the same bundle again does no damage |

**A protection of `main` has an effect on Sync.** When `main` needs a pull request or the result of a check, GitHub refuses the step of the workflow, because the checks of a release belong to the commit on which the run started. Use the pull request of the table. This occurs only when a bump was necessary.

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
- **The catalogue has one entry for each version of the manifest, and a bump does not change this version.** When the version stays 0.1.0, the bundle for a new API replaces the bundle for the older one, and a desktop with the older API no longer finds a bundle that it can load. Decide about this before you set the token.
- **The bundles have the license of Flow, but no license texts of the API module (Apache-2.0) and of the Go runtime (BSD).** Add them before the first release.
- The libraries have no signature. macOS and Windows can show a warning or refuse them. Nobody loaded Flow into a desktop on these systems.
- The solver tests of a release run only on v2606.

## What Is Not Proved

On the computer of a developer, these parts work: the rehearsal, the request to GitHub, a bump from v0.171.0 to v0.172.0 with the real go tool, the packages for `linux-amd64` and `js-wasm` with equal bytes from two folders, a package for Windows from a cross compiler, and the start of the library from a bundle in the desktop.

On GitHub, a pull request has started the workflow **CI**. No run has proved these parts:

- the workflow **Solvers** and its time on a runner of GitHub
- each job of **Release**, the calls of the two other workflows, and the rights of each job
- the packages of `linux-arm64`, `darwin-arm64`, and `darwin-amd64`, and equal bytes on macOS and Windows
- the push of a bump, the release, the step of `main`, and an upload to the catalogue
