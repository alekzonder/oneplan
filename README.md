# oneplan

Which tasks can you start today? `oneplan ready` ranks local Markdown
tasks alongside issues from your last [Yandex Tracker](https://tracker.yandex.com/)
snapshot. If a task you expected
is missing, `oneplan explain` tells you what's holding it up. Both commands
work offline.

```console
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

The tests are specified and waiting for the implementation. Running
`oneplan done n5uy` archives the implementation and brings the tests into
the queue. The position in `explain` follows the path from the root, with 1 first.

## How it works

- **One Markdown file per task.** Open the plan in your editor. Numbered
  files and directories in `projects/` and `tasks/` show the hierarchy
  and order. Keep notes in a task’s `docs/` directory. Commit the plan
  to Git with the generated `.gitignore` to exclude local state.
- **YAML determines the layout.** Edit the parent or position in the file,
  preview with `oneplan organize --dry-run` and run `oneplan organize`.
  CLI edits organize automatically. Finished and cancelled work goes to
  `completed/`. Run `oneplan list --all` to include it.
- **Readiness and priority are separate.** You decide when a task is
  well specified. Oneplan checks its execution status, assignee, subtasks
  and blockers, including blockers inherited from parents. It ranks the
  remaining tasks by `importance` from the root down. `oneplan graph` shows
  which branches can run in parallel.
- **Changes travel both ways.** `oneplan sync` pulls, shows a preview
  and asks before sending changes in a terminal. If you edit the description while a teammate changes
  the title, both changes survive. If you both rewrite the description,
  Oneplan flags the conflict and continues with independent tasks.
- **Oneplan plans, modules synchronize.** Each workspace uses one module.
  The bundled `oneplan-yandex-tracker` executable talks to Tracker and
  declares which fields it can read and write. The CLI handles Markdown,
  comparisons and planning. Nothing runs in the background.

## Quick start

**Version 0.4.0 requires a new workspace.** Leave older plans in place
and start in a fresh directory. There is no migration.

On Linux or macOS (amd64 or arm64), install the latest
[release](https://github.com/alekzonder/oneplan/releases/latest) and the
bundled Tracker module.

```sh
curl -fsSL https://raw.githubusercontent.com/alekzonder/oneplan/main/install.sh | sh
export PATH="$HOME/.local/bin:$PATH"

mkdir ~/my-plan && cd ~/my-plan
oneplan init
oneplan create "Restore a backup" --planning-status ready
oneplan list
oneplan ready
```

Use the short ID from `oneplan list` with `oneplan show <id>`,
`oneplan start <id>` and `oneplan done <id>`. Reopen with
`oneplan reopen <id>`. A draft stays local until you publish it.

Run `oneplan guide` for an offline walkthrough, even before `oneplan init`.
The [OnePlan skill](skills/oneplan/SKILL.md) contains the same guide for
agents. To use it with Codex, copy the `skills/oneplan` directory into
`~/.codex/skills/` and invoke `$oneplan`.

## Connect Tracker

Set `TRACKER_API_URL` to the trusted Tracker API root including the version
path. Set `TRACKER_TOKEN` and `TRACKER_ORG_ID` in your environment using your
[Tracker credentials](https://alekzonder.github.io/oneplan/tracker).
Edit `oneplan.yaml`, replacing `SHOP` with your queue.

```yaml
module: yandex-tracker
params:
  api_url: ${TRACKER_API_URL}
  timeout: 20s
  page_size: 50
  language: en
  token: ${TRACKER_TOKEN}
  organization: ${TRACKER_ORG_ID}
  queue: SHOP
  queries:
    - 'Queue: SHOP'
```

```sh
# Read from Tracker and pick a task to review.
oneplan pull
oneplan list

# Replace SHOP-42 with a key from your list.
oneplan show SHOP-42
oneplan update SHOP-42 --planning-status ready
oneplan ready
oneplan explain SHOP-42
```

New imports start with `planning_status: unknown`. Your assessment stays
local. When you want to create a Tracker issue from the draft, run
`oneplan publish <id>`.

## See the whole plan

Use `oneplan list --roots` for working projects and standalone branches.
Move a Tracker project with `oneplan move project:20 --first`. The order
lives in Markdown and also applies to `oneplan ready --published`.
To group a branch under its own root, run `oneplan update SHOP-42 --as-project`.

## Work on a project

```sh
oneplan ready --project 42 --limit 5
oneplan explain SHOP-42 --project 42
oneplan task project list SHOP-42
oneplan task project add SHOP-42 42 --secondary
oneplan diff SHOP-42
oneplan push SHOP-42
```

From 0.5, use `oneplan task project set SHOP-42 42` to replace the primary
project. The old `oneplan project` commands have been removed.

Project queues use confirmed membership and dependencies plus your local
planning status. Run `oneplan ready --all` for the local queue including drafts.

In a terminal `oneplan sync` asks before sending. With redirected input,
output or `--json`, it pulls and previews only. **`oneplan sync --yes` and
`oneplan push` send current changes without asking.** Both accept a list of
task IDs or keys, or `--tree SHOP-42`. Each invocation builds a fresh preview.

## Documentation

The documentation is published at <https://alekzonder.github.io/oneplan/>.

| Guide | What it covers |
| --- | --- |
| [Installation and updates](https://alekzonder.github.io/oneplan/installation) | Install the CLI and modules, pin a version, update or roll back |
| [Workspace](https://alekzonder.github.io/oneplan/workspace) | Markdown, positions, stable IDs, archives and file recovery |
| [Yandex Tracker](https://alekzonder.github.io/oneplan/tracker) | Authentication, queries, queue settings and writable fields |
| [Planning](https://alekzonder.github.io/oneplan/planning) | Readiness, ranking, dependencies, parallel work and JSON output |
| [Synchronization](https://alekzonder.github.io/oneplan/sync) | Publish drafts, review changes, resolve conflicts and recover interrupted writes |
| [Module protocol](https://alekzonder.github.io/oneplan/protocol) | Write a task module using the JSON protocol or Go SDK |
| [Development](https://alekzonder.github.io/oneplan/development) | Build, test and release Oneplan |

Run `oneplan --help` or `oneplan <command> --help` for commands and flags.

## Build from source

```sh
make build       # dist/oneplan and dist/modules/oneplan-yandex-tracker
make check       # gofmt, go vet, golangci-lint and tests with the race detector
make docs-build  # check links and build the Blume site in docs/dist
```
