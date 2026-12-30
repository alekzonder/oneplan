# Oneplan 0.3.0 Implementation Plan

> Use superpowers:subagent-driven-development to implement and review the tasks below.

**Goal** — keep the entire editable plan in a visible and sortable tree.
**Design** — YAML drives an in-memory organization pass. Filesystem changes commit only after validation. External order is reconciled independently.
**Tech stack** — Go 1.26.5, Cobra, YAML, Blume.
**Spec** — docs/superpowers/specs/2026-12-30-oneplan-workspace-design.md

## Global constraints

Only fresh workspaces. No migration. Preserve user files, secrets, IDs and explicit publication. Tests use temporary directories and loopback. Keep history linear and complexity at most 25.

## Review focus

- A directory swap must preserve both sets of notes.
- Local positions must not leak into remote changes on pull.
- A missing parent after clone must not discard a document.
- Cancelled dependencies stay blocking.
- A completed parent must not hide active children.

## Tasks

- [x] Workspace storage. Test nested discovery, settings, ignored state, malformed links, collisions and interruption. Change internal/workspace/files.go and ids.go. Implement applyLayout(paths map[string]string) error with stable keys and non-destructive staging. Run go test ./internal/workspace and commit.
- [x] Planning. In internal/planning test and implement ascending paths, stable ID ties, list filters, completed children, local execution and readiness checks. Run go test ./internal/planning and commit.
- [x] Synchronization. Test sparse priorities, clone, conflicts and publication. Update internal/workspace/merge.go, push.go and Tracker to send only explicit remote order intent. Run go test ./internal/workspace ./cmd/oneplan-yandex-tracker and commit.
- [x] Organization and CLI. Exercise create, nested expansion, manual changes, dry runs, recursive transitions, reopening, aliases and large groups. Implement Workspace.Organize(dry bool) error, commands and tests. Verify repeat runs are empty.
- [x] Update README and guides. Run make check, make build and make docs-build. Review branch.

## Release checklist

Verify CI, integrate, tag v0.3.0, verify GitHub release assets, update local installation and exercise new examples.
