---
type: Term
title: afakt worker
x-afakt-id: 01majrkvr5ev3rtbec665hh7sv
description: The process that takes a server's tasks from Temporal and carries them out on a host.
x-afakt-term-status: approved
tags: [programs]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T01:45:22Z"
updated: "2026-12-25"
---

Today, a named [`afakt worker`](../../manual/reference/commands/afakt/afakt-worker-start.1.md) takes agent launches from Temporal and runs them on its Mac, one at a time. An unnamed worker only answers health checks. The server takes launch requests on its Unix socket, but no `afakt` command sends one yet, and the server returns a launch's result on the same socket. afakt plans to have it run the full steps of agent launches, prepare workspaces, adopt workload supervisors after a restart, and keep a local cache of Open Container Initiative (OCI) artifacts. Both worker commands start `afakt-worker` from the same release directory as `afakt`. The [building block view](../engineering/architecture/05-building-block-view.md) has the details.
