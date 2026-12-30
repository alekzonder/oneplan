---
title: Installation and updates
---

## Before updating

Version 0.3.0 requires a fresh [workspace](/workspace) and a module
using [protocol 2](/protocol). There is no migration. Keep an older
CLI and its matching module in a separate directory if you need to
work with older plans.

## Build locally

From the repository root, use Go 1.26.5 and Make.

```sh
make build
export PATH="$PWD/dist:$PATH"
oneplan --version
```

Keep `dist/oneplan` together with `dist/modules/oneplan-yandex-tracker`.
For a development checkout rerun `make build` to incorporate local changes.

## Install from a release

Once a [stable release](https://github.com/alekzonder/oneplan/releases)
is available, use Linux or macOS on amd64 or arm64. Download and inspect
the installer before running it.

```sh
curl -fsSL https://raw.githubusercontent.com/alekzonder/oneplan/main/install.sh -o install.sh
sh install.sh --help
sh install.sh
export PATH="$HOME/.local/bin:$PATH"
```

The installer verifies SHA-256 against the release's `checksums.txt`,
runs the binary to check it starts and replaces `~/.local/bin/oneplan`.
It then installs Yandex Tracker at the same version. The CLI stays
installed if this last step fails. To retry, rerun the installer.
Use `--version <version>` to choose a release, `--bin-dir` to change the
destination or `--no-modules` to install only the CLI.

## Manage modules

Only install modules from trusted repositories. Installation runs
downloaded code for discovery. A module also receives workspace parameters
and task data during synchronization. Release checksums verify the
download against the publisher's files.

```sh
oneplan module install alekzonder/oneplan yandex-tracker
oneplan self-update
oneplan module update
```

Omit the name to install every module for your platform in the repository's
latest stable release. Use `name@version` to select a version. Updates
use the origins in `installed.json` and target the latest stable release,
including for previously pinned installs. Reinstall a specific version
to roll back.

`oneplan self-update` selects one release for the CLI and the modules
recorded in `installed.json` from `alekzonder/oneplan`. Pass
`--version <version>` to select a specific release. The target CLI
checks its modules before replacement. The command also repairs missing,
outdated or changed managed binaries when the CLI is already current.
It leaves manually copied modules and modules from other repositories alone.
Use `oneplan module update` for those installed from other repositories.

Older CLI versions through 0.3.0 only update the CLI. To repair a protocol
mismatch on 0.3.0, install the matching module explicitly.

```sh
oneplan module install alekzonder/oneplan yandex-tracker@0.3.0
```

Check the [Tracker settings](/tracker) before the next pull. Newer modules
require `params.api_url` in existing workspaces as well.

Set `GITHUB_TOKEN` if module or CLI updates hit the API rate limit.

Modules live in `modules/` beside the resolved executable. To change
this directory, export `ONEPLAN_MODULES_DIR` before installation and
during use. The installer and module commands also accept a one-time
`--modules-dir` override. The CLI searches `PATH` if the configured
module is absent from the directory.
