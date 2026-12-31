---
title: Planning offline
---

## Find work to start

Run `oneplan list` for active documents. Use `list --completed` to see
finished and cancelled work, or `list --all` for both. In this
[workspace](/workspace), the tests depend on the implementation.

```console
$ oneplan list
ID    KEY  STATUS  PLANNING  IMPORTANCE  TITLE
ez4l  -    open    draft     1           Payment refunds
hr53  -    open    ready     1           Restore a backup
4m4f  -    open    draft     1           Refund API
n5uy  -    open    ready     1           Implement refunds
h6pr  -    open    ready     2           Test refunds
$ oneplan ready
hr53  Restore a backup
n5uy  Implement refunds  ·  Payment refunds / Refund API
$ oneplan explain h6pr
h6pr  Test refunds
  In: Payment refunds / Refund API
  Position: 1 / 1 / 2
Not ready
  - waits for n5uy  Implement refunds [open]
```

The queue lists tasks in priority order. A project task includes its parent
titles, starting at the root. Your IDs will differ. Use `oneplan ready --limit 3` for the first three
eligible tasks. Zero returns the whole queue. When a snapshot exists,
the first line shows its timestamp. Refresh it with `oneplan pull`.

The `planning_status` field records how well specified the work is.
Use `oneplan update <id> --planning-status ready` when you have enough
information to start. Only open leaves with this assessment and no
unresolved blockers enter the queue. For published tasks Oneplan also
requires a verified issue in the selection, free of conflicts and
unassigned or assigned to you.

A paused issue stays in the active tree and cannot enter the ready queue.
Use `oneplan explain` to see the original status. A paused or cancelled
blocker still prevents work from starting.

```console
$ oneplan explain QA-5
Snapshot: 2026-12-30T19:03:06Z
5cfh (QA-5)  Item 5
  In: Item 1
  Position: 1 / 1 / 2
Not ready
  - outside project 42
  - Status is paused (onHold)
```

## Choose a project queue

By default, `list`, `ready`, `blocked`, `graph` and `explain` use local documents,
including drafts. To plan from confirmed project membership, put these
defaults at the top level of `oneplan.yaml`, alongside `module` and `params`.

```yaml
planning:
  published_only: true
  project: 42
  personal_project: 99
```

Each explicit mode replaces `project` and `published_only` for one command.
The optional `personal_project` still applies in every mode.

| Mode | What it uses |
| --- | --- |
| `--all` | Local plan with drafts, across all projects |
| `--published` | Published tasks in the saved selection, across all projects |
| `--project 42` or `--project project:42` | Published tasks with 42 as their own primary or secondary project |

A project implies `--published`. You can combine those two flags. Use
`--all` alone on queue commands. On `list`, `--all` includes completed work
in the chosen mode and can be combined with `--published` or `--project`.

Run `oneplan pull` first to save a snapshot. Published planning works
offline. It uses local IDs and planning assessments, then reads status,
assignment, links, membership and ticket importance from the last complete
snapshot. Working projects keep their local positions. A local move or dependency edit takes effect in this view once
confirmed. Each candidate needs a document and a matching issue selected
by a query or reached as a descendant. If a task leaves that selection,
its document remains available. Use `explain` to see why it dropped out.

In this example, Test refunds belongs to project 10 and also to project
42. Its position stays the same when you filter by the second project.

```console
$ oneplan ready --project 42 --limit 5
Snapshot: 2026-12-30T12:00:00Z
bhr2 (SHOP-123)  Test refunds  ·  Payments
$ oneplan explain SHOP-123 --project 57
Snapshot: 2026-12-30T12:00:00Z
bhr2 (SHOP-123)  Test refunds
  In: Payments
  Position: 1 / 1
Not ready
  - outside project 57
```

A parent’s membership alone never qualifies a task. Children and
inherited blockers still count outside the project. `graph` keeps
dependencies outside the filter as context. `blocked` lists exclusions
within the filter. If a parent, blocker or child is unavailable, use
`check` or `explain` to see the key, relationship and reason. A saved
document alone cannot prove a missing blocker finished.

## See working projects

Use `oneplan list --projects` to see each working project once. Use
`oneplan list --roots` to include standalone roots. Both keep active work,
including tasks in progress or under review. Use `--published` to omit
drafts. Plain `list` shows tickets and drafts.

Follow a ticket’s parents to the root to find its working project. A root
draft with `type: project` or a root ticket with `as_project: true` is
itself a project. The marker keeps the ticket’s original key, type and
memberships. Its position appears only once in the path.

Otherwise, the root’s primary project supplies the working project.
If that primary is your personal project, a single secondary project
becomes the working project. With zero or multiple secondary projects
the branch stands alone. A root without a primary also stands alone.
A child follows its root even when it belongs to a different project.
Project metadata never adds a blocker.

The personal project stays out of normal planning output. Use `show`
to inspect the original roles. The direct membership filter `--project`
still uses those saved roles, including the personal project.

## Find tickets by status

Run `oneplan list --published --status review --json` to match an exact
Tracker status key. Run `oneplan list --published --status-age-over 24h --json`
for active tickets that entered their current status more than 24 hours
ago. Combine both filters to check long reviews. The comparison uses the
time zone in the snapshot and excludes missing timestamps and exact
matches at the cutoff. Refresh with `oneplan pull` before checking age
if the snapshot is old.

## Track work locally

Use `oneplan start n5uy` to set `status` to `in_progress`. When finished,
run `oneplan done n5uy`. The implementation moves to the archive and
the tests become the first active child.

```console
$ oneplan list --completed
ID    KEY  STATUS  PLANNING  IMPORTANCE  TITLE
n5uy  -    done    ready     1           Implement refunds
$ oneplan ready
hr53  Restore a backup
h6pr  Test refunds  ·  Payment refunds / Refund API
```

Use `oneplan cancel <id>` to mark work `cancelled`. A cancelled dependency
still blocks work. Review the link and remove it with
`oneplan dep remove <task> <blocker>` only if no longer needed.
`oneplan reopen <id>` sets `open` and appends the document to its active
siblings. You can also edit a local status in YAML and run
`oneplan organize`. Change published status in the tracker.

Finishing the last child leaves its parent open. Use `oneplan check` to
find parents to review. To finish or cancel a local branch with active
children, add `--recursive` to `done` or `cancel`. The command stops
before writing if it would need to change a published child.

## Trace blockers

Use `oneplan dep add <task> <blocker>` to make the first task wait for
the second. A child inherits its ancestors’ dependencies. An open parent
alone does not block the child. If a parent depends on a story, the
story itself must finish before the dependency clears. In local mode, additions
take effect immediately. Removing a published dependency locally leaves
it in force until the snapshot confirms removal.

The `blocked` view lists open leaves with their blockers first, then groups
parent tasks and other execution states separately. Use `oneplan explain <id>` to inspect
one decision. A published task accepts either its ID or its external key.
The graph retains archived dependencies so you can trace the sequence.

## Read the order

Oneplan compares local positions from root to leaf, smallest first.
A position of `1 / 3` precedes `2 / 1`. Equal paths use the permanent ID.
Positions above 99 follow the same rule. A working project supplies the
first position for the whole branch. A project with no local importance
appears as `unassigned` after ranked projects. Ties between unassigned
projects use their keys. Within each project the remaining positions
still determine the order.

Published planning converts external importance to sibling positions
before applying the project filter. For Tracker, 90, 20 and 0 become
1, 2 and 3. Ties use the local ID or the external key for context without
a document. Missing importance produces a warning and sorts after known
values. Local planning uses document positions and converts external
values only for steps without a document. Reading the queue never writes
a new order.

## Inspect the plan

| Command | Result |
| --- | --- |
| `oneplan overview` | Number available to start, total and counts by planning status |
| `oneplan list` | Active tasks including drafts |
| `oneplan show h6pr` | Task fields, named links and Markdown description |
| `oneplan tree` | Hierarchy with local changes |
| `oneplan tree TASK-7 --depth 1` | Selected root and its immediate children. Depth zero shows just the root |
| `oneplan tree --tracker` | Saved hierarchy including context records |
| `oneplan graph` | Tasks and their effective dependencies |
| `oneplan graph TASK-7` | Selected subtree and its blockers, including dependencies outside the branch |
| `oneplan dep list TASK-7` | Direct and inherited dependencies. Without an argument, skips tasks without links |
| `oneplan dep tree TASK-7` | Dependency chains |
| `oneplan dep tree TASK-7 --reverse` | Tasks waiting on this blocker, including inherited and indirect dependencies |
| `oneplan dep cycles` | Cycles through parent and dependency links |
| `oneplan check` | Layout discrepancies, missing links, conflicts, cycles and warnings. Returns a nonzero exit code when review is needed |

## Identify parallel branches

Graph stages start at 1 for tasks without dependencies. Each later stage comes after the last stage of its blockers. Tasks sharing a stage have no dependency on one another and can potentially run in parallel. The graph includes closed dependencies to show the full sequence. Use `ready` to check which tasks can start now. Missing dependencies and dependency cycles leave the affected tasks without a stage.

Each stage appears once. A task marked `ready` can start now. A line
marked `requires` names a dependency and shows its current status.

```console
$ oneplan graph
Stage 1
  ready         3iae  Build API

Stage 2
  blocked       zywj  Test API
      ↳ requires 3iae  Build API [ready]
```

## Check manual edits

After changing the position of Test API to 1 in YAML, check the proposed
renames. Files in the same directory show their names. Moves between
directories show both paths. A normal dependency does not trigger a warning.

```console
$ oneplan check
3iae  Build API
  Rename 0001-build-api-3iae.md → 0002-build-api-3iae.md

zywj  Test API
  Rename 0002-test-api-zywj.md → 0001-test-api-zywj.md

Preview: oneplan organize --dry-run
Apply:   oneplan organize
```

The check exits with a nonzero status while issues remain. Run
`oneplan organize` to apply the layout and `oneplan check` to verify it.
Use `--json` for structured results including full target paths.

## Use JSON with a planner

Read `snapshot` for freshness and `tasks` for the queue. Inspect `reasons` and `warnings` when explaining a decision.

```sh
oneplan ready --json
oneplan explain TASK-7 --json
```

Read `id` from `create --json` or from each task in `list --json`.
In 0.4.0, a draft’s JSON `key` is `null`. Earlier versions repeated its
short ID there. Context without a document has `id: null`. Graph links
use the key when available and the local ID otherwise. `projects` lists
direct roles. `ancestor_projects` lists distinct project numbers from
parents. Both omit the configured personal project.

Use `working_project` for the project’s identity, title, status and
position. Standalone branches have `standalone: true` and
`working_project: null`. A `null` first step in `path` means the project
has no assigned position. `state` is the execution state used for planning.
For published tickets, `status` is the original tracker status and
`status_start_time` is when it began, or `null` if unavailable.

```console
$ oneplan ready --project 42 --json
{"snapshot":"2026-12-30T12:00:00Z","tasks":[{"path":[1,1],"status":"open","status_start_time":null,"importance":1,"working_project":{"status":"active","id":"pppp","key":"project:10","title":"Payments","importance":1},"standalone":false,"title":"Test refunds","state":"open","planning_status":"ready","ready":true,"projects":{"primary":10,"secondary":[42]},"ancestor_projects":[],"reasons":[],"id":"bhr2","key":"SHOP-123"}]}
```

[Publish](/sync) a chosen draft explicitly with `oneplan publish <id>`.
`oneplan sync` leaves unpublished drafts local.
