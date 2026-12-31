---
title: Module protocol and Go SDK
---

## Inspect a provider

Each task system is an executable called `oneplan-<name>`. Oneplan starts
a process for each operation and passes the operation as its only argument.
Reserve stdout for one JSON value. Use stderr for diagnostics and keep
secrets out of both streams. Only install [trusted modules](/installation).

Run this from the checkout to inspect the bundled provider without a token.

```console
$ go run ./cmd/oneplan-yandex-tracker describe | jq '{name, protocol, capabilities, order}'
{
  "name": "yandex-tracker",
  "protocol": 3,
  "capabilities": [
    "pull",
    "get",
    "validate",
    "push",
    "cache"
  ],
  "order": {
    "min": 0,
    "max": 110,
    "descending": true,
    "independent": true
  }
}
```

The description must identify the module by its file name suffix. It
also provides a `params_schema` JSON Schema for configuration and a map
of field names to synchronization rules.

| Rule | Meaning |
| --- | --- |
| `bidirectional` | Compare the local and remote values to the agreed base |
| `pull` | Import from the remote system |
| `push` | Send local changes without clearing the field during import |
| `local` | Preserve in Markdown and exclude from remote changes |

## Declare ordering support

Protocol 3 separates the remote `importance` value from the local
document position. Return the actual remote value in each record.
Declare the inclusive integer range in `order.min` and `order.max`.
Set `descending` when larger numbers come first. Set `independent`
only if assigning a value leaves every other record untouched.
Oneplan needs independent writes and bidirectional `importance` to
reorder a partial selection. Omit `order` if unsupported.

## Serve requests

Import `github.com/alekzonder/oneplan/pkg/module`. Call
`module.Main(description, handler)` from the executable. The SDK answers
`describe` with `module.ProtocolVersion` and decodes each remaining request
from stdin. The handler signature is
`func(string, module.Request) (module.Response, error)`.
Use `module.Run` with supplied arguments and streams in tests.

| Operation | Inputs and result |
| --- | --- |
| `pull` | Read all configured queries and the known `keys`. Return records keyed by external ID, including any context needed to plan. |
| `get` | Refresh requested keys, including current versions and links. Report inaccessible or absent records by key in `missing`. |
| `validate` | Check whether the proposed operation is supported. Perform no writes. |
| `push` | Apply only `changes` to an existing task under the supplied version and link conditions, or create when `create` is true. Return the new `key` after creation. |

Each request includes expanded `params`. Treat the full `task` as context.
Reject unsupported changes. Use `version` as an opaque string and `links`
to identify existing relationships. Return an error if a precondition fails.

For a definitive refusal before any write, a module can return an error
with `rejected: true` on validate or push. Never use this for timeouts,
partial changes or stale versions.

## Cache module data

Protocol 3 modules may advertise the optional `cache` capability. The core
passes the previous JSON value in `cache` and sets `refresh_cache` on an
explicit `oneplan pull --refresh-cache`. Rebuild the directory on refresh.
A complete pull or get may return a replacement `cache`. Omit it to preserve
the previous value. The workspace stores it atomically under
`.oneplan/cache/modules/<name>.json`. Keep it disposable, validate its
scope and contents, and never include secrets, parameters or personal data.

## Report project roles

Protocol 3 replaces flat project lists. Use `module.ProjectRoles` to build
`task.projects` with a positive numeric `primary` or null and a `secondary`
array of project numbers. Omit the field for unknown membership. For a
known empty set, use null and an empty array. Include direct memberships
only. Return each project record under its `project:<number>` key.

Declare `projects` bidirectional only if the module can check and apply
edits safely. Compare `before.projects` with current membership before
applying `changes.projects`. Reject unsupported edits during `validate`
and check again during `push`. Verify the result before reporting success.

## Preserve snapshot integrity

Each entry in `records` contains a `task` whose `key` matches the map key.
For a regular task, include a nonempty `version` and `task.title`, a string
`task.description` and an array for `task.depends_on` when present.
Set `selected` for direct query matches. Visit all children recursively and
set `descendant` for those reached below a match unless they match directly.
Leave both flags false on context records. Supply `children` for tree checks
and set `mine` for tasks assigned to the current user. Use `open`, `in_progress`, `paused`, `closed`, `cancelled` or
`unknown` for `state`. Only `closed` confirms successful completion.
Keep the raw provider status in `task.status`. Use the same field on project
records for their own status. For tickets, include the read-only
`task.status_start_time` as RFC 3339 with an offset when available.
Omit it if the transition time is unknown. Supply the UTC completion
time in `completed_at` as RFC 3339 when available. Supply an empty object for a complete empty selection.

Return `partial: true` if a read could not finish. An error returned
from the handler becomes the response's `error` string. Invalid JSON,
an incompatible protocol, a process failure or a timeout also fail the
operation. See [synchronization](/sync) and the [Tracker adapter](/tracker)
for how Oneplan uses this contract.
