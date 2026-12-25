---
type: CLI Reference
title: afakt-workload(1)
sidebar:
  label: afakt workload
  order: 6
description: Create, use, list, view, and delete workloads.
tags: [afakt, cli, workloads]
status: stable
updated: "2026-12-24"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-sonnet-5-6
    at: "2026-12-22T21:36:08Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-workload(1)

## Name

afakt-workload - create, use, list, view, and delete workloads

## Synopsis

```text
afakt workload create --local [--image REF] [-- COMMAND [ARG...]]
afakt workload run --local [--image REF] [--rm] -- COMMAND [ARG...]
afakt workload exec --local [-i] ID -- COMMAND [ARG...]
afakt workload shell --local ID
afakt workload list --local
afakt workload view --local ID
afakt workload delete --local ID
```

## Description

A workload is a small Linux virtual machine with one container in it. By default the container runs afakt's Alpine Linux image. The `--image` option selects another public image, which needs `/bin/sh` (and `sleep` when you run `create` without a command). Its main process is the command that you give `create` or `run`, and without one the workload keeps running until you delete it. A workload from `create` runs on after the terminal that created it closes. The program that runs its virtual machine stops a command from `run` then, as [`afakt workload run`](afakt-workload-run.1.md) describes. If that program ends before the main process does, the workload is `lost`. You can't run commands in it, and its files stay until you delete it. You can run more than one workload at a time.

Workloads run on macOS only, and every command requires `--local`. No server or worker takes part.

Inside the container:

User
: Commands run as user 1000 instead of root. They start in `/`. In the Alpine image, that user is `agent`, with the home folder `/home/agent`.

Tools
: The Alpine image has bash and Git.

Files
: `/workspace`, `/tmp` and the home folder `/home/agent` are writable, and [Storage](../../../explanation/workloads/storage.md#where-commands-can-write) says how much room each has. A new workload has an empty `/workspace`, and deleting the workload deletes its files.

Network
: There's no network access, so a command can't download anything.

When the main process ends, the workload is `exited`. Its virtual machine and files stay until you delete it, but `exec` and `shell` no longer work on it. Copy out the files that you need before then, because you can't read them afterwards. It stays `exited`, with its exit status, after a restart of the Mac.

If you lose the ID that `create` or `run` printed, `list` shows it again. `view` shows one workload in detail.

The program that runs a workload's virtual machine is its supervisor. It stops the virtual machine only when someone asks, when the virtual machine has ended, when the guest closes its connection, or when a command [still runs after its `run` has ended](afakt-workload-run.1.md#interrupts-and-disconnects). A guest that doesn't answer keeps running.

## Commands

[`afakt workload create`](afakt-workload-create.1.md)
: Create a workload and print its ID.

[`afakt workload run`](afakt-workload-run.1.md)
: Run a command in a new workload and wait for it.

[`afakt workload exec`](afakt-workload-exec.1.md)
: Run a command in a workload.

[`afakt workload shell`](afakt-workload-shell.1.md)
: Open an interactive shell in a workload.

[`afakt workload list`](afakt-workload-list.1.md)
: List the workloads on this Mac.

[`afakt workload view`](afakt-workload-view.1.md)
: Show one workload in detail.

[`afakt workload delete`](afakt-workload-delete.1.md)
: Stop a workload and delete its files.

## Known limits

A workload runs at most 15 commands and shells at a time, and a `run` that waits for its command counts as one. If its terminal closes or its `afakt` crashes, a command or shell still counts until it ends. Beyond the limit, `exec` and `shell` fail with `the output stream ended early`. Wait for a command to end, or type `exit` in a shell. If you can't do either, delete the workload.

## Examples

```sh
id=$(afakt workload create --local)
afakt workload exec --local "$id" -- sh -c 'echo hello > /workspace/greeting'
afakt workload exec --local "$id" -- cat /workspace/greeting
afakt workload delete --local "$id"
```

## Environment

`AFAKT_STORAGE_ASSETS`
: The folder for disks, your own image layout, and the state of running workloads. On a Mac, downloaded images stay in `~/Library/Caches/dev.afakt/`. Use the same value for every command on a workload. `create` closes this folder to other accounts, so don't choose one that you share.

`AFAKT_CONFIG`
: Use this file for [configuration](afakt.toml.5.md#files). The `assets` key in the `[storage]` table selects a workload folder when `AFAKT_STORAGE_ASSETS` is empty.

## Files

On macOS, afakt uses the folders below and ignores `XDG_*` variables. If you select a workload folder, afakt keeps the disks there and puts state and logs under its `local/` subfolder. Downloaded images stay in the cache.

`~/Library/Application Support/dev.afakt/`
: Disk templates for local workloads.

`~/Library/Application Support/dev.afakt/state/`
: Each workload's disks and boot records, including the control key.

`afakt/ID/control`
: The control socket under the directory that `getconf DARWIN_USER_TEMP_DIR` prints. Here `ID` is the workload's folder name under the state directory. Changing `TMPDIR` or the workload folder leaves this location unchanged. The supervisor restores a missing socket. Both folders under the temporary directory must belong to you and have mode `0700`.

`~/Library/Logs/dev.afakt/`
: Supervisor logs. If a download of an image needed more than one try, the workload's log starts with the reason. `delete` removes a workload's log too. After a failed start, the log stays as `ID.failed.log`, where `ID` is the name that the workload's folder had. afakt keeps the last 5 of these, and `delete` doesn't remove them. They can hold what the virtual machine said about the failure. If you select a workload folder, they're in its `local/` subfolder.

`~/Library/Caches/dev.afakt/`
: Downloaded images, and under `images/` the read-only disk of each container image. [`create`](afakt-workload-create.1.md) and `run` keep this folder under 50 GB.

`afakt-workload`
: The program that runs each virtual machine. It must be in the same folder as `afakt`.

## Before you upgrade on macOS

Save any files you need from your `running` local workloads, then delete all local workloads with `afakt workload delete`. After the upgrade, afakt doesn't read the old folders, so you can remove `~/.local/state/afakt/workloads` or `$XDG_STATE_HOME/afakt/workloads` by hand.

## See also

[afakt(1)](afakt.1.md)
