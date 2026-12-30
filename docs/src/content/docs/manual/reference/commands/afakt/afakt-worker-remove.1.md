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
afakt worker remove NAME [--force] [--dry-run] [--limit N]
```

## Description

Removes a worker from the [server](afakt-server-start.1.md#description) on this computer, for example one whose computer never comes back. Its name is free at once, and [`afakt worker list`](afakt-worker-list.1.md) no longer shows it. `NAME` is the worker's name or its ID. Run the command on the server's computer, as the server's user. It prints the worker's name, ID, and the time of its last report.

If the server still has [workloads](../../../explanation/workloads/index.md) on the worker, the command lists them and doesn't remove anything, unless you give `--force`. Their disks are on that computer. An `exited` workload counts too, and a `terminated` or `lost` one doesn't. The list has each workload's ID, name, and state.

A worker that still runs registers again, with a new ID. It loses its [cordon](afakt-worker-cordon.1.md) and the [labels](afakt-worker-label.1.md) that people gave it.

If you want to get rid of a computer, stop its worker first. An agent launch that runs on the worker goes on after the removal, and you don't get a prompt to confirm either form of the command.

With `--force`, each of those workloads becomes `lost`, with the reason `unconfirmed`, also one that's `terminating`:

- Its room on the worker is free, and you can give its name to a new workload.
- An outcome that the server already has stays. What the server hasn't received of an open output is missing from then on.
- The disks stay on the worker's computer, and the command names that computer. A virtual machine there may still run.

Each removal, with or without `--force`, also ends a start that waits for this worker and that the worker hasn't claimed. Such a start fails with `no-worker-fits`.

It removes the ID that it found. If the worker changed meanwhile, it reads the same ID again and tries once more. A new worker that has taken the name stays.

## Options

`--force`
: Remove the worker even if the server has workloads on it. The server marks them as `lost`.

`--dry-run`
: Show which worker the command would remove, and the workloads that the server has on it, and don't change anything. With `--force`, it shows what the server would lose.

`--limit N`
: List at most `N` workloads, or 30 without this option. When there are more, a note gives the total. This only shortens the list, and a removal still applies to every workload. No command shows this list again after a removal, so look at it with `--dry-run` first.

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

Remove a worker whose computer is gone, with the workloads that were on it:

```sh
afakt worker remove studio --force --dry-run
afakt worker remove studio --force
```

## See also

[afakt-worker(1)](afakt-worker.1.md), [afakt-worker-list(1)](afakt-worker-list.1.md), [afakt-worker-start(1)](afakt-worker-start.1.md)
