---
type: CLI Reference
title: afakt-workload-exec(1)
sidebar:
  label: afakt workload exec
  order: 6.2
description: Run a command in a workload and return its exit status.
tags: [afakt, cli, workloads]
status: stable
updated: "2026-12-22"
generated:
  - role: generated
    harness: claude-code:2.1.354
    model: anthropic:claude-opus-5-6
    surface: cli
    at: "2026-12-22T16:10:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-workload-exec(1)

## Name

afakt-workload-exec - run a command in a workload

## Synopsis

```text
afakt workload exec --local ID -- COMMAND [ARG...]
```

## Description

Runs `COMMAND` in the workload's container and waits for it to finish. Its standard output and standard error go to those of `exec`.

`exec` needs a running workload. A lost workload can't run one, and the error names the `delete` command that removes it. A workload that's still booting can't either, so try again after it starts. See [afakt-workload-delete(1)](afakt-workload-delete.1.md).

`COMMAND` runs directly, without a shell. To use pipes, variables, or redirection inside the workload, run `sh -c`.

The command doesn't receive your environment variables or your standard input. A command that waits for input, such as `cat` with no arguments, never finishes.

Interrupting `exec` stops waiting, but the command keeps running in the workload.

## Arguments

`ID`
: The ID that `afakt workload create` printed.

`COMMAND`, `ARG`
: The program to run and its arguments. Put `--` before them, so that `afakt` doesn't read their options as its own.

## Options

`--local`
: Run the workload on this Mac, without a server. Required.

## Exit status

`exec` returns the exit status of `COMMAND`. A command killed by a signal returns 128 plus the signal number.

`exec` also returns 1 when it can't run the command, such as when the workload or the program doesn't exist, and when you interrupt it.

## Examples

Show the kernel version:

```sh
afakt workload exec --local "$id" -- uname -r
```

Use a shell inside the workload:

```sh
afakt workload exec --local "$id" -- sh -c 'ls / | wc -l'
```

## See also

[afakt-workload(1)](afakt-workload.1.md), [afakt-workload-shell(1)](afakt-workload-shell.1.md)
