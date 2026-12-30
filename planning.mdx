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
hr53 Restore a backup open planning=ready [ready] [1]
n5uy Implement refunds open planning=ready [ready] [1 1 1]
$ oneplan explain h6pr
h6pr Test refunds open planning=ready [1 1 2] -> n5uy | h6pr waits for n5uy (open)
```

Your IDs will differ. Use `oneplan ready --limit 3` for the first three
eligible tasks. Zero returns the whole queue. When a snapshot exists,
the first line shows its timestamp. Refresh it with `oneplan pull`.

The `planning_status` field records how well specified the work is.
Use `oneplan update <id> --planning-status ready` when you have enough
information to start. Only open leaves with this assessment and no
unresolved blockers enter the queue. For published tasks Oneplan also
requires a verified issue in the selection, free of conflicts and
unassigned or assigned to you.

## Track work locally

Use `oneplan start n5uy` to set `status` to `in_progress`. When finished,
run `oneplan done n5uy`. The implementation moves to the archive and
the tests become the first active child.

```console
$ oneplan list --completed
ID    KEY  STATUS  PLANNING  IMPORTANCE  TITLE
n5uy  -    done    ready     1           Implement refunds
$ oneplan ready
hr53 Restore a backup open planning=ready [ready] [1]
h6pr Test refunds open planning=ready [ready] [1 1 1] -> n5uy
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
story itself must finish before the dependency clears. Local additions
take effect immediately. Removing a published dependency locally leaves
it in force until the snapshot confirms removal.

Use `oneplan blocked` to see exclusions or `oneplan explain <id>` to inspect
one decision. A published task accepts either its ID or its external key.
The graph retains archived dependencies so you can trace the sequence.

## Read the order

Oneplan compares local positions from root to leaf, smallest first.
A path of `[1 3]` precedes `[2 1]`. Equal paths use the permanent ID.
Positions above 99 follow the same rule. A single project can supply
the first rank. Multiple project memberships or missing importance
produce a warning and an undefined path. Known paths come first.

## Inspect the plan

| Command | Result |
| --- | --- |
| `oneplan overview` | Counts by local planning status |
| `oneplan list` | Active tasks including drafts |
| `oneplan show h6pr` | Draft fields and description |
| `oneplan tree` | Hierarchy with local changes |
| `oneplan tree TASK-7 --depth 1` | Selected root and its immediate children. Depth zero shows just the root |
| `oneplan tree --tracker` | Saved hierarchy including context records |
| `oneplan graph` | Tasks and their effective dependencies |
| `oneplan graph TASK-7` | Selected subtree and its blockers, including dependencies outside the branch |
| `oneplan dep list TASK-7` | Direct and inherited dependencies |
| `oneplan dep tree TASK-7` | Dependency chains |
| `oneplan dep tree TASK-7 --reverse` | Tasks waiting on this blocker, including inherited and indirect dependencies |
| `oneplan dep cycles` | Cycles through parent and dependency links |
| `oneplan check` | Layout discrepancies, missing links, conflicts, cycles and warnings. Returns a nonzero exit code when review is needed |

## Identify parallel branches

Graph stages start at 1 for tasks without dependencies. Each later stage comes after the last stage of its blockers. Tasks sharing a stage have no dependency on one another and can potentially run in parallel. The graph includes closed dependencies to show the full sequence. Use `ready` to check which tasks can start now. Missing dependencies and dependency cycles leave the affected tasks without a stage.

## Use JSON with a planner

Read `snapshot` for freshness and `tasks` for the queue. Inspect `reasons` and `warnings` when explaining a decision.

```sh
oneplan ready --json
oneplan explain TASK-7 --json
```

Read `id` from `create --json` or from each task in `list --json`.
A draft’s JSON `key` is its short ID until publication.
[Publish](/sync) a chosen draft explicitly with `oneplan publish <id>`.
`oneplan sync` leaves unpublished drafts local.
