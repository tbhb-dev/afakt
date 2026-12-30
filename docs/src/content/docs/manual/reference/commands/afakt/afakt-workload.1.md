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
afakt workload run --local [--image REF] [--llm-profile NAME] [--allow-private ADDRESS:PORT]... [--rm] [-- COMMAND [ARG...]]
afakt workload exec --local [-i] ID -- COMMAND [ARG...]
afakt workload shell --local ID
afakt workload list --local
afakt workload view --local ID
afakt workload delete --local ID
```

## Description

A workload is a small Linux virtual machine with one container in it. By default the container runs afakt's Alpine Linux image. The `--image` option selects another public image, or [afakt's private image](afakt-workload-create.1.md#afakts-private-image). In it, [`shell`](afakt-workload-shell.1.md) needs `/bin/sh`, and uses `awk` and `id` to find the login shell in `/etc/passwd`. `create --repo` needs `sh` and `git`. The main process is the command that you give `create` or `run`, behind the image's `ENTRYPOINT` if it has one. Without a command, a workload from `create` keeps running until you delete it, while `run --image` runs the image's own command. A workload from `create` runs on after the terminal that created it closes. The program that runs its virtual machine stops a command from `run` then, as [`afakt workload run`](afakt-workload-run.1.md) describes. If that program ends before the main process does, the workload is `lost`. You can't run commands in it, and its files stay until you delete it. You can run more than one workload at a time.

Workloads run on macOS and on Linux amd64. Every command requires `--local`, and `--llm-profile` is available on macOS with the [afakt server](afakt-server-start.1.md). No worker takes part. A start from afakt's private image needs the server too, to download the image and to check who signed it. Other workloads don't use the server.

Inside the container:

User
: Commands run as user 1000 instead of root. In the Alpine image, that user is `agent`, with the home folder `/home/agent`. In an image without a user 1000, such as `python` or `golang`, `HOME` is `/`, where commands can't write. To give a command a writable home folder, put `env HOME=/workspace` in front of it.

Working folder
: Commands from `exec` and `shell` start in `/workspace`. The main process of `create` and `run` starts in the image's working folder, or in `/workspace` if the image names none or `/`.

Tools
: The Alpine image has bash, Git, and the certificates of public certificate authorities (CA roots), which programs need to check a website's certificate. It doesn't have curl, Node.js, or Python. Another image has to bring the programs that you want to use, and its own CA roots. Commands run as user 1000, so `apk add` and `apt-get install` fail, but a package manager can install a project's packages into `/workspace`.

Files
: `/workspace`, `/tmp` and the home folder `/home/agent` are writable, and [Storage](../../../explanation/workloads/storage.md#where-commands-can-write) says how much room each has. Without `--repo`, a new workload has an empty `/workspace`. Deleting the workload deletes its files.

Network
: Every port of every public address on the internet is open to a command over TCP. You don't have to set anything up, and an LLM profile doesn't change it. Connections to your computer and to private networks fail. No other computer can connect to the command. Pass `--allow-private ADDRESS:PORT` to [`create`](afakt-workload-create.1.md#options) or [`run`](afakt-workload-run.1.md#options) to let one workload connect to a specific private IPv4 address and port (RFC 1918), except your computer's own addresses. There's no network interface in the virtual machine. The guest catches each connection and hands it to the [supervisor](#description), which makes it from your computer and uses its routes, so on a virtual private network, a command can also connect to public addresses that only that network's users get to. [C14](../../../../knowledge/engineering/security/controls/public-addresses-only.md) lists what afakt refuses.

  Programs in a workload can send [everything that they can read](../../../../knowledge/engineering/security/threats/data-sent-out-by-a-guest.md) there to any public server, such as your files in `/workspace` and what you type. afakt doesn't check what they send.

  Inside the workload, each name lookup gets a made-up address that stands for the name, from `100.127.0.0/16` or `fd61:6661:6b74::/64`. Only when a program connects does the supervisor look the real address up, which means that a name that doesn't exist gets an address too. The connection to it then fails. A lookup of another record type, such as `TXT`, `MX`, or `SRV`, returns no records. In this name lookup, names under `localhost` don't exist, and neither do names under `afakt.internal`, except `llm.afakt.internal` with an LLM profile.

  A connection that the supervisor can't make opens and then resets, with an error such as `Connection reset by peer`. The program doesn't learn whether the name doesn't exist, the address isn't public, or the server didn't accept the connection. [The page about this fault](../../../../knowledge/engineering/faults/destination-unreachable.md) says what to do. If a program reports that a certificate isn't valid yet or has expired, see [A guest's clock is wrong](../../../../knowledge/engineering/faults/guest-clock-wrong.md).

  With or without an LLM profile, the supervisor writes a line to its log for a connection that it couldn't make, other than to the model, with the name or address, the port, and the reason. For a refusal by an address rule or an internal name, the line also has the rule's name. Only the first refusal of each target under a rule gets one, for at most 1,000 targets for each rule. [`afakt workload view --local ID`](afakt-workload-view.1.md) shows where that log is, and `delete` removes it.

  With a profile, a second log on the Mac, [`ID.model.log`](#files), has a line for each connection, to the model or to any other address, and the reason for each one that it couldn't make. A refusal by an address rule or an internal name is only in the supervisor's log. `ID.model.log` has no requests or answers. Only this log has the connections that the supervisor made. Neither log has a name lookup, or a connection that the workload itself resets at a [limit](#known-limits).

  In 10 minutes, the supervisor's log gets at most 100 lines for failures other than those refusals. `ID.model.log` gets at most 100 for the model, and 100 for all others. In the next line of the same kind, `unlogged` counts the ones without a line. If no such line follows, you can't tell that some are missing. `ID.model.log` never grows past 10 MiB. A `server-hangs` line there marks a model request that failed when the server stopped answering. These lines count toward the 10 MiB and are outside the limits on connection lines.

Model
: With `--llm-profile`, each command gets the variables for its provider. For Claude Code (`NAME`), `ANTHROPIC_BASE_URL` is `https://llm.afakt.internal`, `CLAUDE_CODE_OAUTH_TOKEN` is a placeholder, and `NODE_EXTRA_CA_CERTS` names the certificate that programs have to trust for that address. For Codex (`codex:NAME`), `CODEX_CA_CERTIFICATE` names that certificate, and the agents' image supplies Codex's settings and inert sign-in file. For `agy` (`agy:NAME`), `CLOUD_CODE_URL` is `https://llm.afakt.internal`, `USER_INFO_OVERRIDE_URL` is that address with `/oauth2/v2/userinfo`, and `AGY_CA_CERT` names the same certificate. The agents' image supplies `agy`'s settings and placeholder sign-in. The credential stays on the Mac, and only model requests go through the server: connections to public addresses also work while it's stopped.

  With an `agy` profile, afakt answers `POST /token` at `oauth2.googleapis.com:443` itself. It returns a placeholder valid for 3600 seconds and refuses other routes with a 404. This prevents other Google programs from signing in inside the workload. Workloads with other profiles use the ordinary network for token requests.

When the main process ends, the supervisor records its exit status. Then it asks the guest to save its disks, and stops the virtual machine even if the guest can't. In that case, [the last writes can be missing](../../../../knowledge/engineering/faults/last-save-fails.md). The files and the status stay until you delete the workload, unless you ran it with `--rm`. With a saved status, `list` and `view` still show the workload as `exited` after a restart. Without one, as on [a full disk](../../../../knowledge/engineering/faults/mac-disk-full.md), they show `lost`. `exec` and `shell` don't work on it anymore, and say that its main process has ended. Copy out the files that you need while the command still runs, because you can't read them afterwards.

If you lose the ID that `create` or `run` printed, `list` shows it again. `view` shows one workload in detail.

The supervisor also stops when someone asks or when the virtual machine ends on its own. If the guest closes its connection, the supervisor stops the virtual machine. A silent guest can keep running. If a command [still runs after `run` ends](afakt-workload-run.1.md#interrupts-and-disconnects), the supervisor first tries to end the command with a signal.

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
: List the workloads on this computer.

[`afakt workload view`](afakt-workload-view.1.md)
: Show one workload in detail.

[`afakt workload delete`](afakt-workload-delete.1.md)
: Stop a workload and delete its files.

## Known limits

At most 64 commands and shells can be open in a workload at a time. One more fails with `too many commands are open`. A command whose terminal closed or whose `afakt` crashed doesn't count.

The programs of a workload share these limits on connections:

- **64 open connections at a time,** and 64 new ones in any second. Connections to the model count too. One more resets at once.
- **Only TCP leaves the workload.** UDP to another computer fails, and so does `ping`. Name lookups work, because the workload answers them itself.
- **10 seconds** for the supervisor to look a name up and connect.
- **No end for an idle connection.** For such a limit, use the program's own setting. afakt does reset a connection whose program doesn't read for 2 minutes while data waits, or whose server doesn't read what the program sends for that long.
- **65,534 names** fit until the virtual machine stops. After that, a lookup of a new name fails with `SERVFAIL`.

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

## Workloads from the server

A [named worker](afakt-worker-start.1.md#description) keeps the workloads that come from its server in folders of their own. No command with `--local` reaches one of them, and `delete`, `exec`, `shell`, and `view` refuse its ID:

```text
workload "ID": it's a workload from the server, so --local commands don't reach it
```

`list --local` leaves them out. [The worker's page](afakt-worker-start.1.md#workloads-from-the-server) says how it runs them. Nobody can create such a workload yet.

## Files

On macOS, afakt uses the folders below and ignores `XDG_*` variables. If you select a workload folder, afakt keeps the disks there. State and logs are under its `local/` subfolder, or `managed/` for the workloads from the server. Downloaded images stay in the cache.

`~/Library/Application Support/dev.afakt/`
: Disk templates for local workloads.

`~/Library/Application Support/dev.afakt/state/`
: Each workload's disks and boot records, including the control key.

`~/Library/Application Support/dev.afakt/managed/`
: The same for each [workload from the server](#workloads-from-the-server), with the records of its start. Their logs are in `~/Library/Logs/dev.afakt/managed/`.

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

On Linux, the templates are in `$XDG_DATA_HOME/afakt/workloads/`, and workload state is in `$XDG_DATA_HOME/afakt/local/`. Logs go to `$XDG_STATE_HOME/afakt/`, and downloads go to `$XDG_CACHE_HOME/afakt/`. The socket is under `$XDG_RUNTIME_DIR/afakt/`, or `$XDG_STATE_HOME/afakt/run/` if there is no runtime directory. Workloads from the server have their state in `$XDG_DATA_HOME/afakt/managed/` and their logs in `$XDG_STATE_HOME/afakt/managed/`. Your own assets folder keeps the workload state and logs in its `local/` subfolder, and in `managed/` for the workloads from the server.

Linux needs the pinned static `cloud-hypervisor` beside `afakt-workload`, access to `/dev/kvm`, Bubblewrap with user namespaces, and Landlock ABI 8. The cache and workload data must share a file system.

## Before you upgrade on macOS

Save any files you need from your `running` local workloads, then delete all local workloads with `afakt workload delete`. After the upgrade, afakt doesn't read the old folders, so you can remove `~/.local/state/afakt/workloads` or `$XDG_STATE_HOME/afakt/workloads` by hand.

## See also

[afakt(1)](afakt.1.md), [When something fails](../../../guides/when-something-fails.md)
