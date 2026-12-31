---
type: CLI Reference
title: afakt-next-worker-leave(1)
description: Make this computer's worker forget its server.
sidebar:
  label: afakt-next worker leave
  order: 5.7
tags: [afakt, cli, workloads]
status: draft
generated:
  - role: generated
    harness: claude-code:2.1.346
    model: anthropic:claude-sonnet-5-6
    at: "2026-12-31T06:40:00Z"
x-afakt-paths:
  - internal/modules/workloads/internal/cli/afakt/worker/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-next-worker-leave(1)

## Name

afakt-next-worker-leave - make this computer's worker forget its server

## Synopsis

```text
afakt-next worker leave [--new-key] [--yes] [--data-dir DIR]
```

## Description

Your computer's running worker forgets its server, once you've seen which one and said yes. Only `y` means yes. Workloads that run on the worker keep running until they end. The server still lists the worker until somebody removes it there.

A worker keeps its lasting key, so a later join to the same server gives the same worker. With `--new-key`, it forgets the key too, and a later join makes another worker.

An agent, a CI job, and a script without a terminal can't answer, and neither can a run with JSON or plain output. There, the command does nothing unless `--yes` says so. For a worker without a server, it only says that.

## Options

`--new-key`
: Forget the worker's lasting key too.

`--yes`
: Leave without asking.

`--data-dir DIR`
: The absolute folder of the running worker. You can also set `AFAKT_NEXT_STORAGE_ASSETS`, as for the worker itself.

`--json`, `--plain`, `--format FORMAT`
: How afakt writes its errors. `FORMAT` is `human`, `plain`, or `json`. Only `human` can ask, so pass `--yes` with the others.

`--socket PATH`
: The server's socket, which this command doesn't use.

## Exit status

`0`
: The worker has no server, or you asked for help.

`1`
: The command failed, and the error says why.

`2`
: You interrupted the command.

## Examples

```sh
afakt-next worker leave --new-key
```

## See also

[afakt-next-worker-join(1)](afakt-next-worker-join.1.md)
