---
type: CLI Reference
title: afakt-workload-run(1)
sidebar:
  label: afakt workload run
  order: 6.15
description: Run a command in a new workload and return its exit status.
tags: [afakt, cli, workloads]
status: stable
updated: "2026-12-22"
generated:
  - role: generated
    harness: claude-code:claude
    model: anthropic:claude-sonnet-5-6
    surface: sdk-cli
    at: "2026-12-22T23:45:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-workload-run(1)

## Name

afakt-workload-run - run a command in a new workload

## Synopsis

```text
afakt workload run --local [-i] [--rm] -- COMMAND [ARG...]
```

## Description

Creates a workload with `COMMAND` as its main process, as `create` does, and waits for the command to end. What the command prints on standard output and standard error goes to those of `run`, separately and from the start.

Without `--rm`, the workload's ID goes to standard error before the command's output. The workload and its files stay after the command ends, until you delete them.

With `--rm`, `run` deletes the workload after the command ends, however it ended.

`run` doesn't give the command a terminal.

### Interrupts and disconnects

A first interrupt (`Ctrl+C`) or `SIGTERM` to `run` goes to the command, and `run` keeps waiting. After a `SIGTERM`, `run` also kills a command that hasn't ended 10 seconds later. A second signal stops the wait, and the command is stopped as after a disconnect. With `--rm`, the second signal deletes the workload at once.

The command is the first process in its container, so it ignores a signal that it doesn't handle. A `sleep` doesn't end on `Ctrl+C`, while a shell script that traps `INT` does.

If `run` is gone before the command ends, the command is stopped. That happens when you close the terminal, when `afakt` is killed, or when the connection to it is lost. The command gets `TERM`, and `KILL` 10 seconds later. With `--rm`, the workload is then deleted. Without it, the workload stays with its files. This differs from `docker run`, which leaves the container running.

## Arguments

`COMMAND`, `ARG`
: The main process and its arguments, run without a shell. Put `--` before them. The limits are those of [`create`](afakt-workload-create.1.md).

## Options

`--local`
: Run the workload on this Mac, without a server. Required.

`-i`, `--interactive`
: Pass your standard input to the command. The command's input ends when yours does. Without it, the command reads an empty input.

`--rm`
: Delete the workload and its files after the command ends.

## Exit status

`run` returns the exit status of `COMMAND`. A command killed by a signal returns 128 plus the signal number.

`2`
: A second interrupt stopped the wait, or an interrupt arrived before the command started.

`125`
: `afakt` failed. For example, the workload didn't start, someone deleted it, or the command line is wrong.

`126`
: The command can't be executed.

`127`
: The command isn't found.

## Known limits

- The workload keeps everything that the command prints in its memory. A command that prints without end fills it, and the workload fails. No command limits or reads this log yet.
- With `-i`, input stops reaching the command after 1 hour.
- If you kill `afakt` before the virtual machine's program starts, for example while the images download, the workload's folder stays, even with `--rm`.

## Examples

Run a command and keep nothing:

```sh
afakt workload run --local --rm -- sh -c 'echo hi; exit 7'
```

Send a file to a command:

```sh
afakt workload run --local --rm -i -- sha256sum <notes.txt
```

## See also

[afakt-workload(1)](afakt-workload.1.md), [afakt-workload-create(1)](afakt-workload-create.1.md), [afakt-workload-delete(1)](afakt-workload-delete.1.md)
