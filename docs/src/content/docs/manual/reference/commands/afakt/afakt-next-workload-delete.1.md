---
type: CLI Reference
title: afakt-next-workload-delete(1)
description: Delete a workload through the server, with every file that its worker holds for it.
sidebar:
  label: afakt-next workload delete
  order: 6.17
tags: [afakt, cli, workloads]
status: draft
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-sonnet-5-6
    at: "2026-12-31T08:45:00Z"
x-afakt-paths:
  - internal/modules/workloads/internal/cli/afakt/workload/delete/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-next-workload-delete(1)

## Name

afakt-next-workload-delete - delete a workload and its data

## Synopsis

```text
afakt-next --socket PATH workload delete ID
```

## Description

`delete` removes a workload through the server. A running workload stops first, without a grace period. Its worker then removes the workload's folder with the disks, the input, the output, and the records. This deletes the data in the workload, and you can't undo it.

The server keeps the workload's record and its copy of the output. `workload view` shows the workload as `Terminated`, and `workload list` leaves it out. On the worker's computer, the log of a failed start and the log of the guest's connections stay.

The server stores your request before anything happens. From then on, the workload doesn't get a new instance or a credential. A deletion goes through after a restart of the server or the worker, and once a worker that was off comes back. Files go only after the virtual machine ends and the server has the output. The server deletes a workload at once if a worker never claimed it.

On success, the command prints `ID (Terminated)`. You can run it again on a deleted workload, with the same answer.

After 15 seconds, the command says that the removal goes on until the server has the output, and returns 1. The server finishes the deletion by itself. Check it with `afakt-next workload view ID`.

The command also fails if someone removed the workload's worker before that worker confirmed the removal of the files. The error has the worker's ID, and says that the files may still be on its computer. `workload view` shows the workload as `Terminated`, and the server takes nothing more from that worker, so another `delete` fails the same way.

When the worker can't remove a file, the command fails with the path of what's left and the reason. Fix the cause, such as a permission, and run the same command again.

## Arguments

`ID`
: The workload's ID.

## Options

`--socket PATH`
: Give the absolute path of the server's Unix socket. You can also set `AFAKT_NEXT_SOCKET`.

`--json`
: Use JSON for afakt errors.

`--format FORMAT`
: Select `human`, `plain`, or `json` for afakt errors.

`--plain`
: Use plain text for afakt errors.

## Exit status

`0`
: afakt deleted the workload, or you asked for help.

`1`
: The command failed, the removal still runs after 15 seconds, or files stay or may stay on the worker's computer.

## Examples

```sh
afakt-next workload delete "$ID"
```
