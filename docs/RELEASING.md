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

7. **Create the GitHub release** from the root tag (`v0.4.0`) with release notes.

8. **Check availability.** Request the modules through the Go proxy so they are
   cached, for example:

   ```sh
   GOFLAGS=-mod=mod go list -m github.com/agntcy/slim-otel/slimconfig@v0.4.0
   ```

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
