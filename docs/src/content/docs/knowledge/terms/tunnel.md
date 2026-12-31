---
type: Term
title: tunnel
x-afakt-id: 01majw4zxne40addaradjdsrwz
description: A separate stream for the bytes of one task, transfer, or network connection.
x-afakt-term-status: approved
x-afakt-everyday-word: true
tags: [connections]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-24"
---

Each tunnel is an HTTP/2 stream of its own, so a slow reader only stops that one. On the [guest-supervisor connection](guest-supervisor-connection.md), the guest opens two for each task with a `POST`, one per direction. A network connection out of the guest uses a `CONNECT` stream instead. Today it gets to a public address, or to the model of a workload with an [LLM profile](llm-profile.md). afakt also plans a `POST` for each port connection or file transfer, and two for each ACP relay, which counts as a task. The proxy is to open tunnels on the [proxy-server connection](proxy-server-connection.md). The [VM control API](../engineering/architecture/workloads/vm-control-api.md) has the frames and limits.
