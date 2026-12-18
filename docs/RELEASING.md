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
   has been created. Verify the assets with `gh release view <tag> --json assets`:
   every platform in the table below (once Windows arm64 is part of the matrix, including
   `slim-otelcol-windows-arm64.zip`), its line in `sha256sums.txt`, and its
   `.sigstore.json` and `.intoto.jsonl` files must be present. The Windows arm64 build
   is experimental: if it failed, the release is created without the arm64 zip (the job
   summary shows a warning) and the WinGet manifest only has the x64 installer.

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
| Windows arm64   | `slim-otelcol-windows-arm64.zip` (1) |

(1) Only present in releases built after Windows arm64 support landed. The releases
v0.4.0, v0.4.1 and v0.5.0 carry only the amd64 zip. See
[How Windows arm64 is built](#how-windows-arm64-is-built).

The Unix assets are bare binaries. The Windows assets are ZIPs with `slim-otelcol.exe`
at its root. In addition, every release contains:

- `sha256sums.txt`: SHA-256 checksums of the assets (used by `install.sh` and
  `install.ps1`).
- `<asset>.sigstore.json`: a keyless [cosign](https://github.com/sigstore/cosign)
  signature bundle for each asset.
- `<asset>.intoto.jsonl`: the build provenance attestation for each asset.

Signing and attestation run on the Ubuntu `release` job, not on the build runners
(cosign has no Windows arm64 build, so nothing is signed on the arm64 runner). The
Windows arm64 zip is covered by the same `sha256sums.txt`, `.sigstore.json` and
`.intoto.jsonl` sidecars as the other assets.

### WinGet manifests

At the end of the release, the workflow dispatches
[`.github/workflows/winget-manifests.yml`](../.github/workflows/winget-manifests.yml).
It renders WinGet manifests for package `AGNTCY.slim-otelcol` from the release,
validates them on a Windows runner (`winget validate`, then a local install and a
`slim-otelcol components` smoke run), and pushes them to the `<org>/winget-pkgs` fork.

The manifest always has an `x64` installer (required). It gets a second `arm64`
installer when the release has `slim-otelcol-windows-arm64.zip`; the arm64 installer is
optional, so manifests for older releases and for releases whose arm64 build failed are
rendered with the x64 installer only. An informational `smoke-windows-arm64` job runs
the arm64 zip on the `windows-11-arm` runner. It is `continue-on-error` and never
blocks publishing.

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

## How Windows arm64 is built

Windows arm64 is built natively on GitHub's `windows-11-arm` runner, both in PR CI
(`reusable-go-otel-build-and-test.yaml`, `windows-arm64` leg) and in `release.yaml`
(`windows-arm64` matrix entry).

- **Toolchain.** `slim-bindings-go` v3.7.0 or later is required
  ([agntcy/slim-bindings#182](https://github.com/agntcy/slim-bindings/pull/182),
  closing [#181](https://github.com/agntcy/slim-bindings/issues/181)). It links a Rust
  `aarch64-pc-windows-gnullvm` static library and needs the llvm-mingw (UCRT) toolchain
  with `CC=aarch64-w64-mingw32-clang`. The amd64 build still uses MinGW-w64 `gcc`
  (`mingw-w64-x86_64-gcc` from MSYS2 MINGW64).
- **llvm-mingw pin.** The action
  [`.github/actions/setup-llvm-mingw`](../.github/actions/setup-llvm-mingw/action.yaml)
  installs a pinned llvm-mingw version and verifies its SHA-256. To refresh it, list the
  assets and digests of the new version and update both the version and the SHA-256 in
  `action.yaml`:

  ```sh
  gh release view <ver> --repo mstorsjo/llvm-mingw --json assets --jq '.assets[] | "\(.name) \(.digest)"'
  ```

- **Static link.** On windows/arm64 the collector is linked with
  `-extldflags=-static`, so the binary needs no non-system DLLs (the default link would
  import a `libunwind.dll`).
- **OCB under emulation.** The OpenTelemetry Collector Builder (pinned `0.145.0`) has no
  `windows_arm64` binary, so the Taskfile downloads the `windows_amd64` one, which runs
  under x64 emulation on Windows 11 on ARM. It only generates sources
  (`--skip-compilation`); the native arm64 Go toolchain compiles them.
- **Experimental.** The arm64 build is marked `experimental: true` (`continue-on-error`)
  until its first real run on Windows on ARM has proven stable. If it fails during a
  release, the release is still created without the arm64 zip, with a warning in the job
  summary, and the WinGet manifest then has only the x64 installer.

Follow-up: after one release with a verified arm64 asset, remove `experimental: true`
in `release.yaml` and in the reusable workflow so arm64 failures block like the other
platforms.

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
