---
title: Planning offline
---

## Short task IDs

Every task gets a four-character ID. Use the ID printed by `create` or
`list` wherever a command takes a task. Published tasks also accept their
Tracker key. Paths relative to the workspace still work.

```console
$ oneplan list
No tasks.
$ oneplan create "API" --importance 99 --planning-status ready
yl5i  tasks/api.md
$ oneplan create "Tests" --importance 98
h22c  tasks/tests.md
$ oneplan list
ID    KEY  PLANNING  IMPORTANCE  TITLE
h22c  -    draft     98          Tests
yl5i  -    ready     99          API
$ oneplan dep add h22c yl5i
h22c  tasks/tests.md
$ oneplan ready
yl5i API local planning=ready [ready] [99]
```

Your IDs will differ. Use `oneplan explain h22c` to see why a task is
waiting. For scripts, read `id` from `create --json` or from each task in
`list --json`. A draft's JSON `key` is its short ID until publication.

## Find work to start

Run `oneplan ready` to see which tasks can start. Use `oneplan ready --limit 3` for the first three after ranking. Zero returns the entire queue. When a snapshot exists, the first line of the queue shows its timestamp. Run `oneplan pull` to refresh it before assigning work.

```text
snapshot 2026-12-30T12:00:00Z
TASK-7 Check metrics open planning=ready [ready] [97]
```

Here `open` is the execution state from the snapshot. The local assessment is `planning=ready`. The marker `[ready]` means the task passed all the checks. The final brackets show the importance path.

A local task marked `ready` can enter the queue before publication, without
a Tracker account. It must have no children or unresolved blockers. Local
blockers stay in effect until you remove the dependency or Tracker confirms
closure. For published tasks Oneplan also requires a verified open issue in
the selection, free of conflicts and unassigned or assigned to you. Work
already in progress stays out of the queue.

Use `oneplan blocked` to see exclusions or `oneplan explain TASK-7` to inspect one decision. Only confirmed closure clears a dependency. A child inherits its ancestors’ dependencies. An open parent alone does not block the child. If a parent depends on a Story, closing the Story’s children leaves that dependency in force until the Story itself closes.

Local additions to dependencies take effect immediately. Removing a dependency locally leaves it in force until the saved snapshot confirms the removal. Review warnings about changed text and links before handing off work.

## Read the order

Oneplan compares importance values from root to leaf, highest first. A path of `[99 96]` outranks `[98 99]`. Tasks with their own importance of 100 through 110 come first among eligible tasks, ordered by that value and then by path. Equal paths use the task key.

A single project can supply the first rank. Multiple projects or missing importance produce a warning and an undefined path. These tasks appear once, after known paths at the same urgency.

## Inspect the plan

| Command | Result |
| --- | --- |
| `oneplan overview` | Counts by local planning status |
| `oneplan list` | Local tasks including drafts |
| `oneplan show tasks/example.md` | Draft fields and description |
| `oneplan tree` | Hierarchy with local changes |
| `oneplan tree TASK-7 --depth 1` | Selected root and its immediate children. Depth zero shows just the root |
| `oneplan tree --tracker` | Saved hierarchy including context records |
| `oneplan graph` | Tasks and their effective dependencies |
| `oneplan graph TASK-7` | Selected subtree and its blockers, including dependencies outside the branch |
| `oneplan dep list TASK-7` | Direct and inherited dependencies |
| `oneplan dep tree TASK-7` | Dependency chains |
| `oneplan dep tree TASK-7 --reverse` | Tasks waiting on this blocker, including inherited and indirect dependencies |
| `oneplan dep cycles` | Cycles through parent and dependency links |
| `oneplan check` | Missing links, conflicts, cycles and warnings. Returns a nonzero exit code when review is needed |

## Identify parallel branches

Graph stages start at 1 for tasks without dependencies. Each later stage comes after the last stage of its blockers. Tasks sharing a stage have no dependency on one another and can potentially run in parallel. The graph includes closed dependencies to show the full sequence. Use `ready` to check which tasks can start now. Missing dependencies and dependency cycles leave the affected tasks without a stage.

## Use JSON with a planner

Read `snapshot` for freshness and `tasks` for the queue. Inspect `reasons` and `warnings` when explaining a decision.

```sh
oneplan ready --json
oneplan explain TASK-7 --json
```

These commands read local data. Publish a chosen draft explicitly with `oneplan publish tasks/example.md`. Use `oneplan sync` for subsequent changes to published tasks. Sync leaves unpublished drafts local.

## Project context and older plans

A root task with exactly one known project appears beneath that project
in the tree. Its actual parent field stays unchanged. Multiple memberships
are reported as ambiguous. Older documents with `tracker` or
`planner_status` and rank 100 receive a warning and no automatic blocker
boost. Review the intended importance before assigning the task.
