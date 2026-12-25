---
type: CLI Reference
title: afakt-workload(1)
sidebar:
  label: afakt workload
  order: 6
description: Create, use, list, view, and delete workloads.
tags: [afakt, cli, workloads]
status: stable
updated: "2026-12-25"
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
afakt workload create --local [--image REF] [--llm-profile NAME] [--repo PATH] [--allow-private ADDRESS:PORT]... [-- COMMAND [ARG...]]
afakt workload run --local [--image REF] [--llm-profile NAME] [--allow-private ADDRESS:PORT]... [--rm] -- COMMAND [ARG...]
afakt workload exec --local [-i] ID -- COMMAND [ARG...]
afakt workload shell --local ID
afakt workload list --local
afakt workload view --local ID
afakt workload delete --local ID
```

## Description

A workload is a small Linux virtual machine with one container in it. By default the container runs afakt's Alpine Linux image. The `--image` option selects another public image, which needs `/bin/sh` (and `sleep` when you run `create` without a command). Its main process is the command that you give `create` or `run`, and without one the workload keeps running until you delete it. A workload from `create` runs on after the terminal that created it closes. The program that runs its virtual machine stops a command from `run` then, as [`afakt workload run`](afakt-workload-run.1.md) describes. If that program ends before the main process does, the workload is `lost`. You can't run commands in it, and its files stay until you delete it. You can run more than one workload at a time.

Workloads run on macOS only, and every command requires `--local`. No worker takes part. A workload with an LLM profile needs the [afakt server](afakt-server-start.1.md) for its model requests.

Inside the container:

User
: Commands run as user 1000 instead of root. In the Alpine image, that user is `agent`, with the home folder `/home/agent`.

Working folder
: Commands from `exec` and `shell` start in `/workspace`. The main process of `create` and `run` starts in the image's working folder.

Tools
: The Alpine image has bash and Git.

Files
: `/workspace`, `/tmp` and the home folder `/home/agent` are writable, and [Storage](../../../explanation/workloads/storage.md#where-commands-can-write) says how much room each has. Without `--repo`, a new workload has an empty `/workspace`. Deleting the workload deletes its files.

Network
: Programs in a local workload can make TCP connections to the public internet. By default, afakt refuses private networks, loopback, link-local, shared (`100.64.0.0/10`), multicast, special-purpose ranges, and the Mac's own addresses and networks. Pass `--allow-private ADDRESS:PORT` to [`create`](afakt-workload-create.1.md#options) or [`run`](afakt-workload-run.1.md#options) to let one workload connect to a specific private IPv4 address and port (RFC 1918), except the Mac's own addresses. With an LLM profile, programs can connect to `llm.afakt.internal` on port 443, and the afakt server passes their requests to the model. afakt refuses other internal names.

Model
: With `--llm-profile`, each command gets the variables for its provider. For Claude Code (`NAME`), `ANTHROPIC_BASE_URL` is `https://llm.afakt.internal`, `CLAUDE_CODE_OAUTH_TOKEN` is a placeholder, and `NODE_EXTRA_CA_CERTS` names the certificate that programs have to trust for that address. For Codex (`codex:NAME`), `CODEX_CA_CERTIFICATE` names that certificate, and the agents' image supplies Codex's settings and inert sign-in file. For `agy` (`agy:NAME`), `CLOUD_CODE_URL` is `https://llm.afakt.internal`, `USER_INFO_OVERRIDE_URL` is that address with `/oauth2/v2/userinfo`, and `AGY_CA_CERT` names the same certificate. The agents' image supplies `agy`'s settings and placeholder sign-in, though the server doesn't forward `agy` requests yet. The credential stays on the Mac.

  A log on the Mac, [`ID.model.log`](#files), shows the connections to the model, and the reason when afakt refused one. It has no requests or answers, and you don't see a lookup of another name or a connection to another address there, because these already fail in the virtual machine. In 10 minutes, connections to the model get at most 100 lines, and so do all others. In the next line of the same kind, `unlogged` counts the ones without a line. If no such line follows, you can't tell that some are missing. The file never grows past 10 MiB. [Files](#files) says how long it stays.

  A `server-hangs` line marks a model request that failed when the server stopped answering. These lines count toward the 10 MiB cap and are outside the limits on connection entries.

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

At most 64 commands and shells can be open in a workload at a time. One more fails with `too many commands are open`. A command whose terminal closed or whose `afakt` crashed doesn't count.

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
: Supervisor logs. If a download of an image needed more than one try, the workload's log starts with the reason. When an address rule or an internal name refuses a TCP connection, the supervisor writes a warning line here before refusing the guest: `WARN refused a connection of the guest name=HOST port=PORT protocol=tcp rule="RULE" reason="..."` (prefixed with the timestamp). Each rule logs at most 1,000 different targets. On target 1,001, it writes one line saying that the rule's list is full, and then nothing more for that rule. Run [`afakt workload view --local ID`](afakt-workload-view.1.md) and read `Log` for the exact path. `delete` and `run --rm` remove a workload's log too. Run again without `--rm` to keep it. After a failed start, the log stays as `ID.failed.log`, where `ID` is the name that the workload's folder had. afakt keeps the last 5 of these, and `delete` doesn't remove them. They can hold what the virtual machine said about the failure. If you select a workload folder, they're in its `local/` subfolder.

`~/Library/Logs/dev.afakt/ID.model.log`
: The log of a workload's connections, if it has an LLM profile. Here `ID` is the name that the workload's folder had. `delete` keeps the log. `create` and `run` with an LLM profile remove the oldest logs of deleted workloads once those take more than 1 GB in total. Each file counts at least 4 KiB. A workload that still exists keeps its log. Copy a log that you need for longer.

`~/Library/Caches/dev.afakt/`
: Downloaded images, and under `images/` the read-only disk of each container image. [`create`](afakt-workload-create.1.md) and `run` keep this folder under 50 GB.

`afakt-workload`
: The program that runs each virtual machine. It must be in the same folder as `afakt`.

## Before you upgrade on macOS

Save any files you need from your `running` local workloads, then delete all local workloads with `afakt workload delete`. After the upgrade, afakt doesn't read the old folders, so you can remove `~/.local/state/afakt/workloads` or `$XDG_STATE_HOME/afakt/workloads` by hand.

## See also

[afakt(1)](afakt.1.md), [When something fails](../../../guides/when-something-fails.md)
