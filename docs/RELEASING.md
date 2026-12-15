# Releasing

This repository is a multi-module Go repository. Modules are versioned and tagged
together with [multimod](https://github.com/open-telemetry/opentelemetry-go-build-tools/tree/main/multimod),
configured in [`versions.yaml`](../versions.yaml).

## Modules

All released modules belong to the `slim-otel` module set and share one version:

- `github.com/agntcy/slim-otel`
- `github.com/agntcy/slim-otel/exporter/slimexporter`
- `github.com/agntcy/slim-otel/internal/sharedcomponent`
- `github.com/agntcy/slim-otel/receiver/slimreceiver`
- `github.com/agntcy/slim-otel/sdkexporter`
- `github.com/agntcy/slim-otel/slimconfig`

`internal/tools` and `sdkexporter/example` are excluded and never tagged.

When a module is added to or removed from the repository, update `versions.yaml`
and run `task multimod:verify`. Every module must be in exactly one set or in
`excluded-modules`.

## Tags

Go requires one tag per module, prefixed with the module's directory path. For
version `v0.4.0`, multimod creates:

```
v0.4.0                                   # root module
exporter/slimexporter/v0.4.0
internal/sharedcomponent/v0.4.0
receiver/slimreceiver/v0.4.0
sdkexporter/v0.4.0
slimconfig/v0.4.0
```

## Release steps

Prerequisites: a clean working tree on an up-to-date `main`, and
[Task](https://taskfile.dev) installed.

1. **Set the version.** Edit `version` of the `slim-otel` set in `versions.yaml`
   (for example `v0.4.0`) and commit it. Multimod requires a clean working tree.

2. **Verify.**

   ```sh
   task multimod:verify
   ```

3. **Prepare the release branch.**

   ```sh
   task multimod:prerelease
   ```

   This creates the branch `prerelease_slim-otel_<version>`, rewrites the
   intra-repo requirements in every `go.mod` to the new version, runs
   `go mod tidy`, and commits the result.

4. **Open a PR** from that branch to `main`, wait for CI, and merge it.
   Use a merge strategy that produces a commit on `main` you can tag
   (squash or merge commit). Note the resulting commit SHA.

5. **Tag.** From `main`, at the merge commit:

   ```sh
   git checkout main && git pull
   task multimod:tag COMMIT=<merge-commit-sha>
   ```

   All module tags are created locally and printed. If tagging fails midway,
   multimod removes the tags it just created.

6. **Push the tags.**

   ```sh
   git push origin --tags
   ```

   Prefer pushing only the new tags rather than all local tags if your
   checkout holds unrelated ones.

7. **GitHub release.** Pushing the root tag (`v0.4.0`) triggers the release
   workflow, which builds the binaries and creates the GitHub release (see
   [Release artifacts](#release-artifacts)). Edit the release notes there once it
   has been created.

8. **Check availability.** Request the modules through the Go proxy so they are
   cached, for example:

   ```sh
   GOFLAGS=-mod=mod go list -m github.com/agntcy/slim-otel/slimconfig@v0.4.0
   ```

## Release artifacts

Pushing a tag that matches `v*` (the root module tag, for example `v0.4.0`) triggers
[`.github/workflows/release.yaml`](../.github/workflows/release.yaml). It builds the
collector for each platform in its build matrix and publishes a GitHub release with:

| Platform        | Release asset                       |
|-----------------|-------------------------------------|
| Linux amd64     | `slim-otelcol-linux-amd64`          |
| Linux arm64     | `slim-otelcol-linux-arm64`          |
| macOS amd64     | `slim-otelcol-macos-amd64`          |
| macOS arm64     | `slim-otelcol-macos-arm64`          |
| Windows amd64   | `slim-otelcol-windows-amd64.zip`    |

The Unix assets are bare binaries. The Windows asset is a ZIP with `slim-otelcol.exe`
at its root. In addition, every release contains:

- `sha256sums.txt`: SHA-256 checksums of the assets (used by `install.sh` and
  `install.ps1`).
- `<asset>.sigstore.json`: a keyless [cosign](https://github.com/sigstore/cosign)
  signature bundle for each asset.
- `<asset>.intoto.jsonl`: the build provenance attestation for each asset.

### WinGet manifests

At the end of the release, the workflow dispatches
[`.github/workflows/winget-manifests.yml`](../.github/workflows/winget-manifests.yml).
It renders WinGet manifests for package `AGNTCY.slim-otelcol` from the release,
validates them on a Windows runner (`winget validate`, then a local install and a
`slim-otelcol components` smoke run), and pushes them to the `<org>/winget-pkgs` fork.

Publishing requires:

- A fork of [microsoft/winget-pkgs](https://github.com/microsoft/winget-pkgs) named
  `winget-pkgs` in the repository's organization.
- The `PROJECT_APP_ID` and `PROJECT_APP_KEY` secrets of a GitHub App that can push to
  that fork. When they are absent, the publish job skips with a notice and the
  rendered manifests remain available only as a workflow artifact.

Pushing to the fork is not the end: someone must still open the pull request from the
fork's `automation/winget-slim-otelcol-<version>` branch to `microsoft/winget-pkgs`
(the job summary links to it). `AGNTCY.slim-otelcol` becomes installable through
WinGet once that PR is merged.

To re-run the manifest step for an existing release, start the workflow manually
(Actions, "Publish WinGet Manifests", Run workflow) with `release_tag` set to the tag
(for example `v0.4.0`), and enable `publish` to push to the fork. Without `publish`
the run only renders and validates. Run it from the tag itself or, for a release made
before the workflow existed, from `main`.

### Windows arm64

Only Windows amd64 is released. Windows arm64 is blocked upstream
([agntcy/slim-bindings#181](https://github.com/agntcy/slim-bindings/issues/181):
`slim-bindings-go` has no `windows,arm64` cgo flags, and the OpenTelemetry Collector
Builder has no `windows_arm64` binary). Windows 11 on ARM runs the amd64 build under
emulation, so the WinGet manifest has a single `x64` installer.

## Fixing a bad tag

If tags were created or pushed for the wrong commit and the version has not been
consumed yet, delete them with:

```sh
.tools/multimod tag --module-set-name slim-otel --delete-module-set-tags
```

and delete the remote tags with `git push origin --delete <tag>`. The Go proxy
caches versions permanently, so once a version has been fetched, do not reuse it:
release a new patch version instead.

## Notes

- Modules use `replace` directives to local paths for development. Multimod
  does not change them. They only affect builds inside this repository.
- Versions below `v1.0.0` are unstable: breaking changes can occur in minor releases.
