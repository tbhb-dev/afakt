---
type: CLI Reference
title: afakt-server(1)
sidebar:
  label: afakt server
  order: 2
description: Start the afakt server.
tags: [afakt, cli]
status: stable
updated: "2026-12-25"
generated:
  - role: generated
    harness: claude-code:2.1.354
    model: anthropic:claude-opus-5-6
    surface: cli
    at: "2026-12-22T16:10:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-server(1)

## Name

afakt-server - start the afakt server

## Synopsis

```text
afakt server [OPTION...]
afakt server start [OPTION...]
```

## Description

`afakt server` on its own does the same as [`afakt server start`](afakt-server-start.1.md) and takes the same options. On `SIGHUP`, the server stops at the first moment without a counted API or model request.

## Commands

[`afakt server start`](afakt-server-start.1.md)
: Start the afakt server.

## Options

`--port`, `--temporal-address`, `--temporal-namespace`, `--postgres-url`, `--postgres-direct-url`, `--nats-url`, `--no-user-config`
: Described in [afakt-server-start(1)](afakt-server-start.1.md#options).

## See also

[afakt(1)](afakt.1.md), [afakt-server-start(1)](afakt-server-start.1.md)
