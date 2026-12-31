---
type: Term
title: control stream
x-afakt-id: 01majw4zxjetv8tpxv7dn31vgr
description: A retired word for the one stream of control messages between a guest and its host.
x-afakt-term-status: retired
tags: [connections]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-30T16:28:36Z"
updated: "2026-12-31"
---

Between a guest and its host, afakt's design has no control stream. Instead, the guest [serves an HTTP API](../engineering/architecture/workloads/vm-control-api.md) on the connection that it opens, and the host sends each request on its own. [RFC-0023](../rfcs/0023-spiffe-identities/tokens-and-routes.md#workload-api) decides that the [supervisor-server connection](supervisor-server-connection.md) has none either. Programs in use still have one between a guest and its host: on the [guest-supervisor connection](guest-supervisor-connection.md), the guest opens `POST /v1/control`, and both sides send JSON-RPC 2.0 messages on it. Don't confuse it with the control socket, the supervisor's private Unix socket on the host.
