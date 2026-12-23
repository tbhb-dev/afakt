---
type: CLI Reference
title: afakt-workload-exec(1)
sidebar:
  label: afakt workload exec
  order: 6.2
description: Run a command in a workload and return its exit status.
tags: [afakt, cli, workloads]
status: stable
updated: "2026-12-23"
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
afakt workload exec --local [-i] ID -- COMMAND [ARG...]
```

## Description

Runs `COMMAND` in the workload's container and waits for it to finish. Its standard output and standard error go to those of `exec`. A workload whose main process has ended takes no more commands.

`exec` needs a running workload. A lost workload can't run one, and the error names the `delete` command that removes it. A workload that's still booting can't either, so try again after it starts. See [afakt-workload-delete(1)](afakt-workload-delete.1.md).

A running workload can stop answering for a while, such as when your Mac is under heavy load. `exec` waits up to 10 seconds for it, then fails and says that the workload is running and doesn't answer. The workload keeps running, so try again later. A workload runs at most 16 calls at once, so a busy one gives the same error.

`COMMAND` runs directly, without a shell. To use pipes, variables, or redirection inside the workload, run `sh -c`.

The command doesn't receive your environment variables. It reads an empty input unless you give `-i`.

An interrupt (`Ctrl+C`) or a `SIGTERM` to `exec` goes to `COMMAND`. If the command hasn't ended after 3 seconds, `exec` kills it. A second signal kills it at once.

## Arguments

`ID`
: The ID that `afakt workload create` printed.

`COMMAND`, `ARG`
: The program to run and its arguments. Put `--` before them, so that `afakt` doesn't read their options as its own.

## Options

`--local`
: Run the workload on this Mac, without a server. Required.

`-i`, `--interactive`
: Pass your standard input to the command. The command's input ends when yours does.

## Exit status

`exec` returns the exit status of `COMMAND`. A command killed by a signal returns 128 plus the signal number.

`exec` also returns 1 when it can't run the command, such as when the workload or the program doesn't exist, or the workload's main process has ended. After an interrupt or `SIGTERM`, it returns 2.

## Examples

Show the kernel version:

```sh
afakt workload exec --local "$id" -- uname -r
```

Use a shell inside the workload:

```sh
afakt workload exec --local "$id" -- sh -c 'ls / | wc -l'
```

Send a file to a command in the workload:

```sh
afakt workload exec -i --local "$id" -- sha256sum <notes.txt
```

## See also

[afakt-workload(1)](afakt-workload.1.md), [afakt-workload-shell(1)](afakt-workload-shell.1.md)
