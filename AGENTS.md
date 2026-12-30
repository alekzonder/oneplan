# Contributing to Oneplan

## Changes

- Rebase changes and keep history linear. Use rebase and merge on GitHub.
- Write lowercase imperative commit messages beginning with `chg:`, `fix:` or
  `docs:`. Omit co-author and automated attribution trailers.
- Add a test for each new behavior. Use temporary directories and loopback
  servers. Keep real accounts and external services out of tests.
- Run `make check` and `make build` before finishing. Split functions that
  exceed cyclomatic complexity 25. Keep the lint rule enabled.
- Update the Blume site for changes to commands, formats or module behavior.
  Put each title in YAML front matter, start sections at level two, link by
  site route such as [Planning](/planning) and capture examples from actual
  runs. Run `make docs-build`. Keep design notes under `docs/superpowers/`.

## Boundaries

- The core owns workspace safety, reconciliation and planning. Modules
  translate tracker operations and declare capabilities. Bump the protocol
  version in `pkg/module` for incompatible changes.
- Require explicit publication of each draft. Never turn a missing file into
  a remote deletion. Preserve the baseline and last complete snapshot when
  a read fails. Recheck versions before writing.
- Send expanded credentials to trusted modules through stdin. Keep them out
  of arguments, diagnostics, task documents and persisted state.
- Read `docs/development.md` before changing installation or release jobs.

<!-- SEMBLE_START -->
## Semble Code Search

Use `mcp__semble__search` for discovery, with the local project root as
`repo`. Set `content` to `docs`, `config` or `all` when appropriate.
Read the returned file at the indicated line. Use
`mcp__semble__find_related` for similar implementations. Reserve grep for
exhaustive literal searches such as finding every caller of a renamed
function. Without MCP use `semble search "query" .` or
`semble find-related path/to/file.go 42 .`. If unavailable run the CLI with
`uvx --from "semble[mcp]==0.5.5" semble`.
<!-- SEMBLE_END -->
