---
title: Synchronization and recovery
---

## Daily workflow

```bash
oneplan pull
oneplan status
oneplan create "Add metrics" --importance 96
oneplan edit tasks/add-metrics.md
oneplan diff
oneplan publish tasks/add-metrics.md
oneplan sync
```

Set [the queue and credentials](/tracker) before publication. Set EDITOR
to the executable you use to edit Markdown. You can also edit files directly.
A draft remains local until you publish it. Publication retains the file
and writes its key. Publish parents and required local dependencies first.

Use `pull` to read remote changes. Use `push` to send edits to existing
tasks. **Running sync automatically writes to the remote system.** It
pulls and then pushes independent changes. For a review step, run
`pull`, inspect `diff`, then use `push`. The diff uses the last available
snapshot. A task that leaves a query remains linked while accessible.

## Merge fields and links

Oneplan compares each value with its last agreed base. Different fields
can change on both sides. A conflicting field blocks the task until
you inspect both versions with `oneplan diff` and choose one.

```bash
oneplan resolve SHOP-42 title remote
oneplan resolve SHOP-42 description local
oneplan push
```

For a manual merge, edit the file before choosing local. If the
remote value changed again, pull and review the new conflict.
Keep the remote value for read-only fields. A changed description or
title can need another review even if the task was already marked ready.
Confirm the evaluation with `oneplan update SHOP-42 --planning-status ready`.

Omit `parent` or `importance` to leave the remote value alone. Pull restores
the remote value in the file. To clear a value, write `parent: null` or
`importance: null` in the front matter. You can also clear the parent with
`oneplan update SHOP-42 --parent ''`.

An absent `depends_on` leaves dependencies alone. An empty list
removes previously known dependencies. Concurrent additions are preserved.
Oneplan adds replacement links before removing old ones and stops removals
if the earlier steps fail. Multiple writes can succeed independently.
If reparenting would temporarily create a cycle, move the old child first
and push that change separately.
Pull again and inspect remaining differences after a partial operation.

## Recover a publication

If creation times out, check `oneplan status` and inspect the remote queue
before any new publication. Keep the original file at its original path.
Once you confirm the created key and matching title, run
`oneplan recover tasks/add-metrics.md SHOP-42`. If pull already imported
a separate file for the same key, back up both files and move the duplicate
outside the tasks directory before recovery. If interrupted after the key
was saved, repeat the same recovery command. Recovery links the local file
without sending edits. Review `oneplan diff` before pushing.

If you have verified that no issue was created and no key was returned,
run `oneplan recover tasks/add-metrics.md --not-created` to clear the
pending attempt. Publish again explicitly when ready. An incorrect
confirmation can create a duplicate on retry. Never assume a failed lookup
proves creation failed. Preserve the workspace and investigate an unknown
outcome before clearing any state. Use [workspace recovery](/workspace)
for lost files or snapshots.

## Automation

Run `oneplan status --json`, `oneplan ready --json` and
`oneplan explain SHOP-42 --json` for structured output. Check exit status
and snapshot time before assigning work. A nonzero exit can mean some
tasks succeeded while others need review. A planning agent should run
`pull` for read-only refresh and reserve `publish` and `sync` for
authorized writes.
