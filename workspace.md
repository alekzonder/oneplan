---
title: Workspace and recovery
---

## Start a plan

Run `oneplan init` in the directory that should hold the plan. Commands
search upward for the nearest `.oneplan/`. A repeat initialization
reuses that workspace and preserves existing settings. For two independent
connections, initialize sibling directories.

| Path inside `.oneplan/` | Contents |
| --- | --- |
| `config.yaml` | One module name and its parameters, including selection queries |
| `tasks/` | One Markdown file for each task or draft |
| `projects/` | Local project notes, decisions and research |
| `ideas/` | Free-form notes outside the task list |
| `.state/` | Last agreed values, file bindings and pending operations |
| `.cache/` | Last complete snapshot for offline planning |

Keep secrets in environment variables and refer to them by name in
[Tracker configuration](/tracker). Task documents and snapshots can contain
private work data. Initialization ignores the two service directories in
Git. Choose which other files to commit and back up independently.

## Identify a task

Oneplan generates `oneplan_id` in the YAML when creating or importing
a task. Keep this local field when renaming or publishing. When copying a
file to start a new draft, remove its ID and remote key. Duplicate IDs
stop the command. Files without IDs get a repeatable ID based on their
path until Oneplan saves the file. Renaming before that save can change
the ID. Update relative links when moving files.

## Write a task

Save this example as `.oneplan/tasks/metrics.md`. The YAML describes
the task and the Markdown body supplies its description.

```markdown
---
title: Count refunds by outcome
type: task
planning_status: draft
importance: 96
---

Report the number of successful and failed refunds each day.
```

Use a published key such as `SHOP-42` for a remote dependency or a
relative path such as `./fixture.md` for a nearby draft. A path is
relative to the referencing file. Use `parent` to represent hierarchy
and `depends_on` for blocking work. A folder name carries no rank or
parent relationship. Keep one file per key, even across renames.

## Recover a plan

- **Deleted draft or unsent changes.** Restore the file from Git or a
  backup. A snapshot cannot recover text that only existed locally.
- **Missing published file.** Run `oneplan pull` with access to the
  original task. Oneplan can restore it from the current card and saved
  local fields. Removing a file never requests remote deletion.
- **Missing snapshot.** Run `oneplan pull` before using the ready queue.
  Keep `.state/` intact. It contains the baseline for the next comparison.
- **Missing baseline or interrupted publication.** Preserve a copy of the
  workspace. Inspect the remote card and `oneplan status` before retrying.
  Follow [synchronization and recovery](/sync) to reconcile differences.
- **Workspace busy.** Wait for the active writer to finish. Deleting a
  lock file while another command runs could allow conflicting writes.
