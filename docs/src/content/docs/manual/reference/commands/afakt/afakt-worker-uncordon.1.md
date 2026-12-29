---
type: CLI Reference
title: afakt-worker-uncordon(1)
sidebar:
  label: afakt worker uncordon
  order: 5.5
description: Open a worker to new workloads again.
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

# afakt-worker-uncordon(1)

## Name

afakt-worker-uncordon - open a worker to new workloads again

## Synopsis

```text
afakt worker uncordon NAME
```

## Description

Takes back [`afakt worker cordon`](afakt-worker-cordon.1.md), so that the worker takes new workloads again. `NAME` is the worker's name or its ID. Run the command on the computer of the [server](afakt-server-start.1.md#description), as the server's user. [`afakt worker list`](afakt-worker-list.1.md) then shows `-` under `SCHEDULING`.

The command looks up `NAME` once, and then changes that ID only. If the worker changed meanwhile, it reads the same ID again and tries once more. Opening an open worker is no error.

## Exit status

`0`
: Success: `afakt worker list` shows `-` for the worker. Help ends this way too.

`1`
: The command didn't open the worker. `worker-not-found` means that no worker has this name or ID, or somebody else removed it meanwhile. With `revision-mismatch`, the worker changed twice while the command ran, so run it again. A `workers-unavailable` error comes from a server that lacks [the direct connection to PostgreSQL](afakt-server-start.1.md#description).

`2`
: You interrupted the command. The server may have opened the worker already, so check with `afakt worker list`.

## Examples

```sh
afakt worker uncordon studio
```

## See also

[afakt-worker(1)](afakt-worker.1.md), [afakt-worker-cordon(1)](afakt-worker-cordon.1.md), [afakt-worker-list(1)](afakt-worker-list.1.md)
