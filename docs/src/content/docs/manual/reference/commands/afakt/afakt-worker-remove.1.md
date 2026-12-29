---
type: CLI Reference
title: afakt-worker-remove(1)
sidebar:
  label: afakt worker remove
  order: 5.2
description: Remove a worker that doesn't come back.
tags: [afakt, cli]
status: stable
updated: "2026-12-29"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-sonnet-5-6
    at: "2026-12-29T18:00:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-worker-remove(1)

## Name

afakt-worker-remove - remove a worker that doesn't come back

## Synopsis

```text
afakt worker remove NAME [--dry-run]
```

## Description

Removes a worker from the [server](afakt-server-start.1.md#description) on this computer, for example one whose computer never comes back. Its name is free at once, and [`afakt worker list`](afakt-worker-list.1.md) no longer shows it. `NAME` is the worker's name or its ID. Run the command on the server's computer, as the server's user.

If the server still has [workloads](../../../explanation/workloads/index.md) on the worker, the command lists them and removes nothing. Their disks are on that computer. An `exited` workload counts too, and a `terminated` or `lost` one doesn't. The list has each workload's ID, name, and state, up to 50 of them, and how many there are in total.

A worker that still runs registers again, with a new ID and without the labels that people gave it. To get rid of a computer, stop its worker first. Agent launches that the worker runs go on, because the server has no workload for them.

The command looks up `NAME` once, and then removes that ID. If the worker changed meanwhile, it reads the same ID again and tries once more. A new worker that has taken the name stays. The command doesn't ask for confirmation.

It prints the worker's name, ID, and the time of its last report.

## Options

`--dry-run`
: Show which worker the command would remove, and the workloads that the server has on it, and don't change anything.

## Exit status

`0`
: The command removed the worker, or `--dry-run` showed it.

`1`
: The command didn't remove the worker. With `worker-has-workloads`, the server still has workloads on it. `worker-not-found` means that no worker has this name or ID, or somebody else removed it meanwhile. With `revision-mismatch`, the worker changed twice while the command ran, so run it again. A `workers-unavailable` error comes from a server that lacks [the direct connection to PostgreSQL](afakt-server-start.1.md#description).

`2`
: You interrupted the command. The server may have removed the worker already, so check with `afakt worker list`.

## Examples

See which worker the name means, then remove it:

```sh
afakt worker remove studio --dry-run
afakt worker remove studio
```

## See also

[afakt-worker(1)](afakt-worker.1.md), [afakt-worker-list(1)](afakt-worker-list.1.md), [afakt-worker-start(1)](afakt-worker-start.1.md)
