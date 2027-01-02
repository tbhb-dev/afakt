---
type: Term
title: afakt worker
x-afakt-id: 01majrkvr5ev3rtbec665hh7sv
description: The process that runs a server's workloads on a host.
x-afakt-term-status: approved
tags: [programs]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T01:45:22Z"
updated: "2026-12-29"
---

Today, a named [`afakt worker`](../../manual/reference/commands/afakt/afakt-worker-start.1.md) on a Mac takes agent launches from Temporal and runs them, one at a time. One on Linux takes none yet, and only reports to the server. While it runs, a worker with a name also reports to the server, and the first report registers the [worker](worker.md). An unnamed worker only answers health checks. A caller can start a launch through the server's Unix socket, but no `afakt` command does that yet. The result comes back on the same socket.

In the design, `afakt-worker` serves every [workload](workload.md). It reports capacity and instances and receives reservations and stops from the server. After preparing images and workspaces, it claims the reservation before starting the supervisor. It can adopt a running supervisor after a restart. Both worker commands start `afakt-worker` from the same release directory as `afakt`. The [building block view](../engineering/architecture/05-building-block-view.md) has the details.
