---
type: CLI Reference
title: afakt-workload-shell(1)
sidebar:
  label: afakt workload shell
  order: 6.3
description: Open an interactive shell in a workload.
tags: [afakt, cli, workloads]
status: stable
updated: "2026-12-25"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-24T15:05:21Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-workload-shell(1)

## Name

afakt-workload-shell - open an interactive shell in a workload

## Synopsis

```text
afakt workload shell --local ID
```

## Description

Opens a login shell in the workload's container and connects it to your terminal. Ahead of the first prompt, it prints `/.afakt/info/network.md`, which says what the workload can reach on the network, if the VM image writes that file. The shell starts in `/workspace`. The workload keeps running after you leave the shell. A workload whose main process has ended can't open one.

`shell` needs a running workload. A lost workload can't run one, and the error gives the reason, if afakt knows it, and the `delete` command that removes it. While the images download, `shell` fails with `still booting`, so try again later. While the virtual machine boots, `shell` waits up to 60 seconds for it. See [afakt-workload-delete(1)](afakt-workload-delete.1.md).

A running workload can stop answering for a while, such as when your Mac is under heavy load. `shell` waits up to 60 seconds for an answer. Then it fails and says that the workload is running and doesn't answer. The workload keeps running, so try again later. Press Ctrl-C to stop waiting earlier.

If you close the terminal, the shell and what runs in it stay in the workload. To end the shell, type `exit` instead.

To leave a shell that doesn't answer, press Ctrl-P and then Ctrl-Q. `shell` returns within a second and puts your terminal back. It also ends the shell in the workload, and confirms that with `killed the command in the workload`. A workload that doesn't answer within half a second gets another message, `the command may still be running in the workload`, because the shell can then stay. The keys work at any time, also while the shell answers. A program in the shell never gets a Ctrl-Q right after a Ctrl-P, but Ctrl-P alone reaches it at once. After a large paste into a shell that hangs, `shell` may not see the keys.

A `SIGTERM` to `afakt` ends the shell too. Either way, other programs that the shell started can stay.

Ctrl-C or a `SIGTERM` before the shell has opened also kills it, [as for a command of `exec`](afakt-workload-exec.1.md#interrupts-and-disconnects).

Standard input must be a terminal. In a script, use [`afakt workload exec`](afakt-workload-exec.1.md) instead.

When you resize the window, programs in the shell get the new size.

## Arguments

`ID`
: The ID that `afakt workload create` printed.

## Options

`--local`
: Run the workload on this Mac, without a server. Required.

## Exit status

`shell` returns the exit status of the shell. It also returns 1 when it can't open one, such as when the workload doesn't exist or doesn't answer for 60 seconds, its main process has ended, or standard input isn't a terminal. If an interrupt arrives before the shell opens, a `SIGTERM` arrives at any time, or you leave with Ctrl-P and Ctrl-Q, it returns 2.

`125`
: The shell can't start, because a program in the workload has removed the permission to enter `/workspace`. A line from [afakt-launch(8)](afakt-launch.8.md) on standard error says so.

`127`
: The shell can't start, because `/workspace` doesn't exist. A line from [afakt-launch(8)](afakt-launch.8.md) on standard error says so.

`137`
: The shell ended with status 137. This happens if the main process ends and takes the shell with it. `shell` checks for the main process's exit record for up to one second. If it finds the record, it reports the main process's status on standard error.

## Examples

```sh
afakt workload shell --local "$id"
```

## Environment

`TERM`
: The terminal type, passed to the shell. Without it, the shell gets `dumb`.

## See also

[afakt-workload(1)](afakt-workload.1.md), [afakt-workload-exec(1)](afakt-workload-exec.1.md)
