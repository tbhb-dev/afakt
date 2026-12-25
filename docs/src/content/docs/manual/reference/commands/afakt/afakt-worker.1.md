---
type: CLI Reference
title: afakt-worker(1)
sidebar:
  label: afakt worker
  order: 4
description: Start the afakt worker.
tags: [afakt, cli]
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

# afakt-worker(1)

## Name

afakt-worker - start the afakt worker

## Synopsis

```text
afakt worker [OPTION...]
afakt worker start [OPTION...]
```

## Description

`afakt worker` on its own does the same as [`afakt worker start`](afakt-worker-start.1.md) and takes the same options.

## Commands

[`afakt worker start`](afakt-worker-start.1.md)
: Start the afakt worker.

## Options

`--port`, `--name`, `--temporal-address`, `--temporal-namespace`, `--postgres-url`, `--nats-url`, `--no-user-config`
: Described in [afakt-worker-start(1)](afakt-worker-start.1.md#options).

## See also

[afakt(1)](afakt.1.md), [afakt-worker-start(1)](afakt-worker-start.1.md)
