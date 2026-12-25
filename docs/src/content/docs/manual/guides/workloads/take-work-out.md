---
type: Guide
title: Take work out of a local workload
description: Get changes out of a local workload as a patch, and read them before anything on your Mac runs them.
tags: [afakt, security, workloads]
x-afakt-id: 01mamw1dbze0395ry7e1tpcyxy
x-afakt-guide-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T20:30:07Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Take work out of a local workload

The virtual machine keeps the code in a workload away from your Mac. That ends when you take the result out. A changed build script or editor setting runs with all your rights as soon as you build the code or open its folder. Even a commit can start a program.

Take out a patch, and read it before you use it. Treat it like a pull request from a stranger, also when a program that you trust wrote it: that program may have followed instructions from a file or package that it read.

## Before you start

- **Turn off clipboard access** for programs in your terminal's settings. `afakt` passes on what a command prints without a filter, and some terminals let that text change your clipboard. In tmux, `set -s set-clipboard off` does this.
- **Commit your own work.** [`create --repo`](../../reference/commands/afakt/afakt-workload-create.1.md#options) copies only the checked-out commit, without its history. Ignored files, uncommitted changes, and `.git/config` stay on your Mac. A secret that's in the checked-out commit itself still goes along.

## Copy a repository in

Run all steps in one terminal, in your repository. The image needs `sh` and `git`. afakt's own image has both.

```sh
cd "$(git rev-parse --show-toplevel)"
out=$(mktemp -d)
start=$(git rev-parse HEAD)
tree=$(git rev-parse "$start^{tree}")
id=$(afakt workload create --local --repo .)
```

Check that the commit ID printed on standard error matches `$start`. The copy has a different commit ID, though its tree ID matches `$tree`. `out` holds the patch and the review clone.

## Get the patch

1. Write everything that changed since `$tree` into a file, with the commits made in the workload:

   ```sh
   afakt workload exec --local "$id" -- \
     sh -c 'git add -A && git diff --cached --binary --ignore-submodules=none "$1"' \
     sh "$tree" >"$out/work.patch"
   ```

2. Apply it in a new clone checked out at `$start`. This runs nothing from the patch:

   ```sh
   git clone -q --no-checkout . "$out/review"
   git -C "$out/review" checkout -q --detach "$start"
   git -C "$out/review" apply --index "$out/work.patch"
   ```

Stop on error. Ignored files, nested repositories, submodules, and any files matched by ignore rules that the change added stay out of the patch, so look out for them before you trust what remains.

Don't fetch or clone from the workload's repository on your Mac, and don't copy its `.git` folder. Its settings can name programs that Git then starts.

## Read it

Before you're done here, don't build or commit anything in the clone, and don't open it in an editor or a coding agent.

1. List the files:

   ```sh
   git -C "$out/review" --no-pager diff --cached --stat --summary --ignore-submodules=none
   ```

2. Look first at what runs by itself or changes how something runs:

   - settings for Git hooks, editors, shells, and coding agents, such as `.pre-commit-config.yaml`, `.vscode/`, `.envrc`, `mise.toml`, `.claude/`, and `AGENTS.md`
   - build files, test setup, CI workflows, and the lists and lock files of dependencies
   - `create mode 100755`, a new program, and `create mode 120000`, a new symbolic link
   - `create mode 160000`, a folder with a repository of its own. The patch doesn't contain its files

3. Read the whole patch, with control characters made visible:

   ```sh
   git -C "$out/review" diff --cached --text --no-ext-diff --no-textconv --ignore-submodules=none |
     LC_ALL=C cat -v | less
   ```

   `^[` is the start of a terminal sequence, which has no place in most source code. Accented letters and emoji show up as `M-` and other characters. `--text` also shows files that the patch marks as binary, because a line in `.gitattributes` can hide a script that way.

A program in the workload can claim that its tests passed. Run them yourself, after you have read the change.

## Use it

Once you agree with every change, apply the patch in your repository. Then delete the folder with the patch and the clone:

```sh
git apply --index "$out/work.patch"
rm -rf "$out"
```

If something looks wrong, delete that folder and the workload. Nothing from the patch has run on your Mac.

## See also

- [Storage in a local workload](../../explanation/workloads/storage.md)
- [afakt-workload-exec(1)](../../reference/commands/afakt/afakt-workload-exec.1.md)
- [Threat model of local workloads](../../../knowledge/engineering/security/threat-model/index.md)
