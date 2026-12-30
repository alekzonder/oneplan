# Tracker compatibility implementation plan

Use superpowers:subagent-driven-development. Follow
[the design](../specs/2026-12-30-tracker-compatibility-design.md).

## Scope

Ship reliable Tracker reads and explicit task membership in Go with protocol 3.
Keep JSON additions optional and the cache disposable. Use loopback fixtures,
temporary workspaces and Blume. Never use live accounts or embed credentials.
Review these failure cases in the owning test suites.

- Corrupt cache cannot erase a complete snapshot.
- Cached misses must not hide a new card type.
- Repeated project edits cannot silently promote a secondary.
- A selected invalid reorder must prevent unrelated writes in that batch.
- Ambiguous outcomes must stop the remaining writes.

## Module and planning

- [ ] Add failing tests in cmd/oneplan-yandex-tracker/main_test.go for null primary, missing primary, login, card type, pagination and expiry. Exercise paused blockers in internal/planning.
- [ ] Run go test ./cmd/oneplan-yandex-tracker ./internal/planning and confirm failures.
- [ ] In read.go and main.go consume Request.Cache json.RawMessage and RefreshCache bool, return Response.Cache json.RawMessage, advertise cache. Preserve unknown types, cancel resolutions and assignment fallback. Cache misses for 24 hours per organization and root. Refuse unverified writes in write.go.
- [ ] Rerun tests, update docs/tracker.md and docs/planning.md and commit by path.

## Order

- [ ] Test 90/90/85 in internal/workspace/order_sync_test.go before and after a move, recovery and independent selections. Confirm failures with go test ./internal/workspace.
- [ ] Update order_sync.go, batch.go and report output for structured diagnostics and zero writes for selected unsafe moves. Add check warnings in planning via View.
- [ ] Repeat tests and commit order changes.

## Membership and partial failure

- [ ] Test task project set/add/remove/list, aliases, clearing, idempotency, unsupported edits and ambiguous writes in internal/workspace and cmd/oneplan. Confirm failures with go test ./internal/workspace ./cmd/oneplan.
- [ ] Change projects.go, commands.go and push.go. Keep independent sends after isolated rejection, never separate coupled edits. Confirm tests pass and commit.

## Core cache and delivery

- [ ] Test opt-in, corrupt cache, failed refresh and reuse across clients. Run go test ./internal/provider ./internal/workspace before and after.
- [ ] In pkg/module/module.go add optional JSON cache and refresh_cache. In internal/provider/client.go and workspace commands load and atomically save opaque state on complete reads. Reject unsupported pull --refresh-cache.
- [ ] Update README, docs/sync.md and docs/protocol.md. Run make check, make build, make docs-build and loopback smoke tests. Review and commit.
- [ ] Push PR, await checks, rebase merge, compare trees and tag v0.5.0 for the CLI break. Verify release checksums and Pages, install both binaries and repeat smoke tests.
