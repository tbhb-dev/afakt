---
type: Term
title: control stream
x-afakt-id: 01majw4zxjetv8tpxv7dn31vgr
description: The stream for control requests, replies, and notifications on the guest-supervisor connection or the planned supervisor-server connection.
x-afakt-term-status: approved
tags: [connections]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-30T16:28:36Z"
updated: "2026-12-30"
---

On the [guest-supervisor connection](guest-supervisor-connection.md), the guest opens `POST /v1/control` after the supervisor accepts `POST /v1/hello`. All control calls share it. Both sides send JSON-RPC 2.0 messages. Command input and output, file transfers, and network tunnels use separate streams. afakt plans the same kind of stream for the [supervisor-server connection](supervisor-server-connection.md). The control socket is the supervisor's private Unix socket on the host. See the [VM control API](../engineering/architecture/workloads/vm-control-api.md).
