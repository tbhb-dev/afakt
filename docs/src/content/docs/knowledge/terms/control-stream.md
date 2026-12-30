---
type: Term
title: control stream
x-afakt-id: 01majw4zxjetv8tpxv7dn31vgr
description: The stream on a guest or supervisor connection for control requests, replies, and notifications.
x-afakt-term-status: approved
tags: [connections]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-24"
---

It's one `POST /v1/control` with JSON-RPC 2.0 messages in both directions. The design has one on the [guest-supervisor connection](guest-supervisor-connection.md), and one of the same kind on the [supervisor-server connection](supervisor-server-connection.md). Today's guest-supervisor connection opens a stream for each call instead, and afakt doesn't open a control stream yet. It also isn't the control socket, the supervisor's private Unix socket on the host. See the [VM control API](../engineering/architecture/workloads/vm-control-api.md).
