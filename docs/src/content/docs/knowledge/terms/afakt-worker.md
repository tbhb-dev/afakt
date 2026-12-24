---
type: Term
title: afakt worker
x-afakt-id: 01majrkvr5ev3rtbec665hh7sv
description: The process that takes a server's tasks from Temporal and carries them out on a host.
x-afakt-term-status: approved
tags: [programs]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

Today [`afakt worker`](../../manual/reference/commands/afakt/afakt-worker-start.1.md) only answers health checks: it doesn't connect to Temporal or run workloads. afakt plans to have it run the steps of agent launches, prepare workspaces, start workload supervisors, adopt them after a restart, and keep a local cache of Open Container Initiative (OCI) artifacts. The [building block view](../engineering/architecture/05-building-block-view.md) has the details.
