---
type: CLI Reference
title: afakt-worker(1)
sidebar:
  label: afakt worker
  order: 4
description: Start the afakt worker, and see the workers that the server knows.
tags: [afakt, cli]
status: stable
updated: "2026-12-29"
generated:
  - role: generated
    harness: claude-code:2.1.354
    model: anthropic:claude-opus-5-6
    surface: cli
    at: "2026-12-22T16:10:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-worker(1)

## Name

afakt-worker - start the afakt worker, and see the workers that the server knows

## Synopsis

```text
afakt worker [OPTION...]
afakt worker start [OPTION...]
afakt worker label NAME KEY=VALUE... KEY-...
afakt worker list [OPTION...]
afakt worker cordon NAME
afakt worker uncordon NAME
afakt worker remove NAME [OPTION...]
```

## Description

`afakt worker` on its own does the same as [`afakt worker start`](afakt-worker-start.1.md) and takes the same options. Only those two run a worker. The others send their requests to the server on this computer.

## Commands

### Run a worker

[`afakt worker start`](afakt-worker-start.1.md)
: Start the afakt worker.

### Manage workers

[`afakt worker cordon`](afakt-worker-cordon.1.md)
: Close a worker to new workloads.

[`afakt worker label`](afakt-worker-label.1.md)
: Set or remove the labels of a worker.

[`afakt worker list`](afakt-worker-list.1.md)
: List the workers that the server knows.

[`afakt worker remove`](afakt-worker-remove.1.md)
: Remove a worker that doesn't come back.

[`afakt worker uncordon`](afakt-worker-uncordon.1.md)
: Open a worker to new workloads again.

## Workers that join with a token

A worker on another computer joins the server with a token. Until `afakt-next` replaces `afakt`, only `afakt-next` creates one, with [`afakt-next worker token create`](afakt-next-worker-token-create.1.md).

## Options

`--port`, `--name`, `--temporal-address`, `--temporal-namespace`, `--postgres-url`, `--nats-url`, `--no-user-config`
: Described in [afakt-worker-start(1)](afakt-worker-start.1.md#options).

## Security notes

A named worker stores prompts and answers in the workflow history of Temporal in readable form: for 24 hours after a run ends with the built-in Temporal server (only until a restart if the server has no folder for data), or for the namespace's retention period with an external one. Never put a secret into a prompt.

Anyone who can write to a worker's queue starts an agent on that host with the server's LLM profiles. The built-in Temporal listens only on loopback (`127.0.0.1`) with no sign-in (`tbhb-dev/afakt#1391`), and the OpenSSH forward exposes it on the worker's loopback address. Temporal doesn't check the caller today, so any account on either computer can start runs and read prompts and answers. Use only computers where you trust every account.

## See also

[afakt(1)](afakt.1.md), [afakt-worker-cordon(1)](afakt-worker-cordon.1.md), [afakt-worker-label(1)](afakt-worker-label.1.md), [afakt-worker-list(1)](afakt-worker-list.1.md), [afakt-worker-remove(1)](afakt-worker-remove.1.md), [afakt-worker-start(1)](afakt-worker-start.1.md), [afakt-worker-uncordon(1)](afakt-worker-uncordon.1.md)
