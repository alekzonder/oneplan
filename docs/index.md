---
title: Oneplan
---

Oneplan keeps task descriptions in Markdown and calculates which tasks
can start from local drafts and a saved Tracker snapshot. You decide who takes the work.
The CLI runs on demand and works offline between synchronizations.

## First workspace

[Install Oneplan](/installation) and run `oneplan init` in a new, empty
directory. Version 0.4.0 has a new [workspace format](/workspace) with
no migration. Keep existing plans separate.

Open the directory in your editor. Run
`oneplan create "Test refunds" --planning-status ready`, then
`oneplan ready`. You can [plan offline](/planning) without an account.
To connect [Yandex Tracker](/tracker), edit `oneplan.yaml`. Each
workspace connects to one tracker.

## Work with Tracker

```sh
oneplan pull
oneplan status
oneplan ready
oneplan blocked
```

Inspect the [plan](/planning), edit the [task files](/workspace) and run
`oneplan diff`. When you want to exchange changes to published tasks, run
`oneplan sync` in a terminal and confirm the preview. See [synchronization](/sync) for conflict handling.

A draft has no remote key. Publish each draft separately with
`oneplan publish <id>` when its content and links are ready to share.

## Extend Oneplan

The [module protocol](/protocol) lets a separate executable connect the
CLI to a task system. Start with the [development guide](/development)
to build and test both executables.
