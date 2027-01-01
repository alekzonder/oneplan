---
title: Development
---

## Build and test

Install Go 1.26.5, Make, a C compiler for the race detector, Python 3.9+, Node.js 22
and npm. The first run downloads pinned tools and dependencies.

```sh
make check
make build
make docs-build
```

`make check` checks formatting, runs Go vet and golangci-lint and executes
tests with the race detector. Use `make fmt` to format Go files. Keep
each function at or below cyclomatic complexity 25. Exercise failures
with local fixtures in temporary directories and loopback HTTP servers.

The CLI starts in `cmd/oneplan`. The built-in module lives in
`cmd/oneplan-yandex-tracker`. See the [protocol](/protocol) before
changing `pkg/module`. Installation tests exercise the shell installer
in `internal/installsh` and verify downloaded assets in `internal/install`.

## Documentation site

`make docs-build` checks Markdown links and headings, runs Blume doctor
and builds `docs/dist/`. Preview with `cd docs && npm run dev` after the
first build. Use a YAML title, sections starting at level two, links by
site route and console output captured from real commands. Add pages to
`docs/meta.ts`. Internal project notes in `docs/superpowers/` stay offline.

## Releases

Pull requests and pushes to main run all three checks above. A tag
matching `v*` runs those checks before building the CLI and modules
for Linux and macOS on amd64 and arm64. To inspect the files locally
without publishing, run the following from the repository root on Linux.

```sh
make release-assets VERSION=0.1.0
(cd dist/release && sha256sum -c checksums.txt)
```

The release workflow uploads the binaries and checksums to GitHub Releases.
After publication, `make docs` commits the site in a temporary worktree
and pushes branch `docs`. Configure GitHub Pages to serve that branch
from its root. Use `make docs-build` for local verification.
