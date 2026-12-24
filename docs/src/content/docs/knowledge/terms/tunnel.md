---
type: Term
title: tunnel
x-afakt-id: 01majw4zxne40addaradjdsrwz
description: A separate stream for the bytes of one task, transfer, or network connection.
x-afakt-term-status: approved
tags: [connections]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-24"
---

afakt plans an HTTP/2 `POST` for each port connection or file transfer, and two for each task, one per direction. An ACP relay counts as a task. A slow reader then only stops its own stream. The guest agent opens them on the guest connection, and the proxy on the [supervisor connection](supervisor-connection.md). A network connection out of the guest uses a `CONNECT` stream instead. Today every call has a `yamux` stream of its own on the [guest connection](guest-connection.md). The [VM control API](../engineering/architecture/workloads/vm-control-api.md) has the frames and limits.
