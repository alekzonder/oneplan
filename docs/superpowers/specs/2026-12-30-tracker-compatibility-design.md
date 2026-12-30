# Tracker compatibility and task project membership

## Intent

Oneplan 0.4.0 can lose a complete pull to a valid project assignment and can
exclude the current user's work. Correct the Tracker adapter, keep independent
tasks usable and explain unsafe order changes before any remote write.
Keep the existing Markdown format, ID aliases, publication rules and local
numbering. No migrations, project creation, automatic repair of external
scores or changes to remote workflow statuses.

## Approaches and decisions

- Use `task project` to make the object of each command explicit. A generic
  membership command hides the object and more flags on update mix role
  operations with ordinary edits. Retire the old top-level project group.
- Replace a previous primary outright. Demoting it would silently retain
  membership. Do not assign a primary on read or on secondary edits.
- Resolve types from issues first, then a persistent cache and only then
  pages on demand. Fetching all 53 pages every time is costly. A process-only
  cache loses discoveries across invocations. Core stores opaque module data
  so each provider need not implement its own file safety.
- Warn about equal scores until a local reorder needs them. Blocking every
  edit would prevent unrelated work. For a selected invalid reorder stop the
  entire send. Silently skipping a group or field could deliver a partial plan.

## Project data and commands

Accept tasks without projects, empty roles and explicit primary null with
secondary IDs, including string id "42". Keep existing shortId support.
Preserve the distinction between an omitted field (no membership information
for writing) and an explicitly empty membership. Reject malformed identifiers,
unknown shapes and a nonempty secondary list with the primary field omitted.
Preserve null, sort and deduplicate secondary IDs. A secondary project provides
direct membership for filtering and never introduces a parent or rank step.
Apply this parsing to selected issues, descendants, blockers and rereads.
A second unchanged pull produces no diff.

```text
oneplan task project list TEST-123
oneplan task project set TEST-123 42 [--primary]
oneplan task project add TEST-123 20 --secondary
oneplan task project remove TEST-123 20 --secondary
oneplan task project remove TEST-123 42 [--primary]
```

All commands accept local IDs or keys, --tree and --skip-unavailable with
--tree. List compares local and remote roles. Set replaces the primary,
preserving other secondary IDs and removing the promoted ID from that list.
Add requires --secondary. Adding an existing member is a no-op. Remove
defaults to the primary, clears only the specified matching role and never
promotes another project. Repeating an edit is harmless. Reject conflicting
flags and --new-primary. Edits stay local until push or confirmed sync.
Retain existing handling of drafts, conflicts and inaccessible branches.

Support secondary-only writes and explicit clearing where supported. Patch
only intended roles, preserve links and unrelated roles, and verify versions
and actual membership after writing. Keep the guard against primary changes
that can cascade to children. Never guess a destructive fallback. A known
unsupported edit or definitive API rejection isolates that task, retains its
pending change and reports failure while independent jobs continue. Never
split a dependent transfer or reorder around a failed task. On ambiguous
outcomes stop and require reconciliation. Existing drift and incomplete-read
guards still apply. An unsafe selected reorder takes precedence over all writes.

### Proposed safety decisions for review

Preflight all coupled operations before sending. If a definitive rejection
occurs before any member of a coupled group has been written, skip that group
and continue independent jobs. If any member was already written, stop the
send, report confirmed and remaining changes and require pull before retry.
Do not promise rollback across separate HTTP requests.

Use the existing secondary-only patch for known supported cases. For a null
primary, editing secondary only, clearing primary while keeping secondary and
clearing all roles each require separate confirmation from API documentation
or an authorized disposable test issue. Until verified, support local proposals
and previews but mark each unverified remote operation unsupported. Never
probe by modifying real user issues. Fixtures verify request handling only.

## Assignment and execution

A nonempty assignee.id can match myself.login exactly or the numeric
trackerUid in decimal form. Keep nonempty Cloud UID matching. Never match
empty values or display names. Keep the existing unassigned policy.
Test the same ready leaf for all three matches, another user and no assignee.

Keep the original status key. Prefer a recognized statusType.key, then
statusType.id. Resolve absent types using the status key. Explicit unsupported
types remain unknown. Map new to open, inProgress to in_progress, paused to
paused and done to closed subject to existing cancellation resolutions.
Paused issues remain active in the workspace, outside ready. Explain includes
the pause and original key, including onHold and awaitingRelease.
Only successful completion satisfies dependencies. Test cancelled, paused and
unknown blockers and ensure check recognizes paused as a known state.

## Cache contract

Use optional cache in protocol requests and responses and refresh_cache in
requests. Keep protocol 3 for additive, opt-in JSON fields. Advertise cache
support through capabilities. Omit these fields for other modules and report
an unsupported explicit refresh. An absent response cache preserves prior
data. Use the same state across pull, sync and subsequent reads for validation.
Keep the cache disposable and separate from the baseline and snapshot.
Store it in .oneplan/cache/modules/<validated-module-name>.json using the
workspace's safe atomic file operations. Never persist credentials, request
parameters, issue bodies or personal identifiers in this cache. Tracker
isolates entries by API root and organization including organization kind.
Ignore corrupt or incompatible entries. Only replace after complete successful
reads. A failed refresh preserves the previous cache and complete snapshot.

Collect unresolved keys across all fetched issues. Use known types without
expiry. Card evidence overrides cached results. On a miss, page /statuses
until all needed keys are found or the last page is verified. Save every
returned mapping. Cache absence of a particular key for 24 hours only after
a complete traversal. Never treat errors or inconsistent pagination as absence.
No request when card types or cache suffice. Oneplan pull --refresh-cache
bypasses positive and negative entries and rebuilds the full directory.
Test second-page lookup, page counts, reuse across processes, expiry, refresh,
isolation, corrupt cache and interrupted pagination with loopback fixtures.

## Importance and send safety

Keep local positions starting at one. Use the module's bounds and direction.
Within a sibling group report duplicate values with every affected key,
missing values, malformed values and out-of-range values with actual limits.
Show one diagnostic per problem with group, keys, values and local order in
text and structured JSON. Example of a proposed diagnostic after moving C:

```text
Order under TEST-100 remains local
  1  C   85
  2  A   90
  3  B   90
Duplicate importance 90 on A and B
No changes sent
```

An existing tie without local movement is a check warning and permits
description edits. Detect pending local order independently of baseline ties.
Use the same selected and expanded sibling set in diff, push and sync.
When a selected move is impossible, show the problem in preview and reject
the whole send before any write, even with --yes. Preserve local order and
other pending fields. Independent selections remain sendable. After correction
and pull, recompute the exact permutation of occupied slots for selective diff.
Test zero writes across a mixed batch and successful unrelated selections.

## Delivery boundaries

Use temporary workspaces and loopback HTTP tests only. Update CLI help,
README and Blume guides including the command break, cache semantics,
diagnostics and protocol. Capture CLI examples from real runs. Verify with
make check, make build and make docs-build. Leave internal file layout of
Go helpers, cache serialization details and test fixture organization to
the implementer. Release numbering and publication remain separate decisions.
