---
type: CLI Reference
title: afakt-worker-cordon(1)
sidebar:
  label: afakt worker cordon
  order: 5.4
description: Close a worker to new workloads.
tags: [afakt, cli]
status: stable
updated: "2026-12-29"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-sonnet-5-6
    at: "2026-12-29T21:14:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-worker-cordon(1)

## Name

afakt-worker-cordon - close a worker to new workloads

## Synopsis

```text
afakt worker cordon NAME
```

## Description

Marks a worker as taking no new workloads, for example before you work on its computer. `NAME` is the worker's name or its ID. Run the command on the computer of the [server](afakt-server-start.1.md#description), as the server's user. [`afakt worker list`](afakt-worker-list.1.md) then shows `cordoned` under `SCHEDULING`, and [`afakt worker uncordon`](afakt-worker-uncordon.1.md) opens the worker again.

What runs on the worker goes on, and its readiness doesn't change. The mark stays when the worker or the server restarts.

> [!IMPORTANT]
> Until the server chooses workers, a launch that specifies this worker still runs there.

The command looks up `NAME` once, and then changes that ID only, so it never closes a new worker that has taken the name. If the worker changed meanwhile, it reads the same ID again and tries once more. Cordoning a closed worker is no error.

A removed worker that still runs registers again as a new one, which is open.

## Exit status

`0`
: Success: `afakt worker list` shows `cordoned` for the worker. Help ends this way too.

`1`
: The command didn't close the worker. `worker-not-found` means that no worker has this name or ID, or somebody else removed it meanwhile. With `revision-mismatch`, the worker changed twice while the command ran, so run it again. A `workers-unavailable` error comes from a server that lacks [the direct connection to PostgreSQL](afakt-server-start.1.md#description).

`2`
: You interrupted the command. The server may have closed the worker already, so check with `afakt worker list`.

## Examples

```sh
afakt worker cordon studio
```

## See also

[afakt-worker(1)](afakt-worker.1.md), [afakt-worker-list(1)](afakt-worker-list.1.md), [afakt-worker-uncordon(1)](afakt-worker-uncordon.1.md)
