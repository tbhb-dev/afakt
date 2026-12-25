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

Opens a login shell in the workload's container and connects it to your terminal. The workload keeps running after you leave the shell. A workload whose main process has ended can't open one.

`shell` needs a running workload. A lost workload can't run one, and the error gives the reason, if afakt knows it, and the `delete` command that removes it. While the images download, `shell` fails with `still booting`, so try again later. While the virtual machine boots, `shell` waits up to 60 seconds for it. See [afakt-workload-delete(1)](afakt-workload-delete.1.md).

A running workload can stop answering for a while, such as when your Mac is under heavy load. `shell` waits up to 60 seconds for an answer. Then it fails and says that the workload is running and doesn't answer. The workload keeps running, so try again later. Press Ctrl-C to stop waiting earlier.

If you close the terminal, the shell and what runs in it stay in the workload. To end the shell, type `exit` instead.

A `SIGTERM` to `afakt` kills the shell. Other programs that it started can stay.

Ctrl-C or a `SIGTERM` before the shell has opened kills it too. This can take 1 second, and a second signal ends it at once. The shell can still run afterward if the workload doesn't answer in that second, if both signals arrive at the same moment, or if your Mac is so busy that the request to open the shell arrives more than 0.1 seconds late.

Standard input must be a terminal. In a script, use [`afakt workload exec`](afakt-workload-exec.1.md) instead.

The shell keeps the size that your terminal had when it opened, so resizing the window has no effect inside it.

## Arguments

`ID`
: The ID that `afakt workload create` printed.

## Options

`--local`
: Run the workload on this Mac, without a server. Required.

## Exit status

`shell` returns the exit status of the shell. It also returns 1 when it can't open one, such as when the workload doesn't exist or doesn't answer for 60 seconds, its main process has ended, or standard input isn't a terminal. If an interrupt arrives before the shell opens, or a `SIGTERM` at any time, it returns 2. If the main process ends while the shell is open, the status is 137.

## Examples

```sh
afakt workload shell --local "$id"
```

## Environment

`TERM`
: The terminal type, passed to the shell. Without it, the shell gets `dumb`.

## See also

[afakt-workload(1)](afakt-workload.1.md), [afakt-workload-exec(1)](afakt-workload-exec.1.md)
