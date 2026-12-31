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

afakt's design has no control stream. The guest [serves an HTTP API](../engineering/architecture/workloads/vm-control-api.md) on the connection that it opens, and the host sends each request on its own. The programs in use still have one. On the [guest-supervisor connection](guest-supervisor-connection.md), the guest opens `POST /v1/control`, and both sides send JSON-RPC 2.0 messages on it. The control socket is something else, the supervisor's private Unix socket on the host.
