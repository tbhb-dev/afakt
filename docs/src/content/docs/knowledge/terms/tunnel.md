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
updated: "2026-12-31"
---

Each tunnel is an HTTP/2 stream of its own, so a slow reader only stops that one. In the guest's [HTTP API](../engineering/architecture/workloads/vm-control-api.md), the proxy opens them, one for each direction of a task or of a program's connection. In the programs in use, the guest opens them on the [guest-supervisor connection](guest-supervisor-connection.md): two for each task with a `POST`, and a `CONNECT` stream for a network connection out of the guest. Today that gets to a public address, or to the model of a workload with an [LLM profile](llm-profile.md). afakt also plans streams for port connections, file transfers, and ACP relays. The proxy is to open tunnels on the [proxy-server connection](proxy-server-connection.md).
