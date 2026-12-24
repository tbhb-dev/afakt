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
- **Commit your own work.** The steps here copy your last commit into the workload, with every commit before it. A secret that you committed once and deleted later goes along. Ignored files and changes that you haven't committed stay on your Mac, and so does `.git/config`.

## Copy a repository in

Run all steps in one terminal, in your repository, with a workload's ID in `id`. The image needs Git, which afakt's own image has.

```sh
cd "$(git rev-parse --show-toplevel)"
out=$(mktemp -d)
start=$(git rev-parse HEAD)
git bundle create -q - HEAD |
  afakt workload exec -i --local "$id" -- \
    sh -c 'cat >/tmp/in.bundle && git clone -q /tmp/in.bundle /workspace/repo'
```

The first line goes to the top of the repository, because Git would later apply only a part of the patch in a subfolder, without an error. In `out` is a new folder for the patch and the clone.

## Get the patch

1. Write everything that changed since `start` into a file, with the commits made in the workload:

   ```sh
   afakt workload exec --local "$id" -- \
     sh -c 'cd /workspace/repo && git add -A && git diff --cached --binary --ignore-submodules=none "$1"' \
     sh "$start" >"$out/work.patch"
   ```

2. Apply it in a new clone. This runs nothing from the patch:

   ```sh
   git clone -q . "$out/review"
   git -C "$out/review" apply --index "$out/work.patch"
   ```

Don't go on after an error. The patch leaves out ignored files, and the change can add ignore rules of its own. Files in nested repositories and submodules are missing too.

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
