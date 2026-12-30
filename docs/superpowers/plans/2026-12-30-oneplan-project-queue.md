# Oneplan 0.4.0 Implementation Plan

> Use superpowers:subagent-driven-development for the independent tasks and review.

**Goal** — deliver the approved project queue and scoped synchronization in a single release.
**Design** — the core joins offline views by identity and prepares a single in-memory batch. Tracker owns API translation.
**Tech stack** — Go 1.26.5, Cobra, YAML, Blume.
**Spec** — docs/superpowers/specs/2026-12-30-oneplan-project-queue-design.md

## Global constraints

Protocol 3. No migration or implicit publication. Use loopback and temporary directories. Check versions before writes. Keep the last complete snapshot on incomplete reads. No saved preview. Keep complexity at most 25.

## Review focus

- Context reached first must still expand when selected later.
- Secondary filters must preserve rank, including zero.
- Partial dependency transfers must perform zero writes.
- Stale documents cannot establish completion.
- A terminal prompt must not hold an obsolete batch.

## Delivery

- [x] In cmd/oneplan-yandex-tracker and pkg/module test four levels, repeated context and membership safety. Implement Record.Descendant bool alongside Selected for direct query hits. Use Task["projects"] as a map of primary number or null and secondary numbers. Test supported operations and unsafe refusal. Run go test ./cmd/oneplan-yandex-tracker ./pkg/module and commit.
- [x] In internal/planning test both views, project 42, aliases, unavailable parents, rank 90/20/0 and JSON. Add View.Config Config, View.Missing map[string]string and View.Order *module.Order. Parse flags in Commands and test go test ./internal/planning before committing.
- [x] In internal/workspace scope.go, push.go and order_sync.go test exact selections, branch unions, partial transfers and independent moves. Build Scope and Batch shared by diff/push/sync, verify versions before execution, preserve unmatched edits. Run scoped workspace tests and commit.
- [x] In internal/workspace files.go, organize.go and merge.go test recovery of missing parents and descendant materialization. Add unresolved, snapshot order, role conversions and config loading. Wire commands.go to previews, confirmation, project changes and JSON. Exercise new commands in cmd/oneplan. Test cancellation, changed input, missing links and project replacement before committing.
- [x] Update README, guides, examples and protocol tests. Run make check, make build, make docs-build. Review the branch and smoke test the CLI with loopback servers.
- [ ] Push PR, await checks, rebase merge, verify tree, release v0.4.0 via tag, check artifacts and docs, install matching CLI and modules and test an isolated workspace.
