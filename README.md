# Oneplan

Plan tasks in Markdown, inspect blockers offline and synchronize published
work with Yandex Tracker. A local draft stays private until you publish it.

## Try it locally

With Go 1.26.5 and Make installed, run these commands from the checkout.

```sh
make build
export PATH="$PWD/dist:$PATH"
mkdir -p ~/my-plan
cd ~/my-plan
oneplan init
oneplan --help
```

Open `.oneplan/config.yaml` and configure [Yandex Tracker](docs/tracker.md)
before your first `oneplan pull`. Run `oneplan ready` to see which tasks can
start and `oneplan diff` to review changes before `oneplan sync`.
Only `oneplan publish <path>` creates a remote task.

See [installation and updates](docs/installation.md),
[workspace and recovery](docs/workspace.md), [planning](docs/planning.md)
and [synchronization](docs/sync.md). For contributors, see
[development](docs/development.md) and the [module SDK](docs/protocol.md).
